package message

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
)

const (
	ContentDeliveryAck byte = 2
	DeliveryAckSize         = 26
)

// DeliveryAckEnvelope is authenticated inside a DELIVERY_ACK HPKE payload.
type DeliveryAckEnvelope struct {
	DeliveredAt time.Time
	MessageID   protocol.MessageID
}

func EncodeDeliveryAck(deliveredAt time.Time, messageID protocol.MessageID) ([]byte, error) {
	timestamp := deliveredAt.UnixMilli()
	if timestamp < 0 {
		return nil, fmt.Errorf("%w: timestamp precedes Unix epoch", ErrInvalidEnvelope)
	}
	if emptyMessageID(messageID) {
		return nil, fmt.Errorf("%w: message ID is empty", ErrInvalidEnvelope)
	}

	encoded := make([]byte, DeliveryAckSize)
	encoded[0] = InnerVersion
	encoded[1] = ContentDeliveryAck
	binary.BigEndian.PutUint64(encoded[2:10], uint64(timestamp))
	copy(encoded[10:], messageID[:])
	return encoded, nil
}

func DecodeDeliveryAck(encoded []byte) (DeliveryAckEnvelope, error) {
	if len(encoded) != DeliveryAckSize {
		return DeliveryAckEnvelope{}, fmt.Errorf("%w: delivery ACK length is %d", ErrInvalidEnvelope, len(encoded))
	}
	if encoded[0] != InnerVersion {
		return DeliveryAckEnvelope{}, fmt.Errorf("%w: unsupported version %d", ErrInvalidEnvelope, encoded[0])
	}
	if encoded[1] != ContentDeliveryAck {
		return DeliveryAckEnvelope{}, fmt.Errorf("%w: unsupported content type %d", ErrInvalidEnvelope, encoded[1])
	}
	timestamp := binary.BigEndian.Uint64(encoded[2:10])
	if timestamp > math.MaxInt64 {
		return DeliveryAckEnvelope{}, fmt.Errorf("%w: timestamp is out of range", ErrInvalidEnvelope)
	}

	var messageID protocol.MessageID
	copy(messageID[:], encoded[10:])
	if emptyMessageID(messageID) {
		return DeliveryAckEnvelope{}, fmt.Errorf("%w: message ID is empty", ErrInvalidEnvelope)
	}
	return DeliveryAckEnvelope{
		DeliveredAt: time.UnixMilli(int64(timestamp)).UTC(),
		MessageID:   messageID,
	}, nil
}

func emptyMessageID(messageID protocol.MessageID) bool {
	var combined byte
	for _, value := range messageID {
		combined |= value
	}
	return combined == 0
}
