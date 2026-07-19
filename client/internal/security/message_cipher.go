package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

const (
	aesKeySize     = 32
	gcmNonceSize   = 12
	gcmTagSize     = 16
	SealedOverhead = gcmNonceSize + gcmTagSize
	keyContext     = "mesh/v1/client-message"
)

var ErrAuthentication = errors.New("message authentication failed")

func Seal(sender *Identity, recipientPublicKey []byte, messageID [16]byte, associatedData, plaintext []byte) ([]byte, error) {
	aead, err := messageAEAD(sender, recipientPublicKey, messageID)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate message nonce: %w", err)
	}

	sealed := make([]byte, 0, len(nonce)+len(plaintext)+aead.Overhead())
	sealed = append(sealed, nonce...)
	sealed = aead.Seal(sealed, nonce, plaintext, associatedData)
	return sealed, nil
}

func Open(recipient *Identity, senderPublicKey []byte, messageID [16]byte, associatedData, sealed []byte) ([]byte, error) {
	aead, err := messageAEAD(recipient, senderPublicKey, messageID)
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize()+aead.Overhead() {
		return nil, fmt.Errorf("%w: ciphertext is too short", ErrAuthentication)
	}

	nonce := sealed[:aead.NonceSize()]
	ciphertext := sealed[aead.NonceSize():]
	plaintext, err := aead.Open(nil, nonce, ciphertext, associatedData)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAuthentication, err)
	}
	return plaintext, nil
}

func messageAEAD(local *Identity, peerPublicKey []byte, messageID [16]byte) (cipher.AEAD, error) {
	if local == nil || local.privateKey == nil {
		return nil, errors.New("local identity is required")
	}
	peer, err := ecdh.X25519().NewPublicKey(peerPublicKey)
	if err != nil {
		return nil, fmt.Errorf("parse peer X25519 key: %w", err)
	}
	sharedSecret, err := local.privateKey.ECDH(peer)
	if err != nil {
		return nil, fmt.Errorf("derive X25519 shared secret: %w", err)
	}
	key, err := hkdf.Key(sha256.New, sharedSecret, messageID[:], keyContext, aesKeySize)
	if err != nil {
		return nil, fmt.Errorf("derive message key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create AES-GCM: %w", err)
	}
	return aead, nil
}
