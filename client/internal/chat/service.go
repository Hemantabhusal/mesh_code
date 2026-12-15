package chat

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/history"
)

type Contact struct {
	Card contact.Card
	Name string
}

type Service struct {
	contacts contact.Store
	history  *history.Store
}

func NewService(contacts contact.Store, historyStore *history.Store) *Service {
	return &Service{contacts: contacts, history: historyStore}
}

func (s *Service) ImportContact(imagePath, displayName string) (Contact, error) {
	validatedName, err := validateContactDisplayName(displayName)
	if err != nil {
		return Contact{}, err
	}

	card, err := contact.ReadQRImage(imagePath)
	if err != nil {
		return Contact{}, err
	}
	return s.saveImportedContact(card, validatedName)
}

func (s *Service) ImportContactFromReader(reader io.Reader, displayName string) (Contact, error) {
	validatedName, err := validateContactDisplayName(displayName)
	if err != nil {
		return Contact{}, err
	}

	card, err := contact.ReadQRImageFromReader(reader)
	if err != nil {
		return Contact{}, err
	}
	return s.saveImportedContact(card, validatedName)
}

func validateContactDisplayName(displayName string) (string, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return "", fmt.Errorf("contact name cannot be empty")
	}
	if len([]rune(displayName)) > 64 {
		return "", fmt.Errorf("contact name exceeds 64 characters")
	}
	return displayName, nil
}

func (s *Service) saveImportedContact(card contact.Card, displayName string) (Contact, error) {
	if err := s.contacts.Save(card); err != nil {
		return Contact{}, err
	}
	if err := s.history.SetContactName(card.UserHash, displayName); err != nil {
		return Contact{}, err
	}
	return Contact{Card: card, Name: displayName}, nil
}

func (s *Service) Contacts() ([]Contact, error) {
	cards, err := s.contacts.List()
	if err != nil {
		return nil, err
	}
	contacts := make([]Contact, 0, len(cards))
	for _, card := range cards {
		name, err := s.history.ContactName(card.UserHash)
		if err != nil {
			return nil, fmt.Errorf("load name for contact %s: %w", card.UserHash, err)
		}
		contacts = append(contacts, Contact{Card: card, Name: name})
	}
	sort.SliceStable(contacts, func(left, right int) bool {
		return contacts[left].Name < contacts[right].Name
	})
	return contacts, nil
}

func (s *Service) Messages(peerHash string) ([]history.Message, error) {
	return s.history.Messages(peerHash)
}
