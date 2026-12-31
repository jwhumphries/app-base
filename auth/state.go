package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// OAuthStateTTL is how long a sealed OAuthState is valid. Use it as the
// cookie's Max-Age.
const OAuthStateTTL = 10 * time.Minute

const (
	minStateKey   = 32
	stateMACLabel = "app-base/auth oauth state v1\n"
)

var (
	// ErrStateInvalid means the value was changed, was signed with another
	// key, or belongs to a different provider or sign-in attempt.
	ErrStateInvalid = errors.New("oauth state is invalid")
	// ErrStateExpired means the value is older than OAuthStateTTL.
	ErrStateExpired = errors.New("oauth state has expired")
)

// OAuthState is what an app must remember between redirecting to a provider
// and the callback.
type OAuthState struct {
	Provider string `json:"provider"`
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
}

// NewOAuthState returns fresh random values for one sign-in attempt.
func NewOAuthState(provider string) OAuthState {
	return OAuthState{Provider: provider, State: NewToken(), Nonce: NewToken(), Verifier: NewToken()}
}

// StateSealer signs OAuthState values for a cookie. The value is signed, not
// encrypted: the browser that holds it can read it.
type StateSealer struct {
	key []byte
}

type sealedState struct {
	OAuthState
	Expires int64 `json:"expires"`
}

// NewStateSealer returns a StateSealer that signs with key, at least 32
// random bytes.
func NewStateSealer(key []byte) (*StateSealer, error) {
	if len(key) < minStateKey {
		return nil, fmt.Errorf("oauth state key is %d bytes, need at least %d", len(key), minStateKey)
	}
	return &StateSealer{key: append([]byte(nil), key...)}, nil
}

// Seal returns the signed cookie value for s, valid for OAuthStateTTL.
func (s *StateSealer) Seal(state OAuthState) (string, error) {
	data, err := json.Marshal(sealedState{OAuthState: state, Expires: time.Now().Add(OAuthStateTTL).Unix()})
	if err != nil {
		return "", fmt.Errorf("encode oauth state: %w", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(data)
	return payload + "." + base64.RawURLEncoding.EncodeToString(s.mac(payload)), nil
}

// Open checks a cookie value from Seal against the callback it arrived with:
// provider is the one the callback route is for and state is its state query
// parameter. It returns ErrStateInvalid or ErrStateExpired when they do not
// hold up.
func (s *StateSealer) Open(value, provider, state string) (OAuthState, error) {
	payload, sig, _ := strings.Cut(value, ".")
	mac, err := base64.RawURLEncoding.Strict().DecodeString(sig)
	if err != nil || !hmac.Equal(mac, s.mac(payload)) {
		return OAuthState{}, ErrStateInvalid
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return OAuthState{}, ErrStateInvalid
	}
	var sealed sealedState
	if err := json.Unmarshal(data, &sealed); err != nil {
		return OAuthState{}, ErrStateInvalid
	}
	if time.Now().Unix() >= sealed.Expires {
		return OAuthState{}, ErrStateExpired
	}
	if sealed.State == "" || sealed.Provider != provider ||
		subtle.ConstantTimeCompare([]byte(sealed.State), []byte(state)) != 1 {
		return OAuthState{}, ErrStateInvalid
	}
	return sealed.OAuthState, nil
}

func (s *StateSealer) mac(payload string) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(stateMACLabel + payload))
	return h.Sum(nil)
}
