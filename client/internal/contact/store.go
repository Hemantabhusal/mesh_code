package contact

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const contactsFileName = "contacts.json"

type Store struct {
	directory string
}

type contactFile struct {
	Version  int    `json:"version"`
	Contacts []Card `json:"contacts"`
}

func NewStore(directory string) Store {
	return Store{directory: directory}
}

func (s Store) List() ([]Card, error) {
	path := filepath.Join(s.directory, contactsFileName)
	encoded, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read contacts: %w", err)
	}

	var stored contactFile
	if err := json.Unmarshal(encoded, &stored); err != nil {
		return nil, fmt.Errorf("decode contacts: %w", err)
	}
	if stored.Version != Version {
		return nil, fmt.Errorf("unsupported contacts file version %d", stored.Version)
	}
	for _, card := range stored.Contacts {
		if err := card.validate(); err != nil {
			return nil, fmt.Errorf("validate stored contact: %w", err)
		}
	}
	return append([]Card(nil), stored.Contacts...), nil
}

func (s Store) Save(card Card) error {
	if err := card.validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.directory, 0o700); err != nil {
		return fmt.Errorf("create profile directory: %w", err)
	}

	contacts, err := s.List()
	if err != nil {
		return err
	}
	for _, existing := range contacts {
		if existing.UserHash == card.UserHash {
			if existing.PublicKey != card.PublicKey {
				return fmt.Errorf("contact %s already has a different public key", card.UserHash)
			}
			return nil
		}
	}
	contacts = append(contacts, card)
	return s.write(contactFile{Version: Version, Contacts: contacts})
}

// Delete removes the card with the given user hash, if present. It is
// idempotent so callers can retry after a partial multi-store deletion.
func (s Store) Delete(userHash string) (bool, error) {
	contacts, err := s.List()
	if err != nil {
		return false, err
	}
	kept := contacts[:0]
	found := false
	for _, existing := range contacts {
		if existing.UserHash == userHash {
			found = true
			continue
		}
		kept = append(kept, existing)
	}
	if !found {
		return false, nil
	}
	if err := s.write(contactFile{Version: Version, Contacts: kept}); err != nil {
		return false, err
	}
	return true, nil
}

func (s Store) write(stored contactFile) error {
	encoded, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return fmt.Errorf("encode contacts: %w", err)
	}
	temporary, err := os.CreateTemp(s.directory, ".contacts-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary contacts file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return fmt.Errorf("restrict contacts file: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		temporary.Close()
		return fmt.Errorf("write contacts: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close contacts file: %w", err)
	}
	if err := os.Rename(temporaryPath, filepath.Join(s.directory, contactsFileName)); err != nil {
		return fmt.Errorf("replace contacts file: %w", err)
	}
	return nil
}
