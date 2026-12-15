package contact

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Hemantabhusal/mesh_code/client/internal/security"
)

func TestQRImageRoundTrip(t *testing.T) {
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	original := NewCard(identity)
	path := filepath.Join(t.TempDir(), "contact.png")

	if err := WriteQRImage(path, original); err != nil {
		t.Fatalf("WriteQRImage() error = %v", err)
	}
	decoded, err := ReadQRImage(path)
	if err != nil {
		t.Fatalf("ReadQRImage() error = %v", err)
	}
	if decoded != original {
		t.Fatalf("decoded card = %#v, want %#v", decoded, original)
	}
}

func TestReadQRImageRejectsImageWithoutQRCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plain.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	plain := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			plain.Set(x, y, color.White)
		}
	}
	if err := png.Encode(file, plain); err != nil {
		t.Fatalf("png.Encode() error = %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if _, err := ReadQRImage(path); err == nil {
		t.Fatal("ReadQRImage() accepted an image without a QR code")
	}
}

func TestReadQRImageFromReaderRoundTrip(t *testing.T) {
	identity, err := security.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity() error = %v", err)
	}
	original := NewCard(identity)
	path := filepath.Join(t.TempDir(), "contact.png")
	if err := WriteQRImage(path, original); err != nil {
		t.Fatalf("WriteQRImage() error = %v", err)
	}
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}

	decoded, err := ReadQRImageFromReader(bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("ReadQRImageFromReader() error = %v", err)
	}
	if decoded != original {
		t.Fatalf("decoded card = %#v, want %#v", decoded, original)
	}
	if _, err := ReadQRImageFromReader(nil); err == nil {
		t.Fatal("ReadQRImageFromReader(nil) accepted a nil reader")
	}
}
