package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	LANServiceType       = "_meshnearby._tcp"
	LANDomain            = "local."
	LANBroadcastPort     = 45891
	lanHandshakeVersion  = 1
	maxHandshakeBytes    = 16384
	maxBeaconBytes       = 1024
	lanDecisionTimeout   = 2 * time.Minute
	lanBrowsePassTimeout = 2500 * time.Millisecond
	lanBrowseInterval    = 3 * time.Second
	lanBeaconInterval    = 1500 * time.Millisecond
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
	broadcast    net.PacketConn
	port         int
	cancelBrowse context.CancelFunc
}

func newLANSession(identity *security.Identity, label string, nonce [16]byte, listener net.Listener, instance string) *LANSession {
	ownHash := identity.UserHash()
	shortHash := ownHash[:4]
	port := 0
	if listener != nil {
		if tcpAddr, ok := listener.Addr().(*net.TCPAddr); ok {
			port = tcpAddr.Port
		}
	}
	return &LANSession{
		identity: identity,
		label:    SanitizeLabel(label),
		nonce:    nonce,
		listener: listener,
		instance: instance,
		shortID:  hex.EncodeToString(shortHash),
		port:     port,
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
	server, serverErr := registerLANService(instance, port, text)
	session.server = server

	broadcastConn, broadcastErr := listenLANBroadcast(ctx)
	if broadcastErr == nil {
		session.broadcast = broadcastConn
	}
	if serverErr != nil && broadcastErr != nil {
		listener.Close()
		return nil, fmt.Errorf("advertise Wi-Fi pairing: %w", serverErr)
	}

	browseCtx, cancel := context.WithCancel(ctx)
	session.cancelBrowse = cancel
	go session.browseLoop(browseCtx)
	if broadcastConn != nil {
		go session.listenBroadcastLoop(browseCtx, broadcastConn)
		go session.sendBroadcastLoop(browseCtx, broadcastConn)
	}
	go session.serve()
	return session, nil
}

// registerLANService uses a unique per-session mDNS hostname so it never
// collides with macOS mDNSResponder's own "<host>.local." registration or
// produces invalid ".local.local." names, and advertises clean LAN IPs.
func registerLANService(instance string, port int, text []string) (*zeroconf.Server, error) {
	if ips := localLANIPs(); len(ips) > 0 {
		host := strings.ToLower(instance)
		return zeroconf.RegisterProxy(instance, LANServiceType, LANDomain, port, host, ips, text, nil)
	}
	return zeroconf.Register(instance, LANServiceType, LANDomain, port, text, nil)
}

type lanBeacon struct {
	Version  int    `json:"v"`
	Instance string `json:"instance"`
	ShortID  string `json:"id"`
	Label    string `json:"label"`
	Port     int    `json:"port"`
	Bye      bool   `json:"bye,omitempty"`
}

func listenLANBroadcast(ctx context.Context) (net.PacketConn, error) {
	lc := lanBroadcastListenConfig()
	return lc.ListenPacket(ctx, "udp4", fmt.Sprintf(":%d", LANBroadcastPort))
}

func lanBroadcastTargets() []*net.UDPAddr {
	targets := []*net.UDPAddr{{IP: net.IPv4bcast, Port: LANBroadcastPort}}
	seen := map[string]bool{net.IPv4bcast.String(): true}
	interfaces, err := net.Interfaces()
	if err != nil {
		return targets
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || len(ipNet.Mask) != net.IPv4len || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			bcast := make(net.IP, net.IPv4len)
			for i := 0; i < net.IPv4len; i++ {
				bcast[i] = ip4[i] | ^ipNet.Mask[i]
			}
			key := bcast.String()
			if !seen[key] {
				seen[key] = true
				targets = append(targets, &net.UDPAddr{IP: bcast, Port: LANBroadcastPort})
			}
		}
	}
	return targets
}

func (s *LANSession) sendBroadcastBeacon(conn net.PacketConn, bye bool) {
	payload, err := json.Marshal(lanBeacon{
		Version:  lanHandshakeVersion,
		Instance: s.instance,
		ShortID:  s.shortID,
		Label:    s.label,
		Port:     s.port,
		Bye:      bye,
	})
	if err != nil {
		return
	}
	for _, target := range lanBroadcastTargets() {
		_, _ = conn.WriteTo(payload, target)
	}
}

func (s *LANSession) sendBroadcastLoop(ctx context.Context, conn net.PacketConn) {
	s.sendBroadcastBeacon(conn, false)
	ticker := time.NewTicker(lanBeaconInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		case <-ticker.C:
			s.sendBroadcastBeacon(conn, false)
		}
	}
}

func (s *LANSession) listenBroadcastLoop(ctx context.Context, conn net.PacketConn) {
	buf := make([]byte, maxBeaconBytes)
	for {
		n, remoteAddr, err := conn.ReadFrom(buf)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-s.done:
				return
			default:
				return
			}
		}
		udpAddr, ok := remoteAddr.(*net.UDPAddr)
		if !ok || udpAddr.IP == nil {
			continue
		}
		event, ok := parseLANBeacon(buf[:n], udpAddr.IP, s.instance)
		if !ok {
			continue
		}
		if !s.emit(event) {
			return
		}
	}
}

func parseLANBeacon(data []byte, sourceIP net.IP, ownInstance string) (LANEvent, bool) {
	var beacon lanBeacon
	if err := json.Unmarshal(data, &beacon); err != nil {
		return LANEvent{}, false
	}
	if beacon.Version != lanHandshakeVersion || beacon.Instance == "" || beacon.Instance == ownInstance {
		return LANEvent{}, false
	}
	decoded, err := hex.DecodeString(beacon.ShortID)
	if err != nil || len(decoded) != 4 {
		return LANEvent{}, false
	}
	if beacon.Bye {
		return LANEvent{
			Kind: LANPeerLost,
			Peer: LANPeer{Instance: beacon.Instance, ShortID: beacon.ShortID},
		}, true
	}
	if beacon.Port <= 0 || beacon.Port > 65535 || sourceIP == nil {
		return LANEvent{}, false
	}
	ipCopy := append(net.IP(nil), sourceIP...)
	if ip4 := ipCopy.To4(); ip4 != nil {
		ipCopy = ip4
	}
	return LANEvent{
		Kind: LANPeerFound,
		Peer: LANPeer{
			Instance:  beacon.Instance,
			ShortID:   beacon.ShortID,
			Label:     SanitizeLabel(beacon.Label),
			Addresses: []net.IP{ipCopy},
			Port:      beacon.Port,
		},
	}, true
}

// ListenAddress returns this session's preferred LAN IPv4:port string for
// display or manual pairing when a router blocks both multicast and broadcast.
func (s *LANSession) ListenAddress() string {
	if s == nil || s.port <= 0 {
		return ""
	}
	for _, rawIP := range localLANIPs() {
		if ip := net.ParseIP(rawIP); ip != nil {
			if ip4 := ip.To4(); ip4 != nil {
				return net.JoinHostPort(ip4.String(), fmt.Sprint(s.port))
			}
		}
	}
	return fmt.Sprintf(":%d", s.port)
}

// RequestAddress dials a peer directly by "host:port" (for example
// "192.168.1.84:36615") without waiting for mDNS or UDP broadcast discovery.
func (s *LANSession) RequestAddress(ctx context.Context, rawAddress string) (ExchangePeer, error) {
	host, portText, err := net.SplitHostPort(strings.TrimSpace(rawAddress))
	if err != nil {
		return ExchangePeer{}, fmt.Errorf("enter peer address as IP:port (for example 192.168.1.84:55040)")
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return ExchangePeer{}, fmt.Errorf("invalid peer IP address %q", host)
	}
	var port int
	if _, err := fmt.Sscanf(portText, "%d", &port); err != nil || port <= 0 || port > 65535 {
		return ExchangePeer{}, fmt.Errorf("invalid peer port %q", portText)
	}
	return s.RequestPeer(ctx, LANPeer{
		Addresses: []net.IP{ip},
		Port:      port,
	})
}

func localLANIPs() []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var v4, v6 []string
	seen := make(map[string]bool)
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagMulticast == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() || ipNet.IP.IsLinkLocalMulticast() {
				continue
			}
			if ip4 := ipNet.IP.To4(); ip4 != nil {
				s := ip4.String()
				if !seen[s] {
					seen[s] = true
					v4 = append(v4, s)
				}
			} else if ipNet.IP.To16() != nil {
				s := ipNet.IP.String()
				if !seen[s] {
					seen[s] = true
					v6 = append(v6, s)
				}
			}
		}
	}
	return append(v4, v6...)
}

// browseLoop runs short periodic mDNS browse passes because grandcat/zeroconf
// disables active probing as soon as the first response arrives (often our own
// advertisement), which otherwise freezes discovery of peers that start or
// restart Nearby later.
func (s *LANSession) browseLoop(ctx context.Context) {
	partials := make(map[string]*LANPeer)
	s.browseOnce(ctx, partials)
	ticker := time.NewTicker(lanBrowseInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		case <-ticker.C:
			s.browseOnce(ctx, partials)
		}
	}
}

func (s *LANSession) browseOnce(ctx context.Context, partials map[string]*LANPeer) {
	resolver, err := zeroconf.NewResolver()
	if err != nil {
		return
	}
	passCtx, cancel := context.WithTimeout(ctx, lanBrowsePassTimeout)
	defer cancel()
	entries := make(chan *zeroconf.ServiceEntry, 16)
	if err := resolver.Browse(passCtx, LANServiceType, LANDomain, entries); err != nil {
		return
	}
	s.consumeEntries(entries, partials)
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
		if s.broadcast != nil {
			s.sendBroadcastBeacon(s.broadcast, true)
		}
		close(s.done)
		if s.cancelBrowse != nil {
			s.cancelBrowse()
		}
		if s.broadcast != nil {
			_ = s.broadcast.Close()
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
	s.consumeEntries(entries, make(map[string]*LANPeer))
}

func (s *LANSession) consumeEntries(entries <-chan *zeroconf.ServiceEntry, partials map[string]*LANPeer) {
	// mDNS responders (especially macOS) may send SRV/TXT and address records
	// in separate messages, and goodbye records may contain little more than
	// the instance name. Merge partial records per instance and only emit a
	// peer once it is complete; emit Lost for TTL 0 by instance regardless.
	for entry := range entries {
		if entry == nil || entry.Instance == "" || entry.Instance == s.instance {
			continue
		}
		if entry.TTL == 0 {
			peer := LANPeer{Instance: entry.Instance}
			if cached, ok := partials[entry.Instance]; ok {
				peer = cloneLANPeer(*cached)
				delete(partials, entry.Instance)
			}
			if !s.emit(LANEvent{Kind: LANPeerLost, Peer: peer}) {
				return
			}
			continue
		}
		peer, ok := partials[entry.Instance]
		if !ok {
			peer = &LANPeer{Instance: entry.Instance}
			partials[entry.Instance] = peer
		}
		mergeServiceEntry(peer, entry)
		if peer.ShortID == "" || peer.address() == "" {
			continue
		}
		if !s.emit(LANEvent{Kind: LANPeerFound, Peer: cloneLANPeer(*peer)}) {
			return
		}
	}
}

func cloneLANPeer(peer LANPeer) LANPeer {
	peer.Addresses = append([]net.IP(nil), peer.Addresses...)
	return peer
}

func mergeServiceEntry(peer *LANPeer, entry *zeroconf.ServiceEntry) {
	if entry.Port != 0 {
		peer.Port = entry.Port
	}
	for _, item := range entry.Text {
		key, value, found := strings.Cut(item, "=")
		if !found {
			continue
		}
		switch key {
		case "v":
			// Only version 1 is understood; incomplete/unknown versions do
			// not produce a usable short ID below.
			if value != "1" {
				peer.ShortID = ""
			}
		case "id":
			if decoded, err := hex.DecodeString(value); err == nil && len(decoded) == 4 {
				peer.ShortID = value
			}
		case "label":
			peer.Label = SanitizeLabel(value)
		}
	}
	appendUniqueIP := func(ip net.IP) {
		for _, existing := range peer.Addresses {
			if existing.Equal(ip) {
				return
			}
		}
		peer.Addresses = append(peer.Addresses, append(net.IP(nil), ip...))
	}
	for _, ip := range entry.AddrIPv4 {
		appendUniqueIP(ip)
	}
	for _, ip := range entry.AddrIPv6 {
		appendUniqueIP(ip)
	}
}

// candidateAddresses orders dial targets: loopback/private IPv4 first (the
// normal hotspot/LAN case), then other IPv4, then IPv6. A peer may advertise
// several interface addresses (Wi-Fi plus virtual/Docker interfaces); trying
// each in turn makes stale or unreachable entries fall through instead of
// failing the whole pairing attempt.
func (p LANPeer) candidateAddresses() []string {
	var preferred, otherV4, v6 []string
	seen := make(map[string]bool)
	add := func(list *[]string, ip net.IP) {
		address := net.JoinHostPort(ip.String(), fmt.Sprint(p.Port))
		if !seen[address] {
			seen[address] = true
			*list = append(*list, address)
		}
	}
	for _, ip := range p.Addresses {
		if ip4 := ip.To4(); ip4 != nil {
			if ip4.IsLoopback() || ip4.IsPrivate() {
				add(&preferred, ip4)
			} else {
				add(&otherV4, ip4)
			}
		} else if !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() {
			add(&v6, ip)
		}
	}
	return append(append(preferred, otherV4...), v6...)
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
	addresses := peer.candidateAddresses()
	if len(addresses) == 0 {
		return ExchangePeer{}, fmt.Errorf("discovered peer has no usable address")
	}
	var conn net.Conn
	var lastErr error
	for _, address := range addresses {
		dialer := net.Dialer{Timeout: 3 * time.Second}
		conn, lastErr = dialer.DialContext(ctx, "tcp", address)
		if lastErr == nil {
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if conn == nil {
		return ExchangePeer{}, fmt.Errorf("connect to nearby peer: %w", lastErr)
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
