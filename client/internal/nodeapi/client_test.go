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
		_, _ = writer.Write([]byte(`{"api_version":1,"firmware_version":"0.3.0-dev","node_id":2,"radio_ready":true,"registered_clients":1,"volatile_queue_depth":0,"volatile_inbox_depth":3}`))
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
	if status.APIVersion != 1 || status.NodeID != 2 || !status.RadioReady {
		t.Fatalf("Status() = %#v", status)
	}
	if status.VolatileInboxDepth != 3 {
		t.Fatalf("VolatileInboxDepth = %d, want 3", status.VolatileInboxDepth)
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
			_, _ = writer.Write([]byte(`{"status":"accepted_volatile"}`))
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
