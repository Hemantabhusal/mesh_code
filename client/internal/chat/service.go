package chat

import (
	"fmt"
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
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return Contact{}, fmt.Errorf("contact name cannot be empty")
	}
	if len([]rune(displayName)) > 64 {
		return Contact{}, fmt.Errorf("contact name exceeds 64 characters")
	}

	card, err := contact.ReadQRImage(imagePath)
	if err != nil {
		return Contact{}, err
	}
	return s.AddContactCard(card, displayName)
}

// AddContactCard stores an already-decoded contact card under a local alias.
// QR import and nearby-radio pairing share this path so both apply identical
// validation, duplicate handling, and name rules.
func (s *Service) AddContactCard(card contact.Card, displayName string) (Contact, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return Contact{}, fmt.Errorf("contact name cannot be empty")
	}
	if len([]rune(displayName)) > 64 {
		return Contact{}, fmt.Errorf("contact name exceeds 64 characters")
	}
	if _, err := card.Marshal(); err != nil {
		return Contact{}, err
	}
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
