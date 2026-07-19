package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreCreatesAndReloadsIdentity(t *testing.T) {
	directory := t.TempDir()
	store := NewStore(directory)

	created, err := store.LoadOrCreate()
	if err != nil {
		t.Fatalf("first LoadOrCreate() error = %v", err)
	}
	reloaded, err := store.LoadOrCreate()
	if err != nil {
		t.Fatalf("second LoadOrCreate() error = %v", err)
	}
	if reloaded.UserHash() != created.UserHash() {
		t.Fatal("reloaded identity differs from created identity")
	}

	info, err := os.Stat(filepath.Join(directory, identityFileName))
	if err != nil {
		t.Fatalf("Stat(identity file) error = %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("identity file mode = %o, want 600", got)
	}
}

func TestStoreRejectsInvalidIdentityFile(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, identityFileName), []byte("invalid"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	_, err := NewStore(directory).LoadOrCreate()
	if err == nil {
		t.Fatal("LoadOrCreate() accepted an invalid identity file")
	}
}
