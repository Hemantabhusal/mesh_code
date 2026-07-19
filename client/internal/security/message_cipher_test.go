package security

import (
	"bytes"
	"testing"
)

func TestSealAndOpenMessage(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	messageID := [16]byte{1, 2, 3, 4}
	aad := []byte("outer packet header")
	plaintext := []byte("short offline message")

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), messageID, aad, plaintext)
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	if len(sealed) != len(plaintext)+SealedOverhead {
		t.Fatalf("sealed length = %d, want %d", len(sealed), len(plaintext)+SealedOverhead)
	}

	opened, err := Open(recipient, sender.PublicKeyBytes(), messageID, aad, sealed)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if !bytes.Equal(opened, plaintext) {
		t.Fatalf("opened plaintext = %q, want %q", opened, plaintext)
	}
}

func TestOpenRejectsModifiedCiphertext(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	messageID := [16]byte{5}

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), messageID, nil, []byte("message"))
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	sealed[len(sealed)-1] ^= 0x01

	if _, err := Open(recipient, sender.PublicKeyBytes(), messageID, nil, sealed); err == nil {
		t.Fatal("Open() accepted modified ciphertext")
	}
}

func TestOpenRejectsModifiedAssociatedData(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	messageID := [16]byte{6}

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), messageID, []byte("header-a"), []byte("message"))
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	if _, err := Open(recipient, sender.PublicKeyBytes(), messageID, []byte("header-b"), sealed); err == nil {
		t.Fatal("Open() accepted modified associated data")
	}
}

func TestOpenRejectsWrongRecipient(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	wrongRecipient := mustIdentity(t)
	messageID := [16]byte{7}

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), messageID, nil, []byte("message"))
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	if _, err := Open(wrongRecipient, sender.PublicKeyBytes(), messageID, nil, sealed); err == nil {
		t.Fatal("Open() accepted a ciphertext intended for another identity")
	}
}

func mustIdentity(t *testing.T) *Identity {
	t.Helper()
	identity, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	return identity
}
