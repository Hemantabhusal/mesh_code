package contact

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func TestStoreSavesAndReloadsContact(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(directory)
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	want := NewCard(identity)

	if err := store.Save(want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("List() = %#v, want one saved contact", got)
	}

	info, err := os.Stat(filepath.Join(directory, contactsFileName))
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if gotMode := info.Mode().Perm(); gotMode != 0o600 {
		t.Fatalf("contacts file mode = %o, want 600", gotMode)
	}
}

func TestStoreTreatsRepeatedImportAsSameContact(t *testing.T) {
	store := NewStore(t.TempDir())
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	card := NewCard(identity)

	if err := store.Save(card); err != nil {
		t.Fatalf("first Save() error = %v", err)
	}
	if err := store.Save(card); err != nil {
		t.Fatalf("second Save() error = %v", err)
	}
	contacts, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(contacts) != 1 {
		t.Fatalf("contact count = %d, want 1", len(contacts))
	}
}

func TestStoreRejectsCorruptContactFile(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, contactsFileName), []byte("not-json"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if _, err := NewStore(directory).List(); err == nil {
		t.Fatal("List() accepted a corrupt contacts file")
	}
}
