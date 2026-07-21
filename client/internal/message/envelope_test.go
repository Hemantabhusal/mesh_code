package message

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func TestTextEnvelopeRoundTrip(t *testing.T) {
	sentAt := time.UnixMilli(1_721_234_567_890).UTC()
	encoded, err := EncodeText(sentAt, "Meet at the gate")
	if err != nil {
		t.Fatalf("EncodeText() error = %v", err)
	}

	decoded, err := DecodeText(encoded)
	if err != nil {
		t.Fatalf("DecodeText() error = %v", err)
	}
	if decoded.Body != "Meet at the gate" || !decoded.SentAt.Equal(sentAt) {
		t.Fatalf("DecodeText() = %#v", decoded)
	}
}

func TestMaximumTextFitsPacketBudget(t *testing.T) {
	encoded, err := EncodeText(time.UnixMilli(1), strings.Repeat("x", MaxTextBytes))
	if err != nil {
		t.Fatalf("EncodeText() error = %v", err)
	}
	packetSize := protocol.HeaderSize + security.SealedOverhead + len(encoded)
	if packetSize != 204 {
		t.Fatalf("maximum packet size = %d, want 204", packetSize)
	}
	if packetSize > protocol.MaxPacketSize {
		t.Fatalf("maximum text packet exceeds %d bytes", protocol.MaxPacketSize)
	}
}

func TestEncodeTextRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		sentAt time.Time
		body   string
	}{
		{name: "negative timestamp", sentAt: time.UnixMilli(-1), body: "hello"},
		{name: "empty body", sentAt: time.UnixMilli(1), body: ""},
		{name: "oversized body", sentAt: time.UnixMilli(1), body: strings.Repeat("x", MaxTextBytes+1)},
		{name: "invalid UTF-8", sentAt: time.UnixMilli(1), body: string([]byte{0xff})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := EncodeText(test.sentAt, test.body); err == nil {
				t.Fatal("EncodeText() accepted invalid input")
			}
		})
	}
}

func TestDecodeTextRejectsMalformedEnvelope(t *testing.T) {
	valid, err := EncodeText(time.UnixMilli(10), "hello")
	if err != nil {
		t.Fatalf("EncodeText() error = %v", err)
	}

	tests := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{name: "truncated header", mutate: func(encoded []byte) []byte {
			return encoded[:InnerHeaderSize-1]
		}},
		{name: "unknown version", mutate: func(encoded []byte) []byte {
			encoded[0]++
			return encoded
		}},
		{name: "unknown content type", mutate: func(encoded []byte) []byte {
			encoded[1]++
			return encoded
		}},
		{name: "declared length mismatch", mutate: func(encoded []byte) []byte {
			binary.BigEndian.PutUint16(encoded[10:12], uint16(len(encoded)))
			return encoded
		}},
		{name: "empty body", mutate: func(encoded []byte) []byte {
			binary.BigEndian.PutUint16(encoded[10:12], 0)
			return encoded[:InnerHeaderSize]
		}},
		{name: "invalid UTF-8 body", mutate: func(encoded []byte) []byte {
			encoded[InnerHeaderSize] = 0xff
			return encoded
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded := append([]byte(nil), valid...)
			if _, err := DecodeText(test.mutate(encoded)); err == nil {
				t.Fatal("DecodeText() accepted malformed envelope")
			}
		})
	}
}
