package message

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
	"unicode/utf8"
)

const (
	InnerVersion    byte = 1
	ContentText     byte = 1
	InnerHeaderSize      = 12
	MaxTextBytes         = 100
)

var ErrInvalidEnvelope = errors.New("invalid message envelope")

// TextEnvelope is the plaintext structure protected inside one HPKE payload.
type TextEnvelope struct {
	SentAt time.Time
	Body   string
}

// EncodeText creates the compact, versioned plaintext passed to HPKE.
func EncodeText(sentAt time.Time, body string) ([]byte, error) {
	timestamp := sentAt.UnixMilli()
	if timestamp < 0 {
		return nil, fmt.Errorf("%w: timestamp precedes Unix epoch", ErrInvalidEnvelope)
	}
	if !utf8.ValidString(body) {
		return nil, fmt.Errorf("%w: body is not valid UTF-8", ErrInvalidEnvelope)
	}
	bodyBytes := []byte(body)
	if len(bodyBytes) == 0 || len(bodyBytes) > MaxTextBytes {
		return nil, fmt.Errorf(
			"%w: body must contain 1..%d bytes",
			ErrInvalidEnvelope,
			MaxTextBytes,
		)
	}

	encoded := make([]byte, InnerHeaderSize+len(bodyBytes))
	encoded[0] = InnerVersion
	encoded[1] = ContentText
	binary.BigEndian.PutUint64(encoded[2:10], uint64(timestamp))
	binary.BigEndian.PutUint16(encoded[10:12], uint16(len(bodyBytes)))
	copy(encoded[InnerHeaderSize:], bodyBytes)
	return encoded, nil
}

// DecodeText validates and decodes one authenticated HPKE plaintext.
func DecodeText(encoded []byte) (TextEnvelope, error) {
	if len(encoded) < InnerHeaderSize {
		return TextEnvelope{}, fmt.Errorf("%w: payload is shorter than header", ErrInvalidEnvelope)
	}
	if encoded[0] != InnerVersion {
		return TextEnvelope{}, fmt.Errorf("%w: unsupported version %d", ErrInvalidEnvelope, encoded[0])
	}
	if encoded[1] != ContentText {
		return TextEnvelope{}, fmt.Errorf("%w: unsupported content type %d", ErrInvalidEnvelope, encoded[1])
	}

	timestamp := binary.BigEndian.Uint64(encoded[2:10])
	if timestamp > math.MaxInt64 {
		return TextEnvelope{}, fmt.Errorf("%w: timestamp is out of range", ErrInvalidEnvelope)
	}
	bodyLength := int(binary.BigEndian.Uint16(encoded[10:12]))
	if bodyLength == 0 || bodyLength > MaxTextBytes || len(encoded) != InnerHeaderSize+bodyLength {
		return TextEnvelope{}, fmt.Errorf("%w: body length does not match payload", ErrInvalidEnvelope)
	}
	body := encoded[InnerHeaderSize:]
	if !utf8.Valid(body) {
		return TextEnvelope{}, fmt.Errorf("%w: body is not valid UTF-8", ErrInvalidEnvelope)
	}

	return TextEnvelope{
		SentAt: time.UnixMilli(int64(timestamp)).UTC(),
		Body:   string(body),
	}, nil
}
