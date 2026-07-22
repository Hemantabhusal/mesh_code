package security

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"

	"github.com/cloudflare/circl/hpke"
)

const (
	EncapsulatedKeySize   = 32
	authenticationTagSize = 16
	SealedOverhead        = EncapsulatedKeySize + authenticationTagSize
)

var (
	ErrAuthentication = errors.New("message authentication failed")
	hpkeSuite         = hpke.NewSuite(
		hpke.KEM_X25519_HKDF_SHA256,
		hpke.KDF_HKDF_SHA256,
		hpke.AEAD_ChaCha20Poly1305,
	)
	applicationInfoPrefix = []byte("np.edu.ioe.mesh/client-packet/v2\x00")
)

// Seal creates one self-contained authenticated HPKE payload. The Heltec nodes
// forward the returned bytes without accessing the plaintext or private keys.
func Seal(sender *Identity, recipientPublicKey, context, associatedData, plaintext []byte) ([]byte, error) {
	return sealWithRandom(rand.Reader, sender, recipientPublicKey, context, associatedData, plaintext)
}

func sealWithRandom(randomness io.Reader, sender *Identity, recipientPublicKey, context, associatedData, plaintext []byte) ([]byte, error) {
	if randomness == nil {
		return nil, errors.New("HPKE randomness is required")
	}
	if sender == nil || sender.privateKey == nil {
		return nil, errors.New("sender identity is required")
	}

	scheme := hpke.KEM_X25519_HKDF_SHA256.Scheme()
	senderPrivateKey, err := scheme.UnmarshalBinaryPrivateKey(sender.privateKey.Bytes())
	if err != nil {
		return nil, fmt.Errorf("import sender HPKE private key: %w", err)
	}
	recipientKey, err := scheme.UnmarshalBinaryPublicKey(recipientPublicKey)
	if err != nil {
		return nil, fmt.Errorf("import recipient HPKE public key: %w", err)
	}

	hpkeSender, err := hpkeSuite.NewSender(recipientKey, scopedInfo(context))
	if err != nil {
		return nil, fmt.Errorf("create HPKE sender: %w", err)
	}
	encapsulatedKey, sealer, err := hpkeSender.SetupAuth(randomness, senderPrivateKey)
	if err != nil {
		return nil, fmt.Errorf("set up authenticated HPKE sender: %w", err)
	}
	ciphertext, err := sealer.Seal(plaintext, associatedData)
	if err != nil {
		return nil, fmt.Errorf("seal authenticated HPKE message: %w", err)
	}

	sealed := make([]byte, 0, len(encapsulatedKey)+len(ciphertext))
	sealed = append(sealed, encapsulatedKey...)
	return append(sealed, ciphertext...), nil
}

// Open authenticates the claimed sender and decrypts one self-contained HPKE
// payload. The context and associated data must match the sender's values.
func Open(recipient *Identity, senderPublicKey, context, associatedData, sealed []byte) ([]byte, error) {
	if recipient == nil || recipient.privateKey == nil {
		return nil, errors.New("recipient identity is required")
	}
	if len(sealed) < SealedOverhead {
		return nil, fmt.Errorf("%w: protected payload is too short", ErrAuthentication)
	}

	scheme := hpke.KEM_X25519_HKDF_SHA256.Scheme()
	recipientPrivateKey, err := scheme.UnmarshalBinaryPrivateKey(recipient.privateKey.Bytes())
	if err != nil {
		return nil, fmt.Errorf("import recipient HPKE private key: %w", err)
	}
	senderKey, err := scheme.UnmarshalBinaryPublicKey(senderPublicKey)
	if err != nil {
		return nil, fmt.Errorf("import sender HPKE public key: %w", err)
	}

	receiver, err := hpkeSuite.NewReceiver(recipientPrivateKey, scopedInfo(context))
	if err != nil {
		return nil, fmt.Errorf("create HPKE receiver: %w", err)
	}
	opener, err := receiver.SetupAuth(sealed[:EncapsulatedKeySize], senderKey)
	if err != nil {
		return nil, fmt.Errorf("%w: set up receiver: %v", ErrAuthentication, err)
	}
	plaintext, err := opener.Open(sealed[EncapsulatedKeySize:], associatedData)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAuthentication, err)
	}
	return plaintext, nil
}

func scopedInfo(context []byte) []byte {
	info := make([]byte, 0, len(applicationInfoPrefix)+len(context))
	info = append(info, applicationInfoPrefix...)
	return append(info, context...)
}
