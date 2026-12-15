package contact

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"

	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const (
	Version          = 1
	contactScheme    = "mesh-contact"
	x25519PublicSize = 32
)

type Card struct {
	Scheme    string `json:"scheme"`
	Version   int    `json:"version"`
	PublicKey string `json:"public_key"`
	UserHash  string `json:"user_hash"`
}

func NewCard(identity *security.Identity) Card {
	return CardFromPublicKey(identity.PublicKeyBytes())
}

// CardFromPublicKey builds a validated-shape card from raw X25519 public-key
// bytes. It derives the user hash the same way identity creation does, so a
// card built from a received announcement matches the sender's own card.
func CardFromPublicKey(publicKey []byte) Card {
	digest := sha256.Sum256(publicKey)
	var userHash security.UserHash
	copy(userHash[:], digest[:security.UserHashSize])
	return Card{
		Scheme:    contactScheme,
		Version:   Version,
		PublicKey: base64.RawURLEncoding.EncodeToString(publicKey),
		UserHash:  hex.EncodeToString(userHash[:]),
	}
}

func (c Card) Marshal() ([]byte, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(c)
	if err != nil {
		return nil, fmt.Errorf("encode contact card: %w", err)
	}
	return payload, nil
}

func Parse(payload []byte) (Card, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()

	var card Card
	if err := decoder.Decode(&card); err != nil {
		return Card{}, fmt.Errorf("decode contact card: %w", err)
	}
	if err := ensureJSONEnd(decoder); err != nil {
		return Card{}, err
	}
	if err := card.validate(); err != nil {
		return Card{}, err
	}
	return card, nil
}

func (c Card) Hash() (security.UserHash, error) {
	decoded, err := hex.DecodeString(c.UserHash)
	if err != nil || len(decoded) != security.UserHashSize {
		return security.UserHash{}, fmt.Errorf("invalid contact user hash")
	}
	var hash security.UserHash
	copy(hash[:], decoded)
	return hash, nil
}

// PublicKeyBytes returns the validated X25519 public key carried by the card.
func (c Card) PublicKeyBytes() ([]byte, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	publicKey, err := base64.RawURLEncoding.DecodeString(c.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("decode contact public key: %w", err)
	}
	return publicKey, nil
}

func (c Card) validate() error {
	if c.Scheme != contactScheme {
		return fmt.Errorf("unsupported contact scheme %q", c.Scheme)
	}
	if c.Version != Version {
		return fmt.Errorf("unsupported contact version %d", c.Version)
	}

	publicKey, err := base64.RawURLEncoding.DecodeString(c.PublicKey)
	if err != nil || len(publicKey) != x25519PublicSize {
		return fmt.Errorf("invalid X25519 public key")
	}
	hash, err := c.Hash()
	if err != nil {
		return err
	}
	digest := sha256.Sum256(publicKey)
	var derived security.UserHash
	copy(derived[:], digest[:security.UserHashSize])
	if hash != derived {
		return fmt.Errorf("contact user hash does not match public key")
	}
	return nil
}

func ensureJSONEnd(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("contact card contains trailing data")
		}
		return fmt.Errorf("decode contact card: %w", err)
	}
	return nil
}
