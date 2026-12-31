package auth

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func testSealer(t *testing.T, fill byte) *StateSealer {
	t.Helper()
	s, err := NewStateSealer(bytes.Repeat([]byte{fill}, 32))
	if err != nil {
		t.Fatalf("NewStateSealer: %v", err)
	}
	return s
}

func mustSeal(t *testing.T, s *StateSealer, state OAuthState) string {
	t.Helper()
	value, err := s.Seal(state)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	return value
}

func TestStateRoundTrip(t *testing.T) {
	s, want := testSealer(t, 1), NewOAuthState("google")
	if want.State == want.Nonce || want.Nonce == want.Verifier || want.State == NewOAuthState("google").State {
		t.Error("state values repeat")
	}
	got, err := s.Open(mustSeal(t, s, want), "google", want.State)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got != want {
		t.Errorf("Open = %+v, want %+v", got, want)
	}
}

func TestStateSealerNeedsALongKey(t *testing.T) {
	if _, err := NewStateSealer(make([]byte, 31)); err == nil {
		t.Error("31-byte key accepted")
	}
}

func TestStateRejectsMismatch(t *testing.T) {
	s, state := testSealer(t, 1), NewOAuthState("google")
	value := mustSeal(t, s, state)
	payload, sig, _ := strings.Cut(value, ".")
	other, otherSig, _ := strings.Cut(mustSeal(t, s, NewOAuthState("google")), ".")
	noState := mustSeal(t, s, OAuthState{Provider: "google"})

	for _, tt := range []struct{ name, value, provider, state string }{
		{"other state", value, "google", NewToken()},
		{"no state", value, "google", ""},
		{"no state on either side", noState, "google", ""},
		{"other provider", value, "github", state.State},
		{"empty value", "", "google", state.State},
		{"no signature", payload, "google", state.State},
		{"empty signature", payload + ".", "google", state.State},
		{"signature of another value", payload + "." + otherSig, "google", state.State},
		{"payload of another value", other + "." + sig, "google", state.State},
		{"other key", mustSeal(t, testSealer(t, 2), state), "google", state.State},
	} {
		if got, err := s.Open(tt.value, tt.provider, tt.state); !errors.Is(err, ErrStateInvalid) || got != (OAuthState{}) {
			t.Errorf("%s: Open = %+v, %v; want ErrStateInvalid", tt.name, got, err)
		}
	}
}

func TestStateRejectsEveryChangedCharacter(t *testing.T) {
	s, state := testSealer(t, 1), NewOAuthState("google")
	value := mustSeal(t, s, state)
	for i := range value {
		for _, c := range []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.") {
			if value[i] == c {
				continue
			}
			changed := value[:i] + string(c) + value[i+1:]
			if _, err := s.Open(changed, "google", state.State); !errors.Is(err, ErrStateInvalid) {
				t.Fatalf("character %d changed to %q: error = %v, want ErrStateInvalid", i, c, err)
			}
		}
	}
}

func TestStateExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, state := testSealer(t, 1), NewOAuthState("github")
		value := mustSeal(t, s, state)
		time.Sleep(OAuthStateTTL - time.Second)
		if _, err := s.Open(value, "github", state.State); err != nil {
			t.Errorf("a second before expiry: %v", err)
		}
		time.Sleep(time.Second)
		if _, err := s.Open(value, "github", state.State); !errors.Is(err, ErrStateExpired) {
			t.Errorf("at expiry: error = %v, want ErrStateExpired", err)
		}
	})
}
