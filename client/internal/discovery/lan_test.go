package discovery

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func loopbackLANSession(t *testing.T, identity *security.Identity, label string, nodeID uint16) (*LANSession, LANPeer, [16]byte) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	nonce, err := NewNonce()
	if err != nil {
		t.Fatalf("NewNonce() error = %v", err)
	}
	session := ListenLAN(identity, label, nonce, listener, nodeID)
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
	sessionA, _, nonceA := loopbackLANSession(t, identityA, "alice-laptop", 1)
	sessionB, peerB, nonceB := loopbackLANSession(t, identityB, "bob-laptop", 4)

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
		if got.exchange.Nonce != nonceB || got.exchange.Label != "bob-laptop" || got.exchange.NodeID != 4 {
			t.Fatalf("response exchange = %#v, want Bob nonce/label/node 4", got.exchange)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for handshake response")
	}
	if requestSeenByB.Card != contact.NewCard(identityA) || requestSeenByB.Nonce != nonceA ||
		requestSeenByB.NodeID != 1 {
		t.Fatalf("request seen by Bob = %#v, want Alice card/nonce/node 1", requestSeenByB)
	}
}

func TestLANHandshakeReject(t *testing.T) {
	identityA := testIdentity(t)
	identityB := testIdentity(t)
	sessionA, _, _ := loopbackLANSession(t, identityA, "alice-laptop", 1)
	sessionB, peerB, _ := loopbackLANSession(t, identityB, "bob-laptop", 4)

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
