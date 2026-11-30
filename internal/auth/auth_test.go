package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for password shorter than 8 characters")
	}

	hash, err := HashPassword("strong-household-password")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("expected argon2id prefix, got %q", hash)
	}
	if !VerifyPassword("strong-household-password", hash) {
		t.Fatal("expected valid password to verify")
	}
	if VerifyPassword("wrong-password", hash) {
		t.Fatal("expected wrong password to fail verification")
	}
	if VerifyPassword("strong-household-password", "malformed-hash") {
		t.Fatal("expected malformed hash to fail verification")
	}
}

func TestGenerateOpaqueToken(t *testing.T) {
	raw, prefix, hash, err := GenerateOpaqueToken("hct")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(raw, "hct_") {
		t.Fatalf("expected hct_ prefix, got %q", raw)
	}
	if prefix != raw[:12] {
		t.Fatalf("unexpected prefix %q", prefix)
	}
	if hash != HashToken(raw) || len(hash) != 64 {
		t.Fatalf("expected 64-char sha256 hex hash, got %q", hash)
	}
}
