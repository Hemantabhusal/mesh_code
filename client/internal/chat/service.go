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
	// NodeID is the node currently hosting this peer, learned at pairing
	// time and from authenticated incoming packets. Zero means unknown.
	NodeID uint16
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
	return s.AddContactCard(card, validatedName)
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
	return s.AddContactCard(card, validatedName)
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

// AddContactCard stores an already-decoded contact card under a local alias.
// QR import and nearby pairing share this path so both apply identical
// validation, duplicate handling, and name rules.
func (s *Service) AddContactCard(card contact.Card, displayName string) (Contact, error) {
	displayName, err := validateContactDisplayName(displayName)
	if err != nil {
		return Contact{}, err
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
		nodeID, err := s.history.ContactNode(card.UserHash)
		if err != nil {
			return nil, fmt.Errorf("load node for contact %s: %w", card.UserHash, err)
		}
		contacts = append(contacts, Contact{Card: card, Name: name, NodeID: nodeID})
	}
	sort.SliceStable(contacts, func(left, right int) bool {
		return contacts[left].Name < contacts[right].Name
	})
	return contacts, nil
}

// SetContactNode records a peer's current hosting node (learned locator).
func (s *Service) SetContactNode(userHash string, nodeID uint16) error {
	return s.history.SetContactNode(userHash, nodeID)
}

// DeleteMessage removes a single locally stored message on this device only.
func (s *Service) DeleteMessage(messageID string) (bool, error) {
	return s.history.DeleteMessage(messageID)
}

// DeleteMessages removes the local conversation with one peer (both
// directions) while keeping the contact itself.
func (s *Service) DeleteMessages(peerHash string) (int64, error) {
	return s.history.DeleteMessages(peerHash)
}

// DeleteContact removes a peer entirely from this device: the stored public
// card, the local alias, and every local message with them. The peer's own
// profile and device are unaffected.
func (s *Service) DeleteContact(peerHash string) error {
	if _, err := s.history.DeleteContact(peerHash); err != nil {
		return err
	}
	_, err := s.contacts.Delete(peerHash)
	return err
}

func (s *Service) Messages(peerHash string) ([]history.Message, error) {
	return s.history.Messages(peerHash)
}
