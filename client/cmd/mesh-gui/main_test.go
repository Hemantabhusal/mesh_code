package main

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/Hemantabhusal/mesh_code/client/internal/gui"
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

func TestResolveNodeSettingsFallsBackToPreferences(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()

	prefs := application.Preferences()
	prefs.SetString(gui.NodeURLPreferenceKey, "http://192.168.4.9")
	prefs.SetInt(gui.PeerNodeIDPreferenceKey, 4)

	t.Setenv(nodeURLEnvironment, "")
	t.Setenv(directPeerNodeEnvironment, "")
	if got := resolveNodeURL(prefs); got != "http://192.168.4.9" {
		t.Fatalf("resolveNodeURL() = %q, want saved preference", got)
	}
	peerID, err := resolvePeerNodeID(prefs)
	if err != nil || peerID != 4 {
		t.Fatalf("resolvePeerNodeID() = %d, %v; want 4, nil", peerID, err)
	}

	// Environment variables keep precedence on desktop launches.
	t.Setenv(nodeURLEnvironment, "http://192.168.4.2")
	t.Setenv(directPeerNodeEnvironment, "2")
	if got := resolveNodeURL(prefs); got != "http://192.168.4.2" {
		t.Fatalf("resolveNodeURL() with env = %q, want env override", got)
	}
	peerID, err = resolvePeerNodeID(prefs)
	if err != nil || peerID != 2 {
		t.Fatalf("resolvePeerNodeID() with env = %d, %v; want 2, nil", peerID, err)
	}
}

func TestResolveProfileDirectoryUsesMobileStorageWhenUnset(t *testing.T) {
	t.Setenv(profileDirectoryEnvironment, "")
	sandboxRoot := filepath.Join(t.TempDir(), "sandbox")

	got, err := resolveProfileDirectoryForDevice(sandboxRoot, true)
	if err != nil {
		t.Fatalf("resolveProfileDirectoryForDevice(mobile) error = %v", err)
	}
	want := filepath.Join(sandboxRoot, "profile")
	if got != want {
		t.Fatalf("resolveProfileDirectoryForDevice(mobile) = %q, want %q", got, want)
	}

	desktopGot, err := resolveProfileDirectoryForDevice(sandboxRoot, false)
	if err != nil {
		t.Fatalf("resolveProfileDirectoryForDevice(desktop) error = %v", err)
	}
	desktopWant, err := configuredProfileDirectory()
	if err != nil {
		t.Fatalf("configuredProfileDirectory() error = %v", err)
	}
	if desktopGot != desktopWant {
		t.Fatalf("resolveProfileDirectoryForDevice(desktop) = %q, want %q", desktopGot, desktopWant)
	}
}
