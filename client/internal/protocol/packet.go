package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	Version1       uint8 = 1
	HeaderSize           = 36
	MaxPacketSize        = 200
	MaxPayloadSize       = MaxPacketSize - HeaderSize
)

var (
	ErrInvalidPacket  = errors.New("invalid packet")
	ErrPacketTooLarge = errors.New("packet exceeds practical size limit")
)

type PacketType uint8

const (
	PacketTypeData         PacketType = 0x01
	PacketTypeHello        PacketType = 0x02
	PacketTypeRouteRequest PacketType = 0x03
	PacketTypeRouteReply   PacketType = 0x04
	PacketTypeHopAck       PacketType = 0x05
	PacketTypeDeliveryAck  PacketType = 0x06
	PacketTypeNack         PacketType = 0x07
)

func (t PacketType) valid() bool {
	return t >= PacketTypeData && t <= PacketTypeNack
}

type Flags uint8

const (
	FlagAckRequested Flags = 1 << iota
	FlagRelayed
	FlagRouteRepair
)

type MessageID [16]byte
type RecipientHash [8]byte

type Header struct {
	Version         uint8
	Type            PacketType
	Flags           Flags
	TTL             uint8
	SourceNode      uint16
	DestinationNode uint16
	NextHopNode     uint16
	MessageID       MessageID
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

	encoded := make([]byte, HeaderSize)
	marshalHeader(encoded, h, uint16(payloadLength))
	return encoded, nil
}

func (h Header) validate() error {
	if h.Version != Version1 {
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
	copy(dst[26:34], h.RecipientHash[:])
	binary.BigEndian.PutUint16(dst[34:36], payloadLength)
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
	copy(h.RecipientHash[:], src[26:34])
	return h, binary.BigEndian.Uint16(src[34:36])
}
