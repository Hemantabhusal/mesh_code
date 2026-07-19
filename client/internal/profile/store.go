package profile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const identityFileName = "identity.key"

type Store struct {
	directory string
}

func NewStore(directory string) Store {
	return Store{directory: directory}
}

func (s Store) LoadOrCreate() (*security.Identity, error) {
	if err := os.MkdirAll(s.directory, 0o700); err != nil {
		return nil, fmt.Errorf("create profile directory: %w", err)
	}

	path := filepath.Join(s.directory, identityFileName)
	encoded, err := os.ReadFile(path)
	if err == nil {
		identity, parseErr := security.IdentityFromPrivateKey(encoded)
		if parseErr != nil {
			return nil, fmt.Errorf("load client identity: %w", parseErr)
		}
		return identity, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read client identity: %w", err)
	}

	identity, err := security.GenerateIdentity()
	if err != nil {
		return nil, err
	}
	if err := writePrivateFile(path, identity.PrivateKeyBytes()); err != nil {
		return nil, fmt.Errorf("store client identity: %w", err)
	}
	return identity, nil
}

func writePrivateFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}

	writeErr := error(nil)
	if _, err := file.Write(data); err != nil {
		writeErr = err
	}
	if err := file.Close(); writeErr == nil {
		writeErr = err
	}
	return writeErr
}
