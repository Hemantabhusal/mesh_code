package main

import (
	"encoding/hex"
	"testing"
)

func TestOpenClientCreatesStableLocalProfile(t *testing.T) {
	directory := t.TempDir()
	first, err := openClient(directory)
	if err != nil {
		t.Fatalf("first openClient() error = %v", err)
	}
	firstHash := first.identity.UserHash()
	if err := first.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}

	second, err := openClient(directory)
	if err != nil {
		t.Fatalf("second openClient() error = %v", err)
	}
	defer second.Close()
	if second.identity.UserHash() != firstHash {
		t.Fatal("GUI startup replaced the existing local identity")
	}
}

func TestNodeConnectionConfiguration(t *testing.T) {
	t.Setenv(nodeURLEnvironment, "")
	if got := configuredNodeURL(); got != defaultNodeURL {
		t.Fatalf("configuredNodeURL() = %q, want %q", got, defaultNodeURL)
	}
	t.Setenv(nodeURLEnvironment, "http://192.168.5.1")
	if got := configuredNodeURL(); got != "http://192.168.5.1" {
		t.Fatalf("configuredNodeURL() = %q", got)
	}

	sessionID, err := newClientSessionID()
	if err != nil {
		t.Fatalf("newClientSessionID() error = %v", err)
	}
	decoded, err := hex.DecodeString(sessionID)
	if err != nil || len(decoded) != 16 {
		t.Fatalf("session ID = %q, want 16 random bytes as hex", sessionID)
	}
}
