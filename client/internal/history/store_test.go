package history

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorePersistsContactNameAndOutgoingMessage(t *testing.T) {
	directory := t.TempDir()
	store, err := Open(directory)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := store.SetContactName("0011223344556677", "Sachin"); err != nil {
		t.Fatalf("SetContactName() error = %v", err)
	}
	want, err := store.AddOutgoing("0011223344556677", "Are you nearby?")
	if err != nil {
		t.Fatalf("AddOutgoing() error = %v", err)
	}
	if want.State != StateWaitingForNode {
		t.Fatalf("message state = %q, want %q", want.State, StateWaitingForNode)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	reopened, err := Open(directory)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	defer reopened.Close()
	name, err := reopened.ContactName("0011223344556677")
	if err != nil {
		t.Fatalf("ContactName() error = %v", err)
	}
	if name != "Sachin" {
		t.Fatalf("contact name = %q, want Sachin", name)
	}
	messages, err := reopened.Messages("0011223344556677")
	if err != nil {
		t.Fatalf("Messages() error = %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("message count = %d, want 1", len(messages))
	}
	if messages[0].ID != want.ID || messages[0].Body != want.Body || messages[0].Direction != DirectionOutgoing {
		t.Fatalf("stored message = %#v, want %#v", messages[0], want)
	}

	info, err := os.Stat(filepath.Join(directory, databaseFileName))
	if err != nil {
		t.Fatalf("Stat(database) error = %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("database mode = %o, want 600", mode)
	}
}

func TestAddOutgoingRejectsInvalidMessage(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	tests := []struct {
		name string
		peer string
		body string
	}{
		{name: "blank body", peer: "0011223344556677", body: "   "},
		{name: "invalid peer", peer: "not-a-hash", body: "hello"},
		{name: "oversized body", peer: "0011223344556677", body: strings.Repeat("x", MaxMessageBytes+1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := store.AddOutgoing(test.peer, test.body); err == nil {
				t.Fatal("AddOutgoing() accepted invalid input")
			}
		})
	}
}

func TestContactNameUsesShortHashWhenNoAliasExists(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer store.Close()

	name, err := store.ContactName("0011223344556677")
	if err != nil {
		t.Fatalf("ContactName() error = %v", err)
	}
	if name != "Contact 44556677" {
		t.Fatalf("fallback name = %q, want %q", name, "Contact 44556677")
	}
}
