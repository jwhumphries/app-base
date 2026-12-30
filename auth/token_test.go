package auth

import (
	"encoding/base64"
	"testing"
)

func TestNewTokenIsUniqueAndURLSafe(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		token := NewToken()
		if seen[token] {
			t.Fatalf("token %q repeated", token)
		}
		seen[token] = true
		b, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil {
			t.Fatalf("token is not url-safe base64: %v", err)
		}
		if len(b) != 32 {
			t.Fatalf("token has %d bytes, want 32", len(b))
		}
	}
}

func TestHashToken(t *testing.T) {
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashToken("abc"); got != want {
		t.Errorf("HashToken(abc) = %s, want %s", got, want)
	}
	if a, b := NewToken(), NewToken(); HashToken(a) == HashToken(b) {
		t.Error("two tokens have the same hash")
	}
}
