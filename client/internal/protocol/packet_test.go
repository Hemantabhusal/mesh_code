package protocol

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestPacketBinaryRoundTrip(t *testing.T) {
	want := Packet{
		Header: Header{
			Version:         Version2,
			Type:            PacketTypeData,
			Flags:           FlagAckRequested,
			TTL:             2,
			SourceNode:      1,
			DestinationNode: 4,
			NextHopNode:     2,
			MessageID: MessageID{
				0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
				0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
			},
			SenderHash:    SenderHash{0x90, 0x91, 0x92, 0x93, 0x94, 0x95, 0x96, 0x97},
			RecipientHash: RecipientHash{0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5, 0xa6, 0xa7},
		},
		Payload: []byte("encrypted payload"),
	}

	encoded, err := want.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary() error = %v", err)
	}
	if len(encoded) != HeaderSize+len(want.Payload) {
		t.Fatalf("encoded length = %d, want %d", len(encoded), HeaderSize+len(want.Payload))
	}

	got, err := UnmarshalPacket(encoded)
	if err != nil {
		t.Fatalf("UnmarshalPacket() error = %v", err)
	}
	if got.Header != want.Header {
		t.Fatalf("decoded header = %#v, want %#v", got.Header, want.Header)
	}
	if !bytes.Equal(got.Payload, want.Payload) {
		t.Fatalf("decoded payload = %x, want %x", got.Payload, want.Payload)
	}
}

func TestHeaderUsesSharedVersion2GoldenEncoding(t *testing.T) {
	header := Header{
		Version:         Version2,
		Type:            PacketTypeData,
		Flags:           FlagAckRequested,
		TTL:             2,
		SourceNode:      0x0102,
		DestinationNode: 0x0304,
		NextHopNode:     0x0506,
		MessageID: MessageID{
			0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
			0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
		},
		SenderHash:    SenderHash{0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5, 0xa6, 0xa7},
		RecipientHash: RecipientHash{0xb0, 0xb1, 0xb2, 0xb3, 0xb4, 0xb5, 0xb6, 0xb7},
	}
	want := sharedHeaderGolden(t)

	packet := Packet{Header: header, Payload: make([]byte, 42)}
	encoded, err := packet.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary() error = %v", err)
	}
	if HeaderSize != 44 {
		t.Fatalf("HeaderSize = %d, want 44", HeaderSize)
	}
	if MaxPacketSize != 220 {
		t.Fatalf("MaxPacketSize = %d, want 220", MaxPacketSize)
	}
	if !bytes.Equal(encoded[:HeaderSize], want) {
		t.Fatalf("encoded header = %x, want %x", encoded[:HeaderSize], want)
	}
}

func sharedHeaderGolden(t *testing.T) []byte {
	t.Helper()
	encoded, err := os.ReadFile("../../../protocol/testdata/header_v2.hex")
	if err != nil {
		t.Fatalf("read shared header vector: %v", err)
	}
	decoded, err := hex.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		t.Fatalf("decode shared header vector: %v", err)
	}
	if len(decoded) != HeaderSize {
		t.Fatalf("shared header vector length = %d, want %d", len(decoded), HeaderSize)
	}
	return decoded
}

func TestAssociatedDataExcludesMutableRelayFields(t *testing.T) {
	header := validPacket().Header
	want, err := header.AssociatedData(80)
	if err != nil {
		t.Fatalf("AssociatedData() error = %v", err)
	}

	header.Flags = FlagRelayed | FlagRouteRepair
	header.TTL = 1
	header.NextHopNode = 4
	got, err := header.AssociatedData(80)
	if err != nil {
		t.Fatalf("AssociatedData() after relay update error = %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("associated data changed with mutable relay fields: got %x, want %x", got, want)
	}
}

func TestAssociatedDataIncludesImmutableEndpointFields(t *testing.T) {
	header := validPacket().Header
	want, err := header.AssociatedData(80)
	if err != nil {
		t.Fatalf("AssociatedData() error = %v", err)
	}

	header.SenderHash[0] ^= 0xff
	got, err := header.AssociatedData(80)
	if err != nil {
		t.Fatalf("AssociatedData() after endpoint update error = %v", err)
	}
	if bytes.Equal(got, want) {
		t.Fatal("associated data did not change with sender hash")
	}
}

func TestEncryptionContextBindsPurposeAndUsers(t *testing.T) {
	header := validPacket().Header
	want, err := header.EncryptionContext()
	if err != nil {
		t.Fatalf("EncryptionContext() error = %v", err)
	}
	if len(want) != 18 {
		t.Fatalf("encryption context length = %d, want 18", len(want))
	}

	header.Flags = FlagRelayed
	header.TTL = 1
	header.NextHopNode = 4
	got, err := header.EncryptionContext()
	if err != nil {
		t.Fatalf("EncryptionContext() after relay update error = %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("encryption context changed with mutable relay fields: got %x, want %x", got, want)
	}

	header.Type = PacketTypeDeliveryAck
	changed, err := header.EncryptionContext()
	if err != nil {
		t.Fatalf("EncryptionContext() after packet type update error = %v", err)
	}
	if bytes.Equal(changed, want) {
		t.Fatal("encryption context did not bind the packet type")
	}
}

func TestCustodyAcknowledgementPacketTypeIsValid(t *testing.T) {
	packet := validPacket()
	packet.Header.Type = PacketTypeCustodyAck
	if _, err := packet.MarshalBinary(); err != nil {
		t.Fatalf("MarshalBinary() rejected custody acknowledgement: %v", err)
	}
}

func TestMessageIDIsZero(t *testing.T) {
	if !(MessageID{}).IsZero() {
		t.Fatal("zero message ID was not reported empty")
	}
	if (MessageID{15: 1}).IsZero() {
		t.Fatal("non-zero message ID was reported empty")
	}
}

func TestPacketRejectsPayloadBeyondPracticalLimit(t *testing.T) {
	packet := validPacket()
	packet.Payload = make([]byte, MaxPayloadSize+1)

	_, err := packet.MarshalBinary()
	if !errors.Is(err, ErrPacketTooLarge) {
		t.Fatalf("MarshalBinary() error = %v, want ErrPacketTooLarge", err)
	}
}

func TestUnmarshalPacketRejectsMismatchedPayloadLength(t *testing.T) {
	packet := validPacket()
	encoded, err := packet.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary() error = %v", err)
	}

	encoded[HeaderSize-1]++
	_, err = UnmarshalPacket(encoded)
	if !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("UnmarshalPacket() error = %v, want ErrInvalidPacket", err)
	}
}

func TestPacketRejectsUnknownPacketType(t *testing.T) {
	packet := validPacket()
	packet.Header.Type = PacketType(0xff)

	_, err := packet.MarshalBinary()
	if !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("MarshalBinary() error = %v, want ErrInvalidPacket", err)
	}
}

func validPacket() Packet {
	return Packet{
		Header: Header{
			Version:         Version2,
			Type:            PacketTypeData,
			TTL:             1,
			SourceNode:      1,
			DestinationNode: 2,
			NextHopNode:     2,
			MessageID:       MessageID{1},
			SenderHash:      SenderHash{3},
			RecipientHash:   RecipientHash{2},
		},
		Payload: []byte("ciphertext"),
	}
}
