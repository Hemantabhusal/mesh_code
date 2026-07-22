package main

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestConfiguredProfileDirectoryUsesExplicitPath(t *testing.T) {
	want := filepath.Join(t.TempDir(), "A profile")
	t.Setenv(profileDirectoryEnvironment, "  "+want+"  ")

	got, err := configuredProfileDirectory()
	if err != nil {
		t.Fatalf("configuredProfileDirectory() error = %v", err)
	}
	if got != want {
		t.Fatalf("configuredProfileDirectory() = %q, want %q", got, want)
	}
}

func TestConfiguredProfileDirectoryUsesOSDefault(t *testing.T) {
	t.Setenv(profileDirectoryEnvironment, "")
	configDirectory, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir() error = %v", err)
	}
	want := filepath.Join(configDirectory, "mesh-client")

	got, err := configuredProfileDirectory()
	if err != nil || got != want {
		t.Fatalf("configuredProfileDirectory() = %q, %v; want %q, nil", got, err, want)
	}
}

func TestConfiguredProfileDirectoryRejectsRelativePath(t *testing.T) {
	t.Setenv(profileDirectoryEnvironment, filepath.Join("relative", "profile"))
	if _, err := configuredProfileDirectory(); err == nil {
		t.Fatal("configuredProfileDirectory() accepted a relative path")
	}
}

func TestConfiguredPeerNodeID(t *testing.T) {
	t.Setenv(directPeerNodeEnvironment, "4")
	got, err := configuredPeerNodeID()
	if err != nil || got != 4 {
		t.Fatalf("configuredPeerNodeID() = %d, %v; want 4, nil", got, err)
	}

	t.Setenv(directPeerNodeEnvironment, "")
	got, err = configuredPeerNodeID()
	if err != nil || got != 0 {
		t.Fatalf("unset configuredPeerNodeID() = %d, %v; want 0, nil", got, err)
	}
}

func TestConfiguredPeerNodeIDRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"0", "65535", "not-a-number"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv(directPeerNodeEnvironment, value)
			if _, err := configuredPeerNodeID(); err == nil {
				t.Fatalf("configuredPeerNodeID() accepted %q", value)
			}
		})
	}
}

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

func TestOpenClientKeepsDistinctProfilesIsolated(t *testing.T) {
	first, err := openClient(filepath.Join(t.TempDir(), "client-a1"))
	if err != nil {
		t.Fatalf("openClient(first) error = %v", err)
	}
	defer first.Close()
	second, err := openClient(filepath.Join(t.TempDir(), "client-a2"))
	if err != nil {
		t.Fatalf("openClient(second) error = %v", err)
	}
	defer second.Close()

	if first.identity.UserHash() == second.identity.UserHash() {
		t.Fatal("distinct profile directories shared one identity")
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
