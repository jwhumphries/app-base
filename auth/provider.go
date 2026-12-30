package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"
)

// Identity is who a provider says the user is.
type Identity struct {
	// Provider and Subject together identify the account for good. Emails and
	// names change.
	Provider, Subject string
	// Email is as the provider spells it, and empty when it gave none.
	Email, Name   string
	EmailVerified bool
}

// Provider is an OAuth sign-in provider. Google and GitHub implement it.
type Provider interface {
	// Name is the provider's name in Identity.Provider: "google" or "github".
	Name() string
	// AuthURL returns the address to redirect the browser to.
	AuthURL(state, nonce, verifier string) string
	// Exchange trades the callback's code for the user's identity.
	Exchange(ctx context.Context, code, nonce, verifier string) (Identity, error)
}

// ProviderConfig is one OAuth app registered with a provider.
type ProviderConfig struct {
	ClientID     string
	ClientSecret string
	// RedirectURL is the callback address registered with the provider.
	RedirectURL string
	// HTTPClient makes every request to the provider. It must have a Timeout.
	HTTPClient *http.Client
}

func (c ProviderConfig) validate() error {
	switch {
	case c.ClientID == "":
		return errors.New("client id is empty")
	case c.ClientSecret == "":
		return errors.New("client secret is empty")
	case c.RedirectURL == "":
		return errors.New("redirect url is empty")
	case c.HTTPClient == nil || c.HTTPClient.Timeout <= 0:
		return errors.New("http client needs a timeout")
	}
	return nil
}

func (c ProviderConfig) exchange(ctx context.Context, oauth *oauth2.Config, code, verifier string) (*oauth2.Token, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c.HTTPClient)
	token, err := oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("exchange code: %w", err)
	}
	return token, nil
}
