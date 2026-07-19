package main

import (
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
