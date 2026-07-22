package message

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
)

func TestDeliveryAckEnvelopeRoundTrip(t *testing.T) {
	deliveredAt := time.UnixMilli(1_721_234_567_890).UTC()
	messageID := protocol.MessageID{
		0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07,
		0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f,
	}

	encoded, err := EncodeDeliveryAck(deliveredAt, messageID)
	if err != nil {
		t.Fatalf("EncodeDeliveryAck() error = %v", err)
	}
	if len(encoded) != DeliveryAckSize {
		t.Fatalf("encoded length = %d, want %d", len(encoded), DeliveryAckSize)
	}

	decoded, err := DecodeDeliveryAck(encoded)
	if err != nil {
		t.Fatalf("DecodeDeliveryAck() error = %v", err)
	}
	if decoded.MessageID != messageID || !decoded.DeliveredAt.Equal(deliveredAt) {
		t.Fatalf("DecodeDeliveryAck() = %#v", decoded)
	}
}

func TestDeliveryAckFitsPacketBudget(t *testing.T) {
	encoded, err := EncodeDeliveryAck(time.UnixMilli(1), protocol.MessageID{1})
	if err != nil {
		t.Fatalf("EncodeDeliveryAck() error = %v", err)
	}
	if len(encoded) != 26 {
		t.Fatalf("delivery ACK plaintext = %d bytes, want 26", len(encoded))
	}
}

func TestEncodeDeliveryAckRejectsInvalidInput(t *testing.T) {
	if _, err := EncodeDeliveryAck(time.UnixMilli(-1), protocol.MessageID{1}); err == nil {
		t.Fatal("EncodeDeliveryAck() accepted negative timestamp")
	}
	if _, err := EncodeDeliveryAck(time.UnixMilli(1), protocol.MessageID{}); err == nil {
		t.Fatal("EncodeDeliveryAck() accepted empty message ID")
	}
}

func TestDecodeDeliveryAckRejectsMalformedEnvelope(t *testing.T) {
	valid, err := EncodeDeliveryAck(time.UnixMilli(10), protocol.MessageID{1})
	if err != nil {
		t.Fatalf("EncodeDeliveryAck() error = %v", err)
	}

	tests := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{name: "wrong length", mutate: func(encoded []byte) []byte { return encoded[:len(encoded)-1] }},
		{name: "unknown version", mutate: func(encoded []byte) []byte { encoded[0]++; return encoded }},
		{name: "wrong content type", mutate: func(encoded []byte) []byte { encoded[1]--; return encoded }},
		{name: "timestamp overflow", mutate: func(encoded []byte) []byte {
			binary.BigEndian.PutUint64(encoded[2:10], ^uint64(0))
			return encoded
		}},
		{name: "empty message ID", mutate: func(encoded []byte) []byte {
			clear(encoded[10:])
			return encoded
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded := append([]byte(nil), valid...)
			if _, err := DecodeDeliveryAck(test.mutate(encoded)); err == nil {
				t.Fatal("DecodeDeliveryAck() accepted malformed envelope")
			}
		})
	}
}
