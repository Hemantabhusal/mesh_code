package discovery

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/grandcat/zeroconf"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func loopbackLANSession(t *testing.T, identity *security.Identity, label string) (*LANSession, LANPeer, [16]byte) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	nonce, err := NewNonce()
	if err != nil {
		t.Fatalf("NewNonce() error = %v", err)
	}
	session := ListenLAN(identity, label, nonce, listener)
	t.Cleanup(session.Close)
	port := listener.Addr().(*net.TCPAddr).Port
	peer := LANPeer{
		Instance:  "loopback-" + label,
		Addresses: []net.IP{net.ParseIP("127.0.0.1")},
		Port:      port,
	}
	return session, peer, nonce
}

func respondToFirstRequest(t *testing.T, session *LANSession, accept bool) ExchangePeer {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case event := <-session.Events():
			if event.Kind != LANIncomingRequest {
				continue
			}
			if err := session.Respond(event.RequestID, accept); err != nil {
				t.Fatalf("Respond() error = %v", err)
			}
			return event.Exchange
		case <-deadline:
			t.Fatal("timed out waiting for incoming Wi-Fi pairing request")
		}
	}
}

func TestLANHandshakeAcceptExchangesCards(t *testing.T) {
	identityA := testIdentity(t)
	identityB := testIdentity(t)
	sessionA, _, nonceA := loopbackLANSession(t, identityA, "alice-laptop")
	sessionB, peerB, nonceB := loopbackLANSession(t, identityB, "bob-laptop")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	type result struct {
		exchange ExchangePeer
		err      error
	}
	resultCh := make(chan result, 1)
	go func() {
		exchange, err := sessionA.RequestPeer(ctx, peerB)
		resultCh <- result{exchange, err}
	}()

	requestSeenByB := respondToFirstRequest(t, sessionB, true)
	select {
	case got := <-resultCh:
		if got.err != nil {
			t.Fatalf("RequestPeer() error = %v", got.err)
		}
		if got.exchange.Card != contact.NewCard(identityB) {
			t.Fatalf("response card = %#v, want Bob card", got.exchange.Card)
		}
		if got.exchange.Nonce != nonceB || got.exchange.Label != "bob-laptop" {
			t.Fatalf("response exchange = %#v", got.exchange)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for handshake response")
	}
	if requestSeenByB.Card != contact.NewCard(identityA) || requestSeenByB.Nonce != nonceA {
		t.Fatalf("request seen by Bob = %#v, want Alice card/nonce", requestSeenByB)
	}
}

func TestLANHandshakeReject(t *testing.T) {
	identityA := testIdentity(t)
	identityB := testIdentity(t)
	sessionA, _, _ := loopbackLANSession(t, identityA, "alice-laptop")
	sessionB, peerB, _ := loopbackLANSession(t, identityB, "bob-laptop")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		_, err := sessionA.RequestPeer(ctx, peerB)
		errCh <- err
	}()
	_ = respondToFirstRequest(t, sessionB, false)
	select {
	case err := <-errCh:
		if !errors.Is(err, ErrPairingRejected) {
			t.Fatalf("RequestPeer() error = %v, want ErrPairingRejected", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for rejection")
	}
}

func TestForwardEntriesMergesPartialRecordsAndGoodbye(t *testing.T) {
	identity := testIdentity(t)
	session, _, _ := loopbackLANSession(t, identity, "observer")
	entries := make(chan *zeroconf.ServiceEntry, 4)
	go session.forwardEntries(entries)

	record := zeroconf.NewServiceRecord("Mesh-deadbeef-1234", LANServiceType, LANDomain)
	// TXT/SRV first, no address yet: must not emit a half-usable peer.
	entries <- &zeroconf.ServiceEntry{
		ServiceRecord: *record,
		Port:          4711,
		TTL:           120,
		Text:          []string{"v=1", "id=deadbeef", "label=partial-peer"},
	}
	select {
	case event := <-session.Events():
		t.Fatalf("unexpected event for incomplete peer: %+v", event)
	case <-time.After(250 * time.Millisecond):
	}
	// Address record arrives separately: peer becomes complete.
	entries <- &zeroconf.ServiceEntry{
		ServiceRecord: *record,
		Port:          4711,
		TTL:           120,
		AddrIPv4:      []net.IP{net.ParseIP("192.168.1.50")},
	}
	select {
	case event := <-session.Events():
		if event.Kind != LANPeerFound || event.Peer.Label != "partial-peer" ||
			event.Peer.Port != 4711 || len(event.Peer.Addresses) != 1 {
			t.Fatalf("found event = %+v", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("peer never became complete after address record")
	}
	// Goodbye records may carry only the instance name: still a Lost event.
	entries <- &zeroconf.ServiceEntry{ServiceRecord: *record, TTL: 0}
	select {
	case event := <-session.Events():
		if event.Kind != LANPeerLost || event.Peer.Instance != "Mesh-deadbeef-1234" {
			t.Fatalf("lost event = %+v", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("goodbye record did not produce a lost event")
	}
}

func TestRequestPeerFallsBackToReachableAddress(t *testing.T) {
	identityA := testIdentity(t)
	identityB := testIdentity(t)
	sessionA, _, _ := loopbackLANSession(t, identityA, "alice-laptop")
	sessionB, peerB, _ := loopbackLANSession(t, identityB, "bob-laptop")
	// Unreachable private address first in the list (same preferred class as
	// loopback, so order is preserved), then the real loopback address.
	// Dialling must fall through to the second.
	peerB.Addresses = []net.IP{net.ParseIP("192.168.254.1"), net.ParseIP("127.0.0.1")}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	type result struct {
		exchange ExchangePeer
		err      error
	}
	resultCh := make(chan result, 1)
	go func() {
		exchange, err := sessionA.RequestPeer(ctx, peerB)
		resultCh <- result{exchange, err}
	}()
	_ = respondToFirstRequest(t, sessionB, true)
	select {
	case got := <-resultCh:
		if got.err != nil {
			t.Fatalf("RequestPeer() with fallback error = %v", got.err)
		}
		if got.exchange.Card != contact.NewCard(identityB) {
			t.Fatalf("fallback exchange card = %#v, want Bob card", got.exchange.Card)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for fallback handshake")
	}
}

func TestCandidateAddressesSkipsLinkLocalIPv6(t *testing.T) {
	peer := LANPeer{
		Port: 4567,
		Addresses: []net.IP{
			net.ParseIP("fe80::1"),
			net.ParseIP("192.168.1.84"),
			net.ParseIP("2001:db8::1"),
		},
	}
	got := peer.candidateAddresses()
	if len(got) != 2 || got[0] != "192.168.1.84:4567" || got[1] != "[2001:db8::1]:4567" {
		t.Fatalf("candidateAddresses() = %v, want private IPv4 then global IPv6 without link-local", got)
	}
}

func TestParseLANBeaconFindsPeerAndHandlesBye(t *testing.T) {
	foundPayload := []byte(`{"v":1,"instance":"Mesh-deadbeef-1111","id":"deadbeef","label":"hemanta","port":45123}`)
	event, ok := parseLANBeacon(foundPayload, net.ParseIP("192.168.1.84"), "Mesh-self-0000")
	if !ok || event.Kind != LANPeerFound || event.Peer.Port != 45123 ||
		event.Peer.ShortID != "deadbeef" || event.Peer.address() != "192.168.1.84:45123" {
		t.Fatalf("parseLANBeacon(found) = %+v, %v", event, ok)
	}
	if _, ok := parseLANBeacon(foundPayload, net.ParseIP("192.168.1.84"), "Mesh-deadbeef-1111"); ok {
		t.Fatal("parseLANBeacon() accepted own instance")
	}
	byePayload := []byte(`{"v":1,"instance":"Mesh-deadbeef-1111","id":"deadbeef","bye":true}`)
	byeEvent, ok := parseLANBeacon(byePayload, net.ParseIP("192.168.1.84"), "Mesh-self-0000")
	if !ok || byeEvent.Kind != LANPeerLost || byeEvent.Peer.Instance != "Mesh-deadbeef-1111" {
		t.Fatalf("parseLANBeacon(bye) = %+v, %v", byeEvent, ok)
	}
}

func TestRequestAddressCompletesDirectHandshake(t *testing.T) {
	identityA := testIdentity(t)
	identityB := testIdentity(t)
	sessionA, _, _ := loopbackLANSession(t, identityA, "alice-laptop")
	sessionB, peerB, _ := loopbackLANSession(t, identityB, "bob-laptop")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := sessionA.RequestAddress(ctx, "not-an-address"); err == nil {
		t.Fatal("RequestAddress() accepted malformed address")
	}

	type result struct {
		exchange ExchangePeer
		err      error
	}
	resultCh := make(chan result, 1)
	go func() {
		exchange, err := sessionA.RequestAddress(ctx, peerB.address())
		resultCh <- result{exchange, err}
	}()
	_ = respondToFirstRequest(t, sessionB, true)
	select {
	case got := <-resultCh:
		if got.err != nil {
			t.Fatalf("RequestAddress() error = %v", got.err)
		}
		if got.exchange.Card != contact.NewCard(identityB) {
			t.Fatalf("RequestAddress() card = %#v, want Bob card", got.exchange.Card)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for direct address handshake")
	}
}
