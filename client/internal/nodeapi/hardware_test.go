package nodeapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func TestHardwareLocalAPI(t *testing.T) {
	baseURL := os.Getenv("MESH_NODE_INTEGRATION_URL")
	if baseURL == "" {
		t.Skip("set MESH_NODE_INTEGRATION_URL to run against a physical node")
	}

	client, err := New(baseURL, nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	status, err := client.Status(ctx)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if !status.RadioReady {
		t.Fatalf("node %d reported radio_ready=false", status.NodeID)
	}

	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	userHash := [8]byte(identity.UserHash())
	sessionBytes := make([]byte, 16)
	if _, err := rand.Read(sessionBytes); err != nil {
		t.Fatalf("generate session ID: %v", err)
	}
	if err := client.Register(ctx, userHash, hex.EncodeToString(sessionBytes)); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	destination := status.NodeID + 1
	if destination == 0 {
		destination = 1
	}
	packet := protocol.Packet{
		Header: protocol.Header{
			Version:         protocol.Version2,
			Type:            protocol.PacketTypeData,
			TTL:             1,
			SourceNode:      status.NodeID,
			DestinationNode: destination,
			NextHopNode:     destination,
			SenderHash:      protocol.SenderHash(userHash),
			RecipientHash:   protocol.RecipientHash{0x50, 0x48, 0x41, 0x53, 0x45, 0x30, 0x31, 0x00},
		},
		Payload: []byte{0xde, 0xad, 0xbe, 0xef},
	}
	if _, err := rand.Read(packet.Header.MessageID[:]); err != nil {
		t.Fatalf("generate message ID: %v", err)
	}
	encoded, err := packet.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary() error = %v", err)
	}
	if err := client.Send(ctx, encoded); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	packets, err := client.Pull(ctx)
	if err != nil {
		t.Fatalf("Pull() error = %v", err)
	}
	if len(packets) != 0 {
		t.Fatalf("Pull() returned %d packets, want empty Phase 1 mailbox", len(packets))
	}
}
