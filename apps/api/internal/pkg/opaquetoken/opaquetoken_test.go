package opaquetoken

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestGenerate_RoundTrip(t *testing.T) {
	tok, err := Generate(time.Hour)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if tok.ExpiresAt.IsZero() {
		t.Fatal("ExpiresAt not set")
	}

	// The lookup invariant: Hash(plain) must reproduce the stored hash.
	h, err := Hash(tok.Plain)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if h != tok.Hash {
		t.Fatalf("Hash(plain) = %q, want %q", h, tok.Hash)
	}
}

func TestGenerate_EntropyAndEncoding(t *testing.T) {
	tok, err := Generate(time.Hour)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	// 32 bytes -> 64 hex chars.
	if len(tok.Plain) != hex.EncodedLen(tokenBytes) {
		t.Fatalf("plain length = %d, want %d", len(tok.Plain), hex.EncodedLen(tokenBytes))
	}
	if _, err := hex.DecodeString(tok.Plain); err != nil {
		t.Fatalf("plain not valid hex: %v", err)
	}
	// Two generations must differ (randomness, not a constant).
	other, _ := Generate(time.Hour)
	if tok.Plain == other.Plain {
		t.Fatal("two generated tokens were identical")
	}
	// Hash must not equal plain.
	if tok.Hash == tok.Plain {
		t.Fatal("hash equals plain")
	}
}

func TestHash_Deterministic(t *testing.T) {
	tok, _ := Generate(time.Hour)
	h1, _ := Hash(tok.Plain)
	h2, _ := Hash(tok.Plain)
	if h1 != h2 {
		t.Fatalf("Hash not deterministic: %q vs %q", h1, h2)
	}
}

func TestHash_Malformed(t *testing.T) {
	if _, err := Hash("not-valid-hex-zzz"); err == nil {
		t.Fatal("expected error for non-hex token, got nil")
	}
	// Odd-length hex is also invalid.
	if _, err := Hash(strings.Repeat("a", 63)); err == nil {
		t.Fatal("expected error for odd-length hex, got nil")
	}
}
