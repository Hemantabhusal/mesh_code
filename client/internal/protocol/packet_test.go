package protocol

import (
	"bytes"
	"errors"
	"testing"
)

func TestPacketBinaryRoundTrip(t *testing.T) {
	want := Packet{
		Header: Header{
			Version:         Version1,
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
			Version:         Version1,
			Type:            PacketTypeData,
			TTL:             1,
			SourceNode:      1,
			DestinationNode: 2,
			NextHopNode:     2,
			MessageID:       MessageID{1},
			RecipientHash:   RecipientHash{2},
		},
		Payload: []byte("ciphertext"),
	}
}
