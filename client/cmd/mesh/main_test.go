package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/contact"
)

func TestRunGeneratesContactQRImage(t *testing.T) {
	profileDirectory := filepath.Join(t.TempDir(), "alice")
	outputPath := filepath.Join(t.TempDir(), "alice-contact.png")
	var output bytes.Buffer

	if err := run([]string{"qr", "generate", outputPath}, &output, profileDirectory, nil); err != nil {
		t.Fatalf("run(generate) error = %v", err)
	}
	if _, err := os.Stat(outputPath); err != nil {
		t.Fatalf("generated QR image Stat() error = %v", err)
	}
	if !strings.Contains(output.String(), outputPath) {
		t.Fatalf("command output %q does not contain image path", output.String())
	}
}

func TestRunImportsContactFromQRImage(t *testing.T) {
	aliceDirectory := filepath.Join(t.TempDir(), "alice")
	bobDirectory := filepath.Join(t.TempDir(), "bob")
	imagePath := filepath.Join(t.TempDir(), "alice-contact.png")
	if err := run([]string{"qr", "generate", imagePath}, &bytes.Buffer{}, aliceDirectory, nil); err != nil {
		t.Fatalf("run(generate) error = %v", err)
	}

	var output bytes.Buffer
	if err := run([]string{"qr", "import", imagePath}, &output, bobDirectory, nil); err != nil {
		t.Fatalf("run(import) error = %v", err)
	}
	contacts, err := contact.NewStore(bobDirectory).List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(contacts) != 1 {
		t.Fatalf("imported contact count = %d, want 1", len(contacts))
	}
	if !strings.Contains(output.String(), contacts[0].UserHash) {
		t.Fatalf("command output %q does not contain imported contact hash", output.String())
	}
}

func TestRunRejectsIncompleteQRCommand(t *testing.T) {
	err := run([]string{"qr", "import"}, &bytes.Buffer{}, t.TempDir(), nil)
	if err == nil {
		t.Fatal("run() accepted an import command without an image path")
	}
}
