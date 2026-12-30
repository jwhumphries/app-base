package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"
	"golang.org/x/oauth2"
)

const (
	testClientID     = "client-id"
	testClientSecret = "client-secret"
	testRedirectURL  = "https://app.example.com/callback"
	testCode         = "the-code"
)

// fakeInternet sends every request to one test server and keeps the Host, so
// mux patterns name the real addresses a provider calls.
type fakeInternet struct{ server *url.URL }

func (f fakeInternet) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" {
		return nil, errors.New("request without https: " + req.URL.String())
	}
	out := req.Clone(req.Context())
	out.Host = req.URL.Host
	out.URL.Scheme, out.URL.Host = f.server.Scheme, f.server.Host
	return http.DefaultTransport.RoundTrip(out)
}

func testConfig(t *testing.T, mux *http.ServeMux) ProviderConfig {
	t.Helper()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return ProviderConfig{
		ClientID: testClientID, ClientSecret: testClientSecret, RedirectURL: testRedirectURL,
		HTTPClient: &http.Client{Transport: fakeInternet{u}, Timeout: 5 * time.Second},
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// tokenHandler answers a code exchange after checking what the provider sent.
func tokenHandler(t *testing.T, state OAuthState, answer map[string]any) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		for key, want := range map[string]string{
			"grant_type": "authorization_code", "code": testCode, "redirect_uri": testRedirectURL,
			"client_id": testClientID, "client_secret": testClientSecret, "code_verifier": state.Verifier,
		} {
			if got := r.PostFormValue(key); got != want {
				t.Errorf("token request %s = %q, want %q", key, got, want)
			}
		}
		writeJSON(w, http.StatusOK, answer)
	}
}

func checkAuthURL(t *testing.T, p Provider, address, scope, nonce string, state OAuthState) {
	t.Helper()
	got, err := url.Parse(p.AuthURL(state.State, state.Nonce, state.Verifier))
	if err != nil {
		t.Fatalf("AuthURL: %v", err)
	}
	query := got.Query()
	got.RawQuery = ""
	if got.String() != address {
		t.Errorf("AuthURL goes to %s, want %s", got, address)
	}
	for key, want := range map[string]string{
		"response_type": "code", "client_id": testClientID, "redirect_uri": testRedirectURL,
		"scope": scope, "state": state.State, "nonce": nonce,
		"code_challenge_method": "S256", "code_challenge": oauth2.S256ChallengeFromVerifier(state.Verifier),
	} {
		if query.Get(key) != want {
			t.Errorf("AuthURL %s = %q, want %q", key, query.Get(key), want)
		}
	}
}

func TestProvidersRejectIncompleteConfig(t *testing.T) {
	client := &http.Client{Timeout: time.Second}
	for name, cfg := range map[string]ProviderConfig{
		"no client id":     {ClientSecret: "s", RedirectURL: "u", HTTPClient: client},
		"no client secret": {ClientID: "i", RedirectURL: "u", HTTPClient: client},
		"no redirect url":  {ClientID: "i", ClientSecret: "s", HTTPClient: client},
		"no http client":   {ClientID: "i", ClientSecret: "s", RedirectURL: "u"},
		"no timeout":       {ClientID: "i", ClientSecret: "s", RedirectURL: "u", HTTPClient: &http.Client{}},
	} {
		if _, err := NewGoogle(cfg); err == nil {
			t.Errorf("NewGoogle accepted %s", name)
		}
		if _, err := NewGitHub(cfg); err == nil {
			t.Errorf("NewGitHub accepted %s", name)
		}
	}
}

func TestProvidersReportFailedExchange(t *testing.T) {
	// GitHub answers a bad code with 200 and an error body, Google with 400.
	for _, tt := range []struct {
		pattern, code string
		status        int
		provider      func(ProviderConfig) (Provider, error)
	}{
		{"POST oauth2.googleapis.com/token", "invalid_grant", http.StatusBadRequest,
			func(c ProviderConfig) (Provider, error) { return NewGoogle(c) }},
		{"POST github.com/login/oauth/access_token", "bad_verification_code", http.StatusOK,
			func(c ProviderConfig) (Provider, error) { return NewGitHub(c) }},
	} {
		mux := http.NewServeMux()
		mux.HandleFunc(tt.pattern, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, tt.status, map[string]any{"error": tt.code, "error_description": "the code is bad"})
		})
		p, err := tt.provider(testConfig(t, mux))
		if err != nil {
			t.Fatal(err)
		}
		identity, err := p.Exchange(t.Context(), testCode, "nonce", "verifier")
		var failure *oauth2.RetrieveError
		if !errors.As(err, &failure) || failure.ErrorCode != tt.code {
			t.Errorf("%s: error = %v, want code %s", p.Name(), err, tt.code)
		}
		if identity != (Identity{}) {
			t.Errorf("%s: identity %+v with an error", p.Name(), identity)
		}
	}
}

type googleFake struct {
	key     *rsa.PrivateKey // the published key
	signKey *rsa.PrivateKey // signs the ID token; key when nil
	state   OAuthState
	change  func(claims map[string]any)
	noToken bool
}

func (f googleFake) start(t *testing.T) *Google {
	t.Helper()
	claims := map[string]any{
		"iss": "https://accounts.google.com", "aud": testClientID, "sub": "1234567890",
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "nonce": f.state.Nonce,
		"email": "Ada@example.com", "email_verified": true, "name": "Ada",
	}
	if f.change != nil {
		f.change(claims)
	}
	raw, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signKey := f.key
	if f.signKey != nil {
		signKey = f.signKey
	}
	answer := map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600}
	if !f.noToken {
		answer["id_token"] = oidctest.SignIDToken(signKey, "key-1", oidc.RS256, string(raw))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST oauth2.googleapis.com/token", tokenHandler(t, f.state, answer))
	mux.HandleFunc("GET www.googleapis.com/oauth2/v3/certs", func(w http.ResponseWriter, _ *http.Request) {
		enc := base64.RawURLEncoding
		writeJSON(w, http.StatusOK, map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "key-1",
			"n": enc.EncodeToString(f.key.N.Bytes()), "e": enc.EncodeToString(big.NewInt(int64(f.key.E)).Bytes()),
		}}})
	})
	g, err := NewGoogle(testConfig(t, mux))
	if err != nil {
		t.Fatalf("NewGoogle: %v", err)
	}
	return g
}

func newRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestGoogle(t *testing.T) {
	key, state := newRSAKey(t), NewOAuthState("google")
	full := Identity{Provider: "google", Subject: "1234567890", Email: "Ada@example.com", Name: "Ada", EmailVerified: true}
	unverified := full
	unverified.EmailVerified = false

	for _, tt := range []struct {
		name   string
		change func(map[string]any)
		want   Identity
	}{
		{"verified email", nil, full},
		{"email_verified as a string", func(c map[string]any) { c["email_verified"] = "true" }, full},
		{"issuer without scheme", func(c map[string]any) { c["iss"] = "accounts.google.com" }, full},
		{"unverified email", func(c map[string]any) { c["email_verified"] = false }, unverified},
		{"unverified as a string", func(c map[string]any) { c["email_verified"] = "false" }, unverified},
		{"no email_verified claim", func(c map[string]any) { delete(c, "email_verified") }, unverified},
		{"no email", func(c map[string]any) { delete(c, "email") }, Identity{Provider: "google", Subject: "1234567890", Name: "Ada"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := googleFake{key: key, state: state, change: tt.change}.start(t)
			checkAuthURL(t, g, "https://accounts.google.com/o/oauth2/v2/auth", "openid email profile", state.Nonce, state)
			got, err := g.Exchange(t.Context(), testCode, state.Nonce, state.Verifier)
			if err != nil {
				t.Fatalf("Exchange: %v", err)
			}
			if got != tt.want {
				t.Errorf("identity = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestGoogleRejectsBadIDToken(t *testing.T) {
	key, state := newRSAKey(t), NewOAuthState("google")
	for _, tt := range []struct {
		name string
		fake googleFake
		want string
	}{
		{"wrong audience", googleFake{change: func(c map[string]any) { c["aud"] = "another-app" }}, "audience"},
		{"wrong issuer", googleFake{change: func(c map[string]any) { c["iss"] = "https://evil.example.com" }}, "different provider"},
		{"expired", googleFake{change: func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() }}, "expired"},
		{"signed by another key", googleFake{signKey: newRSAKey(t)}, "signature"},
		{"no subject", googleFake{change: func(c map[string]any) { delete(c, "sub") }}, "subject"},
		{"no id token", googleFake{noToken: true}, "no id token"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.fake.key, tt.fake.state = key, state
			got, err := tt.fake.start(t).Exchange(t.Context(), testCode, state.Nonce, state.Verifier)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one about %q", err, tt.want)
			}
			if got != (Identity{}) {
				t.Errorf("identity %+v with an error", got)
			}
		})
	}
}

func TestGoogleRejectsWrongNonce(t *testing.T) {
	key, state := newRSAKey(t), NewOAuthState("google")
	for _, tt := range []struct {
		name, asked string
		change      func(map[string]any)
	}{
		{"another nonce", NewToken(), nil},
		{"no nonce in the token", state.Nonce, func(c map[string]any) { delete(c, "nonce") }},
		{"no nonce on either side", "", func(c map[string]any) { delete(c, "nonce") }},
	} {
		g := googleFake{key: key, state: state, change: tt.change}.start(t)
		if _, err := g.Exchange(t.Context(), testCode, tt.asked, state.Verifier); !errors.Is(err, ErrNonceMismatch) {
			t.Errorf("%s: error = %v, want ErrNonceMismatch", tt.name, err)
		}
	}
}

type githubFake struct {
	user, emails             any
	userStatus, emailsStatus int
}

func (f githubFake) start(t *testing.T, state OAuthState) *GitHub {
	t.Helper()
	api := func(status int, body any) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("Authorization"); got != "Bearer gh-token" {
				t.Errorf("%s: Authorization = %q", r.URL.Path, got)
			}
			if got := r.Header.Get("X-GitHub-Api-Version"); got != githubAPIVersion {
				t.Errorf("%s: X-GitHub-Api-Version = %q", r.URL.Path, got)
			}
			writeJSON(w, max(status, http.StatusOK), body)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST github.com/login/oauth/access_token", tokenHandler(t, state,
		map[string]any{"access_token": "gh-token", "token_type": "bearer", "scope": "read:user,user:email"}))
	mux.HandleFunc("GET api.github.com/user", api(f.userStatus, f.user))
	mux.HandleFunc("GET api.github.com/user/emails", api(f.emailsStatus, f.emails))
	g, err := NewGitHub(testConfig(t, mux))
	if err != nil {
		t.Fatalf("NewGitHub: %v", err)
	}
	return g
}

type githubEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

func TestGitHub(t *testing.T) {
	state := NewOAuthState("github")
	// The profile's public email must never be used: nobody verified it.
	user := map[string]any{"id": 9007199254740993, "login": "ada", "name": "Ada", "email": "public@example.com"}
	base := Identity{Provider: "github", Subject: "9007199254740993", Name: "Ada"}
	withEmail := base
	withEmail.Email, withEmail.EmailVerified = "ada@example.com", true
	withLogin := withEmail
	withLogin.Name = "ada"
	primary := []githubEmail{{"other@example.com", false, true}, {"ada@example.com", true, true}}

	for _, tt := range []struct {
		name string
		fake githubFake
		want Identity
	}{
		{"primary verified email", githubFake{user: user, emails: primary}, withEmail},
		{"no name", githubFake{user: map[string]any{"id": 9007199254740993, "login": "ada", "name": nil}, emails: primary}, withLogin},
		{"unverified primary", githubFake{user: user, emails: []githubEmail{{"ada@example.com", true, false}, {"other@example.com", false, true}}}, base},
		{"no emails", githubFake{user: user, emails: []githubEmail{}}, base},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := tt.fake.start(t, state)
			checkAuthURL(t, g, "https://github.com/login/oauth/authorize", "read:user user:email", "", state)
			got, err := g.Exchange(t.Context(), testCode, state.Nonce, state.Verifier)
			if err != nil {
				t.Fatalf("Exchange: %v", err)
			}
			if got != tt.want {
				t.Errorf("identity = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestGitHubReportsAPIErrors(t *testing.T) {
	state := NewOAuthState("github")
	user := map[string]any{"id": 1, "login": "ada"}
	for _, tt := range []struct {
		name string
		fake githubFake
		want string
	}{
		{"user refused", githubFake{userStatus: http.StatusUnauthorized}, "401"},
		{"emails refused", githubFake{user: user, emailsStatus: http.StatusNotFound}, "404"},
		{"no id", githubFake{user: map[string]any{"login": "ada"}, emails: []githubEmail{}}, "no id"},
		{"not json for emails", githubFake{user: user, emails: "surprise"}, "decode"},
	} {
		got, err := tt.fake.start(t, state).Exchange(t.Context(), testCode, state.Nonce, state.Verifier)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error = %v, want one about %q", tt.name, err, tt.want)
		}
		if got != (Identity{}) {
			t.Errorf("%s: identity %+v with an error", tt.name, got)
		}
	}
}
