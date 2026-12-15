package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

// Wi-Fi Nearby uses ordinary local-network discovery, not LoRa. The laptops
// only need to share any Wi-Fi LAN (phone hotspot, one laptop's hotspot, a
// router, or temporarily the same MeshNode AP). mDNS/DNS-SD advertises a
// truncated identity hint only; the full contact card moves over a short TCP
// handshake after a peer is selected, and is saved only after both users
// compare the verification code derived in packet.go.

const (
	LANServiceType      = "_meshnearby._tcp"
	LANDomain           = "local."
	lanHandshakeVersion = 1
	maxHandshakeBytes   = 16384
	lanDecisionTimeout  = 2 * time.Minute
)

var ErrPairingRejected = errors.New("pairing request rejected")

// LANPeer is one discovered Wi-Fi neighbour. It carries no public key: only
// a truncated identity hint from mDNS, plus the address needed to connect.
type LANPeer struct {
	Instance  string
	ShortID   string
	Label     string
	Addresses []net.IP
	Port      int
}

func (p LANPeer) address() string {
	for _, ip := range p.Addresses {
		if ip4 := ip.To4(); ip4 != nil {
			return net.JoinHostPort(ip4.String(), fmt.Sprint(p.Port))
		}
	}
	for _, ip := range p.Addresses {
		return net.JoinHostPort(ip.String(), fmt.Sprint(p.Port))
	}
	return ""
}

// ExchangePeer is the validated contact material from one side of a Wi-Fi
// handshake, ready for the verification-code dialog and AddContactCard.
type ExchangePeer struct {
	Card  contact.Card
	Label string
	Nonce [16]byte
}

type lanHandshake struct {
	Version int          `json:"version"`
	Kind    string       `json:"kind"`
	Label   string       `json:"label"`
	Card    contact.Card `json:"card"`
	Nonce   string       `json:"nonce"`
}

type LANEventKind int

const (
	LANPeerFound LANEventKind = iota
	LANPeerLost
	LANIncomingRequest
)

// LANEvent is delivered to the GUI. Incoming requests carry an ID that must
// be answered with Respond before the TCP peer times out.
type LANEvent struct {
	Kind      LANEventKind
	Peer      LANPeer
	RequestID string
	Exchange  ExchangePeer
}

type LANSession struct {
	identity *security.Identity
	label    string
	nonce    [16]byte
	listener net.Listener
	instance string
	shortID  string

	events       chan LANEvent
	done         chan struct{}
	closeOnce    sync.Once
	mu           sync.Mutex
	pending      map[string]chan bool
	server       *zeroconf.Server
	resolver     *zeroconf.Resolver
	cancelBrowse context.CancelFunc
}

func newLANSession(identity *security.Identity, label string, nonce [16]byte, listener net.Listener, instance string) *LANSession {
	ownHash := identity.UserHash()
	shortHash := ownHash[:4]
	return &LANSession{
		identity: identity,
		label:    SanitizeLabel(label),
		nonce:    nonce,
		listener: listener,
		instance: instance,
		shortID:  hex.EncodeToString(shortHash),
		events:   make(chan LANEvent, 16),
		done:     make(chan struct{}),
		pending:  make(map[string]chan bool),
	}
}

// ListenLAN starts a Wi-Fi Nearby session on an already-created TCP listener
// without advertising over mDNS. Production uses StartLAN; tests use this
// with a loopback listener to exercise the handshake deterministically.
func ListenLAN(identity *security.Identity, label string, nonce [16]byte, listener net.Listener) *LANSession {
	session := newLANSession(identity, label, nonce, listener, "")
	go session.serve()
	return session
}

// StartLAN listens on TCP, advertises `_meshnearby._tcp` over mDNS, and
// starts browsing for other Mesh clients on the same Wi-Fi LAN.
func StartLAN(ctx context.Context, identity *security.Identity, label string, nonce [16]byte) (*LANSession, error) {
	if identity == nil {
		return nil, fmt.Errorf("pairing identity is required")
	}
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		return nil, fmt.Errorf("listen for Wi-Fi pairing: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	ownHash := identity.UserHash()
	shortHash := ownHash[:4]
	shortID := hex.EncodeToString(shortHash)
	suffix, err := randomHex(4)
	if err != nil {
		listener.Close()
		return nil, err
	}
	instance := fmt.Sprintf("Mesh-%s-%s", shortID, suffix)
	session := newLANSession(identity, label, nonce, listener, instance)

	text := []string{
		"v=1",
		"id=" + shortID,
		"label=" + session.label,
	}
	server, err := registerLANService(instance, shortID, port, text)
	if err != nil {
		listener.Close()
		return nil, fmt.Errorf("advertise Wi-Fi pairing: %w", err)
	}
	session.server = server

	resolver, err := zeroconf.NewResolver(zeroconf.SelectIfaces(lanMulticastInterfaces()))
	if err != nil {
		server.Shutdown()
		listener.Close()
		return nil, fmt.Errorf("browse Wi-Fi pairing: %w", err)
	}
	session.resolver = resolver
	entries := make(chan *zeroconf.ServiceEntry, 16)
	browseCtx, cancel := context.WithCancel(ctx)
	session.cancelBrowse = cancel
	if err := resolver.Browse(browseCtx, LANServiceType, LANDomain, entries); err != nil {
		cancel()
		server.Shutdown()
		listener.Close()
		return nil, fmt.Errorf("browse Wi-Fi pairing: %w", err)
	}
	go session.forwardEntries(entries)
	go session.serve()
	return session, nil
}

// registerLANService advertises via RegisterProxy with explicit local IPs.
// Plain Register resolves os.Hostname() to IPs, which fails on Android
// ("Could not determine host IP addresses") even with Wi-Fi connected.
func registerLANService(instance, shortID string, port int, text []string) (*zeroconf.Server, error) {
	ips := lanHostIPs()
	ifaces := lanMulticastInterfaces()
	log.Printf("registerLANService: ips=%v ifaces=%v", ips, ifaceNames(ifaces))
	if len(ips) == 0 {
		return nil, fmt.Errorf("no usable local IP address (enable Wi-Fi and reconnect)")
	}
	return zeroconf.RegisterProxy(instance, LANServiceType, LANDomain, port, "mesh-"+shortID, ips, text, ifaces)
}

func ifaceNames(interfaces []net.Interface) []string {
	names := make([]string, 0, len(interfaces))
	for _, iface := range interfaces {
		names = append(names, fmt.Sprintf("%d:%s flags=%v", iface.Index, iface.Name, iface.Flags))
	}
	return names
}

// lanMulticastInterfaces returns up interfaces carrying a non-loopback
// address, without requiring the FlagMulticast bit. Android's Go runtime
// does not reliably report that flag for wlan0, which makes zeroconf's own
// interface filter return an empty list ("no suitable IPv4 interface").
func lanMulticastInterfaces() []net.Interface {
	interfaces, err := net.Interfaces()
	if err != nil {
		// Android enumeration can error inside gomobile apps; fall through
		// to the default-interface fallback below via the empty result.
		log.Printf("lanMulticastInterfaces: %v, using default interface", err)
		return []net.Interface{{Name: "", Flags: net.FlagUp}}
	}
	var result []net.Interface
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			if ipNet, ok := address.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
				result = append(result, iface)
				break
			}
		}
	}
	if len(result) == 0 {
		// Android enumeration inside a gomobile app can yield no usable
		// interfaces even though the UDP probe found the Wi-Fi IP. A zero
		// Interface (index 0) makes JoinGroup use the kernel's default
		// multicast interface.
		log.Printf("lanMulticastInterfaces: none found among %d interfaces, using default interface", len(interfaces))
		return []net.Interface{{Name: "", Flags: net.FlagUp}}
	}
	return result
}

func lanHostIPs() []string {
	var preferred, otherV4, v6 []string
	seen := make(map[string]bool)
	addIP := func(ip net.IP) {
		if ip == nil || ip.IsLoopback() {
			return
		}
		value := ip.String()
		if seen[value] {
			return
		}
		seen[value] = true
		if ip4 := ip.To4(); ip4 != nil {
			if ip4.IsPrivate() {
				preferred = append(preferred, value)
			} else {
				otherV4 = append(otherV4, value)
			}
		} else {
			v6 = append(v6, value)
		}
	}
	total := func() int { return len(preferred) + len(otherV4) + len(v6) }

	interfaces, interfacesErr := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			if ipNet, ok := address.(*net.IPNet); ok {
				addIP(ipNet.IP)
			}
		}
	}
	if total() == 0 {
		// Some Android builds restrict per-interface enumeration in apps;
		// the global address list uses a different netlink path.
		if addresses, err := net.InterfaceAddrs(); err == nil {
			for _, address := range addresses {
				if ipNet, ok := address.(*net.IPNet); ok {
					addIP(ipNet.IP)
				}
			}
		}
	}
	if total() == 0 {
		// Last resort: a UDP "connect" sends no packets but makes the stack
		// pick the preferred source address for the default route.
		if conn, err := net.Dial("udp", "8.8.8.8:80"); err == nil {
			if udpAddr, ok := conn.LocalAddr().(*net.UDPAddr); ok {
				addIP(udpAddr.IP)
			}
			conn.Close()
		}
	}
	result := append(append(preferred, otherV4...), v6...)
	if len(result) == 0 {
		log.Printf("lanHostIPs: no addresses (interfaces err=%v count=%d)", interfacesErr, len(interfaces))
	}
	return result
}

func randomHex(byteCount int) (string, error) {
	raw := make([]byte, byteCount)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate pairing randomness: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func (s *LANSession) Instance() string { return s.instance }

func (s *LANSession) Events() <-chan LANEvent { return s.events }

func (s *LANSession) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		if s.cancelBrowse != nil {
			s.cancelBrowse()
		}
		if s.server != nil {
			s.server.Shutdown()
		}
		if s.listener != nil {
			_ = s.listener.Close()
		}
	})
}

func (s *LANSession) emit(event LANEvent) bool {
	select {
	case s.events <- event:
		return true
	case <-s.done:
		return false
	}
}

func (s *LANSession) forwardEntries(entries <-chan *zeroconf.ServiceEntry) {
	for entry := range entries {
		peer, ok := lanPeerFromEntry(entry, s.instance)
		if !ok {
			continue
		}
		kind := LANPeerFound
		if entry.TTL == 0 {
			kind = LANPeerLost
		}
		if !s.emit(LANEvent{Kind: kind, Peer: peer}) {
			return
		}
	}
}

func lanPeerFromEntry(entry *zeroconf.ServiceEntry, ownInstance string) (LANPeer, bool) {
	if entry == nil || entry.Instance == "" || entry.Instance == ownInstance {
		return LANPeer{}, false
	}
	fields := make(map[string]string)
	for _, item := range entry.Text {
		key, value, found := strings.Cut(item, "=")
		if found {
			fields[key] = value
		}
	}
	shortID := fields["id"]
	decoded, err := hex.DecodeString(shortID)
	if fields["v"] != "1" || err != nil || len(decoded) != 4 {
		return LANPeer{}, false
	}
	peer := LANPeer{
		Instance: entry.Instance,
		ShortID:  shortID,
		Label:    SanitizeLabel(fields["label"]),
		Port:     entry.Port,
	}
	for _, ip := range entry.AddrIPv4 {
		peer.Addresses = append(peer.Addresses, append(net.IP(nil), ip...))
	}
	for _, ip := range entry.AddrIPv6 {
		peer.Addresses = append(peer.Addresses, append(net.IP(nil), ip...))
	}
	if peer.address() == "" {
		return LANPeer{}, false
	}
	return peer, true
}

func (s *LANSession) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.done:
				return
			default:
				continue
			}
		}
		go s.handleConn(conn)
	}
}

func validateHandshakeMessage(message lanHandshake) (ExchangePeer, error) {
	if message.Version != lanHandshakeVersion {
		return ExchangePeer{}, fmt.Errorf("unsupported Wi-Fi pairing version %d", message.Version)
	}
	encodedCard, err := message.Card.Marshal()
	if err != nil {
		return ExchangePeer{}, err
	}
	card, err := contact.Parse(encodedCard)
	if err != nil {
		return ExchangePeer{}, err
	}
	nonceBytes, err := hex.DecodeString(message.Nonce)
	if err != nil || len(nonceBytes) != 16 {
		return ExchangePeer{}, fmt.Errorf("invalid Wi-Fi pairing nonce")
	}
	var nonce [16]byte
	copy(nonce[:], nonceBytes)
	if nonceIsZero(nonce) {
		return ExchangePeer{}, fmt.Errorf("Wi-Fi pairing nonce is zero")
	}
	return ExchangePeer{Card: card, Label: SanitizeLabel(message.Label), Nonce: nonce}, nil
}

func (s *LANSession) handleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(lanDecisionTimeout))
	decoder := json.NewDecoder(io.LimitReader(conn, maxHandshakeBytes))
	var message lanHandshake
	if err := decoder.Decode(&message); err != nil || message.Kind != "request" {
		return
	}
	peer, err := validateHandshakeMessage(message)
	if err != nil {
		return
	}
	requestID, err := randomHex(16)
	if err != nil {
		return
	}
	decision := make(chan bool, 1)
	s.mu.Lock()
	s.pending[requestID] = decision
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, requestID)
		s.mu.Unlock()
	}()

	if !s.emit(LANEvent{Kind: LANIncomingRequest, RequestID: requestID, Exchange: peer}) {
		return
	}
	accepted := false
	select {
	case accepted = <-decision:
	case <-time.After(lanDecisionTimeout):
	case <-s.done:
	}
	response := lanHandshake{Version: lanHandshakeVersion, Kind: "reject"}
	if accepted {
		response.Kind = "accept"
		response.Label = s.label
		response.Card = contact.CardFromPublicKey(s.identity.PublicKeyBytes())
		response.Nonce = hex.EncodeToString(s.nonce[:])
	}
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_ = json.NewEncoder(conn).Encode(response)
}

// Respond answers a pending incoming request shown to the user.
func (s *LANSession) Respond(requestID string, accepted bool) error {
	s.mu.Lock()
	decision, ok := s.pending[requestID]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("unknown pairing request")
	}
	select {
	case decision <- accepted:
		return nil
	default:
		return fmt.Errorf("pairing request already answered")
	}
}

// RequestPeer connects to a discovered peer, sends our card, and waits for
// their accept/reject decision and (on acceptance) their card.
func (s *LANSession) RequestPeer(ctx context.Context, peer LANPeer) (ExchangePeer, error) {
	address := peer.address()
	if address == "" {
		return ExchangePeer{}, fmt.Errorf("discovered peer has no usable address")
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return ExchangePeer{}, fmt.Errorf("connect to nearby peer: %w", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(lanDecisionTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)

	request := lanHandshake{
		Version: lanHandshakeVersion,
		Kind:    "request",
		Label:   s.label,
		Card:    contact.CardFromPublicKey(s.identity.PublicKeyBytes()),
		Nonce:   hex.EncodeToString(s.nonce[:]),
	}
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return ExchangePeer{}, fmt.Errorf("send nearby request: %w", err)
	}
	var response lanHandshake
	if err := json.NewDecoder(io.LimitReader(conn, maxHandshakeBytes)).Decode(&response); err != nil {
		return ExchangePeer{}, fmt.Errorf("wait for nearby response: %w", err)
	}
	if response.Kind == "reject" {
		return ExchangePeer{}, ErrPairingRejected
	}
	if response.Kind != "accept" {
		return ExchangePeer{}, fmt.Errorf("unexpected nearby response %q", response.Kind)
	}
	return validateHandshakeMessage(response)
}
