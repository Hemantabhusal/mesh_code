// Package discovery implements the ephemeral LoRa nearby-pairing packets used
// to exchange X25519 contact cards between users attached to different nodes.
//
// Pairing is opt-in and time-bounded: a CONTACT_ANNOUNCE is broadcast once
// (the node repeats it a small, bounded number of times), and a
// CONTACT_ACCEPT is sent only after the receiving user explicitly accepts.
// Neither packet carries HPKE payload; the card is public by design and the
// users verify a short code derived from both public keys and nonces.
package discovery

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

const (
	PayloadVersion    = 1
	MaxLabelBytes     = 16
	publicKeySize     = 32
	nonceSize         = 16
	payloadFixedBytes = 2 + publicKeySize + security.UserHashSize + nonceSize
)

// Announcement is one decoded pairing packet: either an announce broadcast by
// a user looking for peers, or an accept sent back by a user who accepted one.
type Announcement struct {
	Kind            protocol.PacketType
	SourceNode      uint16
	DestinationNode uint16
	SenderHash      protocol.UserHash
	RecipientHash   protocol.UserHash
	MessageID       protocol.MessageID
	PublicKey       [publicKeySize]byte
	UserHash        protocol.UserHash
	Nonce           [nonceSize]byte
	Label           string
}

// SanitizeLabel reduces an arbitrary display hint to the firmware-safe ASCII
// subset (printable, no JSON-significant characters) within the byte budget.
func SanitizeLabel(label string) string {
	var builder strings.Builder
	for _, r := range strings.TrimSpace(label) {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			continue
		}
		if builder.Len() >= MaxLabelBytes {
			break
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func protocolHash(identity *security.Identity) protocol.UserHash {
	userHash := identity.UserHash()
	var converted protocol.UserHash
	copy(converted[:], userHash[:])
	return converted
}

func randomNonce() ([nonceSize]byte, error) {
	var nonce [nonceSize]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nonce, fmt.Errorf("generate pairing nonce: %w", err)
	}
	return nonce, nil
}

func randomMessageID() (protocol.MessageID, error) {
	var id protocol.MessageID
	for {
		if _, err := rand.Read(id[:]); err != nil {
			return id, fmt.Errorf("generate pairing message ID: %w", err)
		}
		var combined byte
		for _, b := range id {
			combined |= b
		}
		if combined != 0 {
			return id, nil
		}
	}
}

func buildPacket(header protocol.Header, identity *security.Identity, label string, nonce [nonceSize]byte) ([]byte, error) {
	if identity == nil {
		return nil, fmt.Errorf("pairing identity is required")
	}
	label = SanitizeLabel(label)
	publicKey := identity.PublicKeyBytes()
	if len(publicKey) != publicKeySize {
		return nil, fmt.Errorf("invalid identity public key length %d", len(publicKey))
	}
	payload := make([]byte, payloadFixedBytes+len(label))
	payload[0] = PayloadVersion
	payload[1] = byte(len(label))
	copy(payload[2:], label)
	offset := 2 + len(label)
	copy(payload[offset:], publicKey)
	userHash := identity.UserHash()
	copy(payload[offset+publicKeySize:], userHash[:])
	copy(payload[offset+publicKeySize+security.UserHashSize:], nonce[:])
	packet := protocol.Packet{Header: header, Payload: payload}
	return packet.MarshalBinary()
}

// BuildAnnounce creates a broadcast CONTACT_ANNOUNCE packet for sourceNode.
// The caller supplies the session nonce so both sides can derive the same
// verification code after the accept packet returns the peer nonce.
func BuildAnnounce(sourceNode uint16, identity *security.Identity, label string, nonce [nonceSize]byte) ([]byte, error) {
	if identity == nil {
		return nil, fmt.Errorf("pairing identity is required")
	}
	if sourceNode == 0 || sourceNode == protocol.BroadcastNodeID {
		return nil, fmt.Errorf("invalid pairing source node %d", sourceNode)
	}
	messageID, err := randomMessageID()
	if err != nil {
		return nil, err
	}
	header := protocol.Header{
		Version:         protocol.Version2,
		Type:            protocol.PacketTypeContactAnnounce,
		TTL:             1,
		SourceNode:      sourceNode,
		DestinationNode: protocol.BroadcastNodeID,
		NextHopNode:     protocol.BroadcastNodeID,
		MessageID:       messageID,
		SenderHash:      protocolHash(identity),
	}
	return buildPacket(header, identity, label, nonce)
}

// BuildAccept creates a unicast CONTACT_ACCEPT packet from the accepting
// user's node to the announcer's node.
func BuildAccept(
	localNode uint16,
	destinationNode uint16,
	identity *security.Identity,
	recipientHash protocol.UserHash,
	label string,
	nonce [nonceSize]byte,
) ([]byte, error) {
	if identity == nil {
		return nil, fmt.Errorf("pairing identity is required")
	}
	if localNode == 0 || localNode == protocol.BroadcastNodeID ||
		destinationNode == 0 || destinationNode == protocol.BroadcastNodeID ||
		destinationNode == localNode {
		return nil, fmt.Errorf("invalid pairing accept nodes %d -> %d", localNode, destinationNode)
	}
	messageID, err := randomMessageID()
	if err != nil {
		return nil, err
	}
	header := protocol.Header{
		Version:         protocol.Version2,
		Type:            protocol.PacketTypeContactAccept,
		TTL:             1,
		SourceNode:      localNode,
		DestinationNode: destinationNode,
		NextHopNode:     destinationNode,
		MessageID:       messageID,
		SenderHash:      protocolHash(identity),
		RecipientHash:   recipientHash,
	}
	return buildPacket(header, identity, label, nonce)
}

// NewNonce generates a fresh pairing-session nonce for a local user.
func NewNonce() ([nonceSize]byte, error) {
	return randomNonce()
}

// DecodeAnnouncement validates and decodes one pairing packet. The public key
// embedded in the payload must hash to both the payload user hash and the
// header sender hash, exactly as firmware validation requires.
func DecodeAnnouncement(encoded []byte) (Announcement, error) {
	packet, err := protocol.UnmarshalPacket(encoded)
	if err != nil {
		return Announcement{}, err
	}
	header := packet.Header
	if header.Type != protocol.PacketTypeContactAnnounce &&
		header.Type != protocol.PacketTypeContactAccept {
		return Announcement{}, fmt.Errorf("unsupported pairing packet type %d", header.Type)
	}
	if header.Flags != 0 || header.TTL != 1 || header.SourceNode == 0 ||
		header.SourceNode == protocol.BroadcastNodeID {
		return Announcement{}, fmt.Errorf("invalid pairing packet header")
	}
	if header.MessageID.IsZero() {
		return Announcement{}, fmt.Errorf("pairing message ID is zero")
	}
	payload := packet.Payload
	if len(payload) < payloadFixedBytes {
		return Announcement{}, fmt.Errorf("pairing payload too short: %d bytes", len(payload))
	}
	if payload[0] != PayloadVersion {
		return Announcement{}, fmt.Errorf("unsupported pairing payload version %d", payload[0])
	}
	labelLength := int(payload[1])
	if labelLength > MaxLabelBytes || len(payload) != payloadFixedBytes+labelLength {
		return Announcement{}, fmt.Errorf("invalid pairing label length %d", labelLength)
	}
	label := string(payload[2 : 2+labelLength])
	if SanitizeLabel(label) != label {
		return Announcement{}, fmt.Errorf("pairing label contains unsupported characters")
	}
	offset := 2 + labelLength
	var publicKey [publicKeySize]byte
	copy(publicKey[:], payload[offset:offset+publicKeySize])
	var userHash protocol.UserHash
	copy(userHash[:], payload[offset+publicKeySize:offset+publicKeySize+security.UserHashSize])
	var nonce [nonceSize]byte
	copy(nonce[:], payload[offset+publicKeySize+security.UserHashSize:])
	if nonceIsZero(nonce) {
		return Announcement{}, fmt.Errorf("pairing nonce is zero")
	}
	digest := sha256.Sum256(publicKey[:])
	var derived protocol.UserHash
	copy(derived[:], digest[:security.UserHashSize])
	if derived != userHash || derived != header.SenderHash {
		return Announcement{}, fmt.Errorf("pairing public key does not match user hash")
	}
	if header.Type == protocol.PacketTypeContactAnnounce {
		if header.DestinationNode != protocol.BroadcastNodeID ||
			header.NextHopNode != protocol.BroadcastNodeID ||
			!hashIsZero(header.RecipientHash) {
			return Announcement{}, fmt.Errorf("invalid pairing announce destination")
		}
	} else if header.DestinationNode == 0 ||
		header.DestinationNode == protocol.BroadcastNodeID ||
		header.NextHopNode != header.DestinationNode ||
		hashIsZero(header.RecipientHash) {
		return Announcement{}, fmt.Errorf("invalid pairing accept destination")
	}
	return Announcement{
		Kind:            header.Type,
		SourceNode:      header.SourceNode,
		DestinationNode: header.DestinationNode,
		SenderHash:      header.SenderHash,
		RecipientHash:   header.RecipientHash,
		MessageID:       header.MessageID,
		PublicKey:       publicKey,
		UserHash:        userHash,
		Nonce:           nonce,
		Label:           label,
	}, nil
}

func hashIsZero(hash protocol.UserHash) bool {
	var combined byte
	for _, b := range hash {
		combined |= b
	}
	return combined == 0
}

func nonceIsZero(nonce [nonceSize]byte) bool {
	var combined byte
	for _, b := range nonce {
		combined |= b
	}
	return combined == 0
}

// Card converts the announcement into a validated contact card.
func (a Announcement) Card() (contact.Card, error) {
	card := contact.CardFromPublicKey(a.PublicKey[:])
	if card.UserHash != hex.EncodeToString(a.UserHash[:]) {
		return contact.Card{}, fmt.Errorf("pairing user hash does not match public key")
	}
	// Re-parse through the canonical validation path so a malformed card can
	// never reach the contact store.
	encoded, err := card.Marshal()
	if err != nil {
		return contact.Card{}, err
	}
	return contact.Parse(encoded)
}

// VerificationCode derives the 6-digit comparison code both users must see.
// Pairs are ordered by public key, so the announcer and the acceptor compute
// the identical code regardless of who initiated the exchange. Substituting a
// public key in transit changes the code on both sides.
func VerificationCode(
	ownPublicKey, peerPublicKey [publicKeySize]byte,
	ownNonce, peerNonce [nonceSize]byte,
) string {
	type pair struct {
		publicKey [publicKeySize]byte
		nonce     [nonceSize]byte
	}
	pairs := [2]pair{{ownPublicKey, ownNonce}, {peerPublicKey, peerNonce}}
	if bytes.Compare(pairs[1].publicKey[:], pairs[0].publicKey[:]) < 0 {
		pairs[0], pairs[1] = pairs[1], pairs[0]
	}
	hash := sha256.New()
	hash.Write([]byte("mesh-discovery-sas-v1"))
	for _, p := range pairs {
		hash.Write(p.publicKey[:])
		hash.Write(p.nonce[:])
	}
	digest := hash.Sum(nil)
	value := binary.BigEndian.Uint32(digest[:4]) % 1000000
	return fmt.Sprintf("%06d", value)
}
