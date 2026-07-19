package security

import (
	"bytes"
	"testing"
)

func TestIdentityCanBeRestoredFromPrivateKey(t *testing.T) {
	original, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}

	restored, err := IdentityFromPrivateKey(original.PrivateKeyBytes())
	if err != nil {
		t.Fatalf("IdentityFromPrivateKey() error = %v", err)
	}
	if !bytes.Equal(restored.PublicKeyBytes(), original.PublicKeyBytes()) {
		t.Fatal("restored public key does not match original")
	}
	if restored.UserHash() != original.UserHash() {
		t.Fatal("restored user hash does not match original")
	}
}
