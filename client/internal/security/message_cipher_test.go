package security

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/cloudflare/circl/hpke"
)

func TestSealAndOpenAuthenticatedMessage(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	info := testInfo(sender, recipient)
	aad := []byte("immutable outer fields")
	plaintext := []byte("short offline message")

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), info, aad, plaintext)
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	if len(sealed) != len(plaintext)+SealedOverhead {
		t.Fatalf("sealed length = %d, want %d", len(sealed), len(plaintext)+SealedOverhead)
	}
	if SealedOverhead != 48 {
		t.Fatalf("SealedOverhead = %d, want 48", SealedOverhead)
	}

	opened, err := Open(recipient, sender.PublicKeyBytes(), info, aad, sealed)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if !bytes.Equal(opened, plaintext) {
		t.Fatalf("opened plaintext = %q, want %q", opened, plaintext)
	}
}

func TestSealUsesFreshEncapsulation(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	info := testInfo(sender, recipient)
	plaintext := []byte("same message")

	first, err := Seal(sender, recipient.PublicKeyBytes(), info, nil, plaintext)
	if err != nil {
		t.Fatalf("first Seal() error = %v", err)
	}
	second, err := Seal(sender, recipient.PublicKeyBytes(), info, nil, plaintext)
	if err != nil {
		t.Fatalf("second Seal() error = %v", err)
	}
	if bytes.Equal(first[:EncapsulatedKeySize], second[:EncapsulatedKeySize]) {
		t.Fatal("Seal() reused the HPKE encapsulated key")
	}
}

func TestOpenRejectsModifiedCiphertext(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	info := testInfo(sender, recipient)

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), info, nil, []byte("message"))
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	sealed[len(sealed)-1] ^= 0x01

	if _, err := Open(recipient, sender.PublicKeyBytes(), info, nil, sealed); err == nil {
		t.Fatal("Open() accepted modified ciphertext")
	}
}

func TestOpenRejectsModifiedAssociatedData(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	info := testInfo(sender, recipient)

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), info, []byte("header-a"), []byte("message"))
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	if _, err := Open(recipient, sender.PublicKeyBytes(), info, []byte("header-b"), sealed); err == nil {
		t.Fatal("Open() accepted modified associated data")
	}
}

func TestOpenRejectsModifiedInfo(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	info := testInfo(sender, recipient)

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), info, nil, []byte("message"))
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	modifiedInfo := append([]byte(nil), info...)
	modifiedInfo[0] ^= 0xff

	if _, err := Open(recipient, sender.PublicKeyBytes(), modifiedInfo, nil, sealed); err == nil {
		t.Fatal("Open() accepted modified HPKE info")
	}
}

func TestOpenRejectsWrongSender(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	wrongSender := mustIdentity(t)
	info := testInfo(sender, recipient)

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), info, nil, []byte("message"))
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	if _, err := Open(recipient, wrongSender.PublicKeyBytes(), info, nil, sealed); err == nil {
		t.Fatal("Open() accepted a ciphertext under the wrong sender identity")
	}
}

func TestOpenRejectsWrongRecipient(t *testing.T) {
	sender := mustIdentity(t)
	recipient := mustIdentity(t)
	wrongRecipient := mustIdentity(t)
	info := testInfo(sender, recipient)

	sealed, err := Seal(sender, recipient.PublicKeyBytes(), info, nil, []byte("message"))
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}

	if _, err := Open(wrongRecipient, sender.PublicKeyBytes(), info, nil, sealed); err == nil {
		t.Fatal("Open() accepted a ciphertext intended for another identity")
	}
}

func TestOpenRejectsTruncatedPayload(t *testing.T) {
	recipient := mustIdentity(t)
	sender := mustIdentity(t)

	if _, err := Open(recipient, sender.PublicKeyBytes(), testInfo(sender, recipient), nil, make([]byte, SealedOverhead-1)); err == nil {
		t.Fatal("Open() accepted a payload shorter than the HPKE overhead")
	}
}

func TestSelectedSuiteMatchesRFC9180AuthVector(t *testing.T) {
	scheme := hpke.KEM_X25519_HKDF_SHA256.Scheme()
	recipientPrivate, err := scheme.UnmarshalBinaryPrivateKey(mustDecodeHex(t, "3ca22a6d1cda1bb9480949ec5329d3bf0b080ca4c45879c95eddb55c70b80b82"))
	if err != nil {
		t.Fatalf("import recipient vector key: %v", err)
	}
	recipientPublic, err := scheme.UnmarshalBinaryPublicKey(mustDecodeHex(t, "1a478716d63cb2e16786ee93004486dc151e988b34b475043d3e0175bdb01c44"))
	if err != nil {
		t.Fatalf("import recipient vector public key: %v", err)
	}
	senderPrivate, err := scheme.UnmarshalBinaryPrivateKey(mustDecodeHex(t, "2def0cb58ffcf83d1062dd085c8aceca7f4c0c3fd05912d847b61f3e54121f05"))
	if err != nil {
		t.Fatalf("import sender vector key: %v", err)
	}
	senderPublic, err := scheme.UnmarshalBinaryPublicKey(mustDecodeHex(t, "f0f4f9e96c54aeed3f323de8534fffd7e0577e4ce269896716bcb95643c8712b"))
	if err != nil {
		t.Fatalf("import sender vector public key: %v", err)
	}

	info := mustDecodeHex(t, "4f6465206f6e2061204772656369616e2055726e")
	sender, err := hpkeSuite.NewSender(recipientPublic, info)
	if err != nil {
		t.Fatalf("create vector sender: %v", err)
	}
	encapsulationSeed := mustDecodeHex(t, "938d3daa5a8904540bc24f48ae90eed3f4f7f11839560597b55e7c9598c996c0")
	encapsulatedKey, sealer, err := sender.SetupAuth(bytes.NewReader(encapsulationSeed), senderPrivate)
	if err != nil {
		t.Fatalf("set up vector sender: %v", err)
	}
	if want := mustDecodeHex(t, "f7674cc8cd7baa5872d1f33dbaffe3314239f6197ddf5ded1746760bfc847e0e"); !bytes.Equal(encapsulatedKey, want) {
		t.Fatalf("encapsulated key = %x, want %x", encapsulatedKey, want)
	}

	plaintext := mustDecodeHex(t, "4265617574792069732074727574682c20747275746820626561757479")
	aad := mustDecodeHex(t, "436f756e742d30")
	ciphertext, err := sealer.Seal(plaintext, aad)
	if err != nil {
		t.Fatalf("seal vector plaintext: %v", err)
	}
	if want := mustDecodeHex(t, "ab1a13c9d4f01a87ec3440dbd756e2677bd2ecf9df0ce7ed73869b98e00c09be111cb9fdf077347aeb88e61bdf"); !bytes.Equal(ciphertext, want) {
		t.Fatalf("ciphertext = %x, want %x", ciphertext, want)
	}

	receiver, err := hpkeSuite.NewReceiver(recipientPrivate, info)
	if err != nil {
		t.Fatalf("create vector receiver: %v", err)
	}
	opener, err := receiver.SetupAuth(encapsulatedKey, senderPublic)
	if err != nil {
		t.Fatalf("set up vector receiver: %v", err)
	}
	opened, err := opener.Open(ciphertext, aad)
	if err != nil {
		t.Fatalf("open vector ciphertext: %v", err)
	}
	if !bytes.Equal(opened, plaintext) {
		t.Fatalf("opened vector plaintext = %x, want %x", opened, plaintext)
	}
}

func TestSealAndOpenMatchDeterministicApplicationVector(t *testing.T) {
	recipient, err := IdentityFromPrivateKey(mustDecodeHex(t, "3ca22a6d1cda1bb9480949ec5329d3bf0b080ca4c45879c95eddb55c70b80b82"))
	if err != nil {
		t.Fatalf("create recipient identity: %v", err)
	}
	sender, err := IdentityFromPrivateKey(mustDecodeHex(t, "2def0cb58ffcf83d1062dd085c8aceca7f4c0c3fd05912d847b61f3e54121f05"))
	if err != nil {
		t.Fatalf("create sender identity: %v", err)
	}
	if want := mustDecodeHex(t, "1a478716d63cb2e16786ee93004486dc151e988b34b475043d3e0175bdb01c44"); !bytes.Equal(recipient.PublicKeyBytes(), want) {
		t.Fatalf("recipient public key = %x, want %x", recipient.PublicKeyBytes(), want)
	}
	if want := mustDecodeHex(t, "f0f4f9e96c54aeed3f323de8534fffd7e0577e4ce269896716bcb95643c8712b"); !bytes.Equal(sender.PublicKeyBytes(), want) {
		t.Fatalf("sender public key = %x, want %x", sender.PublicKeyBytes(), want)
	}

	context := mustDecodeHex(t, "4f6465206f6e2061204772656369616e2055726e")
	aad := mustDecodeHex(t, "436f756e742d30")
	plaintext := mustDecodeHex(t, "4265617574792069732074727574682c20747275746820626561757479")
	seed := mustDecodeHex(t, "938d3daa5a8904540bc24f48ae90eed3f4f7f11839560597b55e7c9598c996c0")

	scheme := hpke.KEM_X25519_HKDF_SHA256.Scheme()
	recipientPublic, err := scheme.UnmarshalBinaryPublicKey(recipient.PublicKeyBytes())
	if err != nil {
		t.Fatalf("import expected recipient key: %v", err)
	}
	senderPrivate, err := scheme.UnmarshalBinaryPrivateKey(sender.PrivateKeyBytes())
	if err != nil {
		t.Fatalf("import expected sender key: %v", err)
	}
	expectedInfo := append([]byte("np.edu.ioe.mesh/client-packet/v2\x00"), context...)
	vectorSender, err := hpkeSuite.NewSender(recipientPublic, expectedInfo)
	if err != nil {
		t.Fatalf("create expected sender: %v", err)
	}
	expectedEncapsulation, expectedSealer, err := vectorSender.SetupAuth(bytes.NewReader(seed), senderPrivate)
	if err != nil {
		t.Fatalf("set up expected sender: %v", err)
	}
	expectedCiphertext, err := expectedSealer.Seal(plaintext, aad)
	if err != nil {
		t.Fatalf("seal expected plaintext: %v", err)
	}
	expected := append(append([]byte(nil), expectedEncapsulation...), expectedCiphertext...)

	sealed, err := sealWithRandom(bytes.NewReader(seed), sender, recipient.PublicKeyBytes(), context, aad, plaintext)
	if err != nil {
		t.Fatalf("sealWithRandom() error = %v", err)
	}
	if !bytes.Equal(sealed, expected) {
		t.Fatalf("application sealed payload = %x, want %x", sealed, expected)
	}
	opened, err := Open(recipient, sender.PublicKeyBytes(), context, aad, sealed)
	if err != nil {
		t.Fatalf("Open() deterministic vector error = %v", err)
	}
	if !bytes.Equal(opened, plaintext) {
		t.Fatalf("opened deterministic plaintext = %x, want %x", opened, plaintext)
	}
}

func testInfo(sender, recipient *Identity) []byte {
	info := []byte("mesh/v2/data/")
	senderHash := sender.UserHash()
	recipientHash := recipient.UserHash()
	info = append(info, senderHash[:]...)
	return append(info, recipientHash[:]...)
}

func mustIdentity(t *testing.T) *Identity {
	t.Helper()
	identity, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	return identity
}

func mustDecodeHex(t *testing.T, encoded string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode test vector: %v", err)
	}
	return decoded
}
