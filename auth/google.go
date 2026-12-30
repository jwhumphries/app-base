package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// ErrNonceMismatch means the ID token was issued for another sign-in attempt.
var ErrNonceMismatch = errors.New("id token nonce does not match")

// Google signs users in with OpenID Connect.
type Google struct {
	cfg      ProviderConfig
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// NewGoogle returns the Google provider. It makes no requests: the endpoints
// are fixed here instead of read from Google's discovery document, so an app
// starts when Google is unreachable. Signing keys are fetched on first use.
func NewGoogle(cfg ProviderConfig) (*Google, error) {
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("configure google: %w", err)
	}
	discovery := oidc.ProviderConfig{ //nolint:gosec // public endpoint addresses, not credentials
		IssuerURL:  "https://accounts.google.com",
		AuthURL:    "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL:   "https://oauth2.googleapis.com/token",
		JWKSURL:    "https://www.googleapis.com/oauth2/v3/certs",
		Algorithms: []string{oidc.RS256},
	}
	provider := discovery.NewProvider(oidc.ClientContext(context.Background(), cfg.HTTPClient))
	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &Google{
		cfg: cfg,
		oauth: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     endpoint,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verifier: provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
	}, nil
}

// Name returns "google".
func (g *Google) Name() string { return "google" }

// AuthURL returns Google's consent page address.
func (g *Google) AuthURL(state, nonce, verifier string) string {
	return g.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
}

// Exchange trades code for an ID token and checks its signature, issuer,
// audience, expiry and nonce.
func (g *Google) Exchange(ctx context.Context, code, nonce, verifier string) (Identity, error) {
	token, err := g.cfg.exchange(ctx, g.oauth, code, verifier)
	if err != nil {
		return Identity{}, fmt.Errorf("google: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return Identity{}, errors.New("google: token response has no id token")
	}
	idToken, err := g.verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("google: verify id token: %w", err)
	}
	if nonce == "" || subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
		return Identity{}, fmt.Errorf("google: %w", ErrNonceMismatch)
	}
	if idToken.Subject == "" {
		return Identity{}, errors.New("google: id token has no subject")
	}
	var claims struct {
		Email string `json:"email"`
		// Google's docs show the string "true"; its tokens carry a boolean.
		EmailVerified any    `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("google: read id token claims: %w", err)
	}
	verified := claims.EmailVerified == true || claims.EmailVerified == "true"
	return Identity{
		Provider:      g.Name(),
		Subject:       idToken.Subject,
		Email:         claims.Email,
		Name:          claims.Name,
		EmailVerified: verified && claims.Email != "",
	}, nil
}
