package discovery

import (
	"encoding/hex"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func testIdentity(t *testing.T) *security.Identity {
	t.Helper()
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	return identity
}

func TestAnnounceRoundTripMatchesContactCard(t *testing.T) {
	identity := testIdentity(t)
	nonce, err := NewNonce()
	if err != nil {
		t.Fatalf("NewNonce() error = %v", err)
	}
	encoded, err := BuildAnnounce(1, identity, "mesh-client-a", nonce)
	if err != nil {
		t.Fatalf("BuildAnnounce() error = %v", err)
	}
	if len(encoded) > protocol.MaxPacketSize {
		t.Fatalf("announce length = %d, exceeds packet limit", len(encoded))
	}
	announcement, err := DecodeAnnouncement(encoded)
	if err != nil {
		t.Fatalf("DecodeAnnouncement() error = %v", err)
	}
	if announcement.Kind != protocol.PacketTypeContactAnnounce ||
		announcement.SourceNode != 1 ||
		announcement.DestinationNode != protocol.BroadcastNodeID ||
		announcement.Label != "mesh-client-a" ||
		announcement.Nonce != nonce {
		t.Fatalf("announcement = %#v", announcement)
	}
	card, err := announcement.Card()
	if err != nil {
		t.Fatalf("Card() error = %v", err)
	}
	if card != contact.NewCard(identity) {
		t.Fatalf("card = %#v, want sender's own card %#v", card, contact.NewCard(identity))
	}
}

func TestAcceptRoundTripAddressesAnnouncerNode(t *testing.T) {
	announcer := testIdentity(t)
	acceptor := testIdentity(t)
	nonce, err := NewNonce()
	if err != nil {
		t.Fatalf("NewNonce() error = %v", err)
	}
	announcerHash := protocolHash(announcer)
	encoded, err := BuildAccept(4, 1, acceptor, announcerHash, "mesh-client-z", nonce)
	if err != nil {
		t.Fatalf("BuildAccept() error = %v", err)
	}
	announcement, err := DecodeAnnouncement(encoded)
	if err != nil {
		t.Fatalf("DecodeAnnouncement() error = %v", err)
	}
	if announcement.Kind != protocol.PacketTypeContactAccept ||
		announcement.SourceNode != 4 ||
		announcement.DestinationNode != 1 ||
		announcement.RecipientHash != announcerHash ||
		announcement.Label != "mesh-client-z" {
		t.Fatalf("announcement = %#v", announcement)
	}
	card, err := announcement.Card()
	if err != nil {
		t.Fatalf("Card() error = %v", err)
	}
	if card != contact.NewCard(acceptor) {
		t.Fatalf("card = %#v, want acceptor card %#v", card, contact.NewCard(acceptor))
	}
}

func TestDecodeRejectsTamperedPublicKey(t *testing.T) {
	identity := testIdentity(t)
	nonce, err := NewNonce()
	if err != nil {
		t.Fatalf("NewNonce() error = %v", err)
	}
	encoded, err := BuildAnnounce(1, identity, "peer", nonce)
	if err != nil {
		t.Fatalf("BuildAnnounce() error = %v", err)
	}
	// Flip one public-key payload byte; the embedded hash must no longer match.
	offset := protocol.HeaderSize + 2 + len("peer")
	encoded[offset] ^= 0xff
	if _, err := DecodeAnnouncement(encoded); err == nil {
		t.Fatal("DecodeAnnouncement() accepted a tampered public key")
	}
}

func TestVerificationCodeIsSymmetricAndBoundToBothKeys(t *testing.T) {
	identityA := testIdentity(t)
	identityB := testIdentity(t)
	var pubA, pubB [32]byte
	copy(pubA[:], identityA.PublicKeyBytes())
	copy(pubB[:], identityB.PublicKeyBytes())
	nonceA, err := NewNonce()
	if err != nil {
		t.Fatalf("NewNonce() error = %v", err)
	}
	nonceB, err := NewNonce()
	if err != nil {
		t.Fatalf("NewNonce() error = %v", err)
	}
	codeAB := VerificationCode(pubA, pubB, nonceA, nonceB)
	codeBA := VerificationCode(pubB, pubA, nonceB, nonceA)
	if codeAB != codeBA {
		t.Fatalf("codes differ: announcer %q, acceptor %q", codeAB, codeBA)
	}
	if len(codeAB) != 6 {
		t.Fatalf("code = %q, want 6 digits", codeAB)
	}
	if _, err := hex.DecodeString(codeAB); err != nil {
		t.Fatalf("code %q is not numeric hex-decodable: %v", codeAB, err)
	}
	// Swapping in a substitute key (MITM) must change the code.
	substitute := testIdentity(t)
	var pubSubstitute [32]byte
	copy(pubSubstitute[:], substitute.PublicKeyBytes())
	if VerificationCode(pubA, pubSubstitute, nonceA, nonceB) == codeAB {
		t.Fatal("verification code did not change for a substituted key")
	}
}

func TestSanitizeLabelBoundsAndStripsUnsafeCharacters(t *testing.T) {
	label := SanitizeLabel("  my \"peer\" \\ long-label-name-here  ")
	if len(label) > MaxLabelBytes {
		t.Fatalf("label %q exceeds %d bytes", label, MaxLabelBytes)
	}
	for _, r := range label {
		if r == '"' || r == '\\' {
			t.Fatalf("label %q contains an unsafe character", label)
		}
	}
}
