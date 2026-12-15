package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	Version2              uint8 = 2
	HeaderSize                  = 44
	AssociatedDataSize          = 40
	EncryptionContextSize       = 18
	MaxPacketSize               = 220
	MaxPayloadSize              = MaxPacketSize - HeaderSize
)

var (
	ErrInvalidPacket  = errors.New("invalid packet")
	ErrPacketTooLarge = errors.New("packet exceeds practical size limit")
)

type PacketType uint8

const (
	PacketTypeData            PacketType = 0x01
	PacketTypeHello           PacketType = 0x02
	PacketTypeRouteRequest    PacketType = 0x03
	PacketTypeRouteReply      PacketType = 0x04
	PacketTypeHopAck          PacketType = 0x05
	PacketTypeDeliveryAck     PacketType = 0x06
	PacketTypeNack            PacketType = 0x07
	PacketTypeCustodyAck      PacketType = 0x08
	PacketTypeContactAnnounce PacketType = 0x09
	PacketTypeContactAccept   PacketType = 0x0a

	// BroadcastNodeID is used only by ephemeral contact-announce packets.
	BroadcastNodeID uint16 = 0xffff
)

func (t PacketType) valid() bool {
	return t >= PacketTypeData && t <= PacketTypeContactAccept
}

type Flags uint8

const (
	FlagAckRequested Flags = 1 << iota
	FlagRelayed
	FlagRouteRepair
)

type MessageID [16]byte
type UserHash [8]byte
type SenderHash = UserHash
type RecipientHash = UserHash

func (id MessageID) IsZero() bool {
	var combined byte
	for _, value := range id {
		combined |= value
	}
	return combined == 0
}

type Header struct {
	Version         uint8
	Type            PacketType
	Flags           Flags
	TTL             uint8
	SourceNode      uint16
	DestinationNode uint16
	NextHopNode     uint16
	MessageID       MessageID
	SenderHash      SenderHash
	RecipientHash   RecipientHash
}

type Packet struct {
	Header  Header
	Payload []byte
}

func (p Packet) MarshalBinary() ([]byte, error) {
	if err := p.Header.validate(); err != nil {
		return nil, err
	}
	if len(p.Payload) > MaxPayloadSize {
		return nil, fmt.Errorf("%w: got %d bytes, maximum is %d", ErrPacketTooLarge, HeaderSize+len(p.Payload), MaxPacketSize)
	}

	encoded := make([]byte, HeaderSize+len(p.Payload))
	marshalHeader(encoded[:HeaderSize], p.Header, uint16(len(p.Payload)))
	copy(encoded[HeaderSize:], p.Payload)
	return encoded, nil
}

func UnmarshalPacket(encoded []byte) (Packet, error) {
	if len(encoded) < HeaderSize || len(encoded) > MaxPacketSize {
		return Packet{}, fmt.Errorf("%w: encoded length %d", ErrInvalidPacket, len(encoded))
	}

	header, payloadLength := unmarshalHeader(encoded[:HeaderSize])
	if err := header.validate(); err != nil {
		return Packet{}, err
	}
	if int(payloadLength) != len(encoded)-HeaderSize {
		return Packet{}, fmt.Errorf("%w: header declares %d payload bytes, packet contains %d", ErrInvalidPacket, payloadLength, len(encoded)-HeaderSize)
	}

	payload := make([]byte, payloadLength)
	copy(payload, encoded[HeaderSize:])
	return Packet{Header: header, Payload: payload}, nil
}

func (h Header) AssociatedData(payloadLength int) ([]byte, error) {
	if err := h.validate(); err != nil {
		return nil, err
	}
	if payloadLength < 0 || payloadLength > MaxPayloadSize {
		return nil, fmt.Errorf("%w: payload length %d", ErrPacketTooLarge, payloadLength)
	}

	encoded := make([]byte, AssociatedDataSize)
	encoded[0] = h.Version
	encoded[1] = byte(h.Type)
	binary.BigEndian.PutUint16(encoded[2:4], h.SourceNode)
	binary.BigEndian.PutUint16(encoded[4:6], h.DestinationNode)
	copy(encoded[6:22], h.MessageID[:])
	copy(encoded[22:30], h.SenderHash[:])
	copy(encoded[30:38], h.RecipientHash[:])
	binary.BigEndian.PutUint16(encoded[38:40], uint16(payloadLength))
	return encoded, nil
}

// EncryptionContext binds the HPKE setup to the packet purpose and endpoint
// identities without including fields that a relay is allowed to update.
func (h Header) EncryptionContext() ([]byte, error) {
	if err := h.validate(); err != nil {
		return nil, err
	}

	encoded := make([]byte, EncryptionContextSize)
	encoded[0] = h.Version
	encoded[1] = byte(h.Type)
	copy(encoded[2:10], h.SenderHash[:])
	copy(encoded[10:18], h.RecipientHash[:])
	return encoded, nil
}

func (h Header) validate() error {
	if h.Version != Version2 {
		return fmt.Errorf("%w: unsupported version %d", ErrInvalidPacket, h.Version)
	}
	if !h.Type.valid() {
		return fmt.Errorf("%w: unknown packet type 0x%02x", ErrInvalidPacket, uint8(h.Type))
	}
	if h.TTL == 0 {
		return fmt.Errorf("%w: ttl must be greater than zero", ErrInvalidPacket)
	}
	return nil
}

func marshalHeader(dst []byte, h Header, payloadLength uint16) {
	dst[0] = h.Version
	dst[1] = byte(h.Type)
	dst[2] = byte(h.Flags)
	dst[3] = h.TTL
	binary.BigEndian.PutUint16(dst[4:6], h.SourceNode)
	binary.BigEndian.PutUint16(dst[6:8], h.DestinationNode)
	binary.BigEndian.PutUint16(dst[8:10], h.NextHopNode)
	copy(dst[10:26], h.MessageID[:])
	copy(dst[26:34], h.SenderHash[:])
	copy(dst[34:42], h.RecipientHash[:])
	binary.BigEndian.PutUint16(dst[42:44], payloadLength)
}

func unmarshalHeader(src []byte) (Header, uint16) {
	var h Header
	h.Version = src[0]
	h.Type = PacketType(src[1])
	h.Flags = Flags(src[2])
	h.TTL = src[3]
	h.SourceNode = binary.BigEndian.Uint16(src[4:6])
	h.DestinationNode = binary.BigEndian.Uint16(src[6:8])
	h.NextHopNode = binary.BigEndian.Uint16(src[8:10])
	copy(h.MessageID[:], src[10:26])
	copy(h.SenderHash[:], src[26:34])
	copy(h.RecipientHash[:], src[34:42])
	return h, binary.BigEndian.Uint16(src[42:44])
}
