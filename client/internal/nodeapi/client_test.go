package nodeapi

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/protocol"
)

func TestClientStatusDecodesNodeState(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/v1/status" {
			t.Fatalf("request = %s %s, want GET /v1/status", request.Method, request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"api_version":2,"firmware_version":"0.5.0-dev","node_id":2,"radio_ready":true,"registered_clients":1,"persistent_queue_depth":2,"persistent_inbox_depth":3}`))
	}))
	defer server.Close()

	client, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	status, err := client.Status(context.Background())
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if status.APIVersion != 2 || status.NodeID != 2 || !status.RadioReady {
		t.Fatalf("Status() = %#v", status)
	}
	if status.PersistentQueueDepth != 2 || status.PersistentInboxDepth != 3 {
		t.Fatalf("persistent depths = %d/%d, want 2/3", status.PersistentQueueDepth, status.PersistentInboxDepth)
	}
}

func TestClientPullDecodesPacketBatch(t *testing.T) {
	const token = "000102030405060708090a0b0c0d0e0f"
	first := make([]byte, protocol.HeaderSize)
	second := make([]byte, protocol.HeaderSize+3)
	first[0] = 0x02
	second[0] = 0x02
	second[protocol.HeaderSize] = 0x7f

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/register":
			writer.WriteHeader(http.StatusCreated)
			_, _ = writer.Write([]byte(`{"session_token":"` + token + `"}`))
		case "/v1/pull":
			if request.Header.Get("Authorization") != "Bearer "+token {
				t.Fatalf("Authorization = %q", request.Header.Get("Authorization"))
			}
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"packets":["` +
				hex.EncodeToString(first) + `","` + hex.EncodeToString(second) + `"]}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := client.Register(context.Background(), [8]byte{1}, "pull-test"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	packets, err := client.Pull(context.Background())
	if err != nil {
		t.Fatalf("Pull() error = %v", err)
	}
	if len(packets) != 2 || !bytes.Equal(packets[0], first) || !bytes.Equal(packets[1], second) {
		t.Fatalf("Pull() packets differ: %#v", packets)
	}
}

func TestClientRegistersAndAuthenticatesPacketOperations(t *testing.T) {
	const token = "000102030405060708090a0b0c0d0e0f"
	userHash := [8]byte{0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17}
	packet := make([]byte, protocol.HeaderSize)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/register":
			if err := request.ParseForm(); err != nil {
				t.Fatalf("ParseForm() error = %v", err)
			}
			if request.Form.Get("user_hash") != hex.EncodeToString(userHash[:]) {
				t.Fatalf("user_hash = %q", request.Form.Get("user_hash"))
			}
			if request.Form.Get("client_session_id") != "desktop-test" {
				t.Fatalf("client_session_id = %q", request.Form.Get("client_session_id"))
			}
			writer.WriteHeader(http.StatusCreated)
			_, _ = writer.Write([]byte(`{"status":"registered","session_token":"` + token + `"}`))
		case "/v1/send":
			if request.Header.Get("Authorization") != "Bearer "+token {
				t.Fatalf("Authorization = %q", request.Header.Get("Authorization"))
			}
			if err := request.ParseForm(); err != nil {
				t.Fatalf("ParseForm() error = %v", err)
			}
			if request.Form.Get("packet") != hex.EncodeToString(packet) {
				t.Fatal("send packet form value differs")
			}
			writer.WriteHeader(http.StatusAccepted)
			_, _ = writer.Write([]byte(`{"status":"accepted_durable"}`))
		case "/v1/pull":
			if request.Header.Get("Authorization") != "Bearer "+token {
				t.Fatalf("Authorization = %q", request.Header.Get("Authorization"))
			}
			writer.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := client.Register(context.Background(), userHash, "desktop-test"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := client.Send(context.Background(), packet); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	packets, err := client.Pull(context.Background())
	if err != nil {
		t.Fatalf("Pull() error = %v", err)
	}
	if len(packets) != 0 {
		t.Fatalf("Pull() returned %d packets, want empty", len(packets))
	}
}

func TestClientRequiresDurableSendAcceptance(t *testing.T) {
	const token = "000102030405060708090a0b0c0d0e0f"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/register":
			writer.WriteHeader(http.StatusCreated)
			_, _ = writer.Write([]byte(`{"session_token":"` + token + `"}`))
		case "/v1/send":
			writer.WriteHeader(http.StatusAccepted)
			_, _ = writer.Write([]byte(`{"status":"accepted_volatile"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := client.Register(context.Background(), [8]byte{1}, "durable-test"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	packet := make([]byte, protocol.HeaderSize)
	if err := client.Send(context.Background(), packet); err == nil {
		t.Fatal("Send() accepted a volatile response")
	}
}

func TestClientReadsAuthenticatedOutboxStatuses(t *testing.T) {
	const token = "000102030405060708090a0b0c0d0e0f"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/register":
			writer.WriteHeader(http.StatusCreated)
			_, _ = writer.Write([]byte(`{"session_token":"` + token + `"}`))
		case "/v1/outbox":
			if request.Method != http.MethodGet || request.Header.Get("Authorization") != "Bearer "+token {
				t.Fatalf("outbox request = %s auth=%q", request.Method, request.Header.Get("Authorization"))
			}
			_, _ = writer.Write([]byte(`{"messages":[{"message_id":"000102030405060708090a0b0c0d0e0f","state":"waiting_ack"}]}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := client.Register(context.Background(), [8]byte{1}, "outbox-test"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	statuses, err := client.Outbox(context.Background())
	if err != nil {
		t.Fatalf("Outbox() error = %v", err)
	}
	if len(statuses) != 1 || statuses[0].MessageID != "000102030405060708090a0b0c0d0e0f" || statuses[0].State != TransportWaitingAck {
		t.Fatalf("Outbox() = %#v", statuses)
	}
}

func TestClientAcknowledgesPulledPacketAndTerminalOutboxStates(t *testing.T) {
	const token = "000102030405060708090a0b0c0d0e0f"
	header := protocol.Header{
		Version:    protocol.Version2,
		Type:       protocol.PacketTypeData,
		TTL:        1,
		SourceNode: 1,
		MessageID:  protocol.MessageID{0x42},
	}
	requests := make(chan string, 3)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/register":
			writer.WriteHeader(http.StatusCreated)
			_, _ = writer.Write([]byte(`{"session_token":"` + token + `"}`))
		case "/v1/pull/ack":
			if err := request.ParseForm(); err != nil {
				t.Fatalf("ParseForm() error = %v", err)
			}
			if request.Header.Get("Authorization") != "Bearer "+token ||
				request.Form.Get("packet_type") != "1" ||
				request.Form.Get("source_node") != "1" ||
				request.Form.Get("message_id") != "42000000000000000000000000000000" {
				t.Fatalf("pull ACK form = %#v", request.Form)
			}
			requests <- request.URL.Path
			writer.WriteHeader(http.StatusNoContent)
		case "/v1/delivery/confirm":
			if err := request.ParseForm(); err != nil {
				t.Fatalf("ParseForm() error = %v", err)
			}
			if request.Form.Get("message_id") != "42000000000000000000000000000000" {
				t.Fatalf("confirm form = %#v", request.Form)
			}
			requests <- request.URL.Path
			writer.WriteHeader(http.StatusNoContent)
		case "/v1/outbox/ack":
			if err := request.ParseForm(); err != nil {
				t.Fatalf("ParseForm() error = %v", err)
			}
			if request.Header.Get("Authorization") != "Bearer "+token ||
				request.Form.Get("message_id") != "42000000000000000000000000000000" {
				t.Fatalf("outbox ACK form = %#v", request.Form)
			}
			requests <- request.URL.Path
			writer.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := client.Register(context.Background(), [8]byte{1}, "ack-test"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := client.AcknowledgePulled(context.Background(), header); err != nil {
		t.Fatalf("AcknowledgePulled() error = %v", err)
	}
	if err := client.ConfirmDelivery(context.Background(), header.MessageID); err != nil {
		t.Fatalf("ConfirmDelivery() error = %v", err)
	}
	if err := client.AcknowledgeOutbox(context.Background(), header.MessageID); err != nil {
		t.Fatalf("AcknowledgeOutbox() error = %v", err)
	}
	close(requests)
	if len(requests) != 3 {
		t.Fatalf("request count = %d, want 3", len(requests))
	}
}

func TestClientReturnsStructuredNodeError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = writer.Write([]byte(`{"status":"queue_full"}`))
	}))
	defer server.Close()

	client, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	_, err = client.Status(context.Background())
	var nodeError *Error
	if !errors.As(err, &nodeError) {
		t.Fatalf("Status() error = %v, want *Error", err)
	}
	if nodeError.StatusCode != http.StatusServiceUnavailable || nodeError.Status != "queue_full" {
		t.Fatalf("node error = %#v", nodeError)
	}
}

func TestClientRejectsInvalidLocalInput(t *testing.T) {
	if _, err := New("not-a-url", nil); err == nil {
		t.Fatal("New() accepted invalid URL")
	}
	client, err := New("http://192.168.4.1", nil)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := client.Register(context.Background(), [8]byte{}, ""); err == nil {
		t.Fatal("Register() accepted empty session ID")
	}
	if err := client.Send(context.Background(), make([]byte, protocol.MaxPacketSize+1)); err == nil {
		t.Fatal("Send() accepted oversized packet")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.Status(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Status() error = %v, want context.Canceled", err)
	}
}

func TestClientDiscoveryEndpoints(t *testing.T) {
	const token = "000102030405060708090a0b0c0d0e0f"
	packet := make([]byte, protocol.HeaderSize)
	packet[0] = 0x02
	packet[1] = 0x09
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seen = append(seen, request.Method+" "+request.URL.Path)
		if request.URL.Path != "/v1/register" &&
			request.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("%s Authorization = %q", request.URL.Path, request.Header.Get("Authorization"))
		}
		switch request.URL.Path {
		case "/v1/register":
			writer.WriteHeader(http.StatusCreated)
			_, _ = writer.Write([]byte(`{"session_token":"` + token + `"}`))
		case "/v1/discovery/enable", "/v1/discovery/disable":
			writer.WriteHeader(http.StatusNoContent)
		case "/v1/discovery/announce", "/v1/discovery/respond":
			if err := request.ParseForm(); err != nil {
				t.Fatalf("ParseForm() error = %v", err)
			}
			if request.Form.Get("packet") != hex.EncodeToString(packet) {
				t.Fatalf("%s packet form differs", request.URL.Path)
			}
			writer.WriteHeader(http.StatusAccepted)
			_, _ = writer.Write([]byte(`{"status":"discovery_queued"}`))
		case "/v1/discovery":
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"pairing_active":true,"peers":[{"kind":"announce","source_node":1,"user_hash":"` +
				hex.EncodeToString(make([]byte, 8)) + `","public_key":"` +
				hex.EncodeToString(make([]byte, 32)) + `","nonce":"` +
				hex.EncodeToString(make([]byte, 16)) + `","label":"peer-a","rssi_dbm_x10":-150}]}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := New(server.URL, server.Client())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx := context.Background()
	if err := client.Register(ctx, [8]byte{1}, "discovery-test"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := client.EnableDiscovery(ctx); err != nil {
		t.Fatalf("EnableDiscovery() error = %v", err)
	}
	if err := client.SubmitDiscoveryAnnounce(ctx, packet); err != nil {
		t.Fatalf("SubmitDiscoveryAnnounce() error = %v", err)
	}
	if err := client.SubmitDiscoveryAccept(ctx, packet); err != nil {
		t.Fatalf("SubmitDiscoveryAccept() error = %v", err)
	}
	snapshot, err := client.DiscoveryPeers(ctx)
	if err != nil {
		t.Fatalf("DiscoveryPeers() error = %v", err)
	}
	if !snapshot.PairingActive || len(snapshot.Peers) != 1 ||
		snapshot.Peers[0].Kind != "announce" || snapshot.Peers[0].SourceNode != 1 ||
		snapshot.Peers[0].Label != "peer-a" || snapshot.Peers[0].RSSIDbmX10 != -150 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	if err := client.DisableDiscovery(ctx); err != nil {
		t.Fatalf("DisableDiscovery() error = %v", err)
	}
	wantSeen := []string{
		"POST /v1/register",
		"POST /v1/discovery/enable",
		"POST /v1/discovery/announce",
		"POST /v1/discovery/respond",
		"GET /v1/discovery",
		"POST /v1/discovery/disable",
	}
	if len(seen) != len(wantSeen) {
		t.Fatalf("requests = %v, want %v", seen, wantSeen)
	}
	for index := range wantSeen {
		if seen[index] != wantSeen[index] {
			t.Fatalf("requests = %v, want %v", seen, wantSeen)
		}
	}
}
