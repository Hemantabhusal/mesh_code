package contact

import (
	"encoding/json"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func TestCardRoundTripPreservesPublicIdentity(t *testing.T) {
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}

	original := NewCard(identity)
	payload, err := original.Marshal()
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	decoded, err := Parse(payload)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if decoded.PublicKey != original.PublicKey {
		t.Fatal("decoded public key differs from original")
	}
	if decoded.UserHash != original.UserHash {
		t.Fatalf("decoded user hash = %q, want %q", decoded.UserHash, original.UserHash)
	}
}

func TestParseRejectsHashThatDoesNotMatchPublicKey(t *testing.T) {
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	card := NewCard(identity)
	card.UserHash = "0011223344556677"
	payload, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	if _, err := Parse(payload); err == nil {
		t.Fatal("Parse() accepted a mismatched user hash")
	}
}

func TestParseRejectsUnsupportedVersion(t *testing.T) {
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	card := NewCard(identity)
	card.Version = Version + 1
	payload, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	if _, err := Parse(payload); err == nil {
		t.Fatal("Parse() accepted an unsupported contact version")
	}
}
