package security

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
)

const UserHashSize = 8

type UserHash [UserHashSize]byte

type Identity struct {
	privateKey *ecdh.PrivateKey
	userHash   UserHash
}

func GenerateIdentity() (*Identity, error) {
	privateKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate X25519 identity: %w", err)
	}
	return newIdentity(privateKey), nil
}

func IdentityFromPrivateKey(encoded []byte) (*Identity, error) {
	privateKey, err := ecdh.X25519().NewPrivateKey(encoded)
	if err != nil {
		return nil, fmt.Errorf("parse X25519 identity: %w", err)
	}
	return newIdentity(privateKey), nil
}

func (i *Identity) PrivateKeyBytes() []byte {
	return append([]byte(nil), i.privateKey.Bytes()...)
}

func (i *Identity) PublicKeyBytes() []byte {
	return append([]byte(nil), i.privateKey.PublicKey().Bytes()...)
}

func (i *Identity) UserHash() UserHash {
	return i.userHash
}

func newIdentity(privateKey *ecdh.PrivateKey) *Identity {
	digest := sha256.Sum256(privateKey.PublicKey().Bytes())
	var userHash UserHash
	copy(userHash[:], digest[:UserHashSize])
	return &Identity{privateKey: privateKey, userHash: userHash}
}
