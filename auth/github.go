package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"
)

const (
	githubAPI        = "https://api.github.com"
	githubAPIVersion = "2026-03-10"
	maxResponseBytes = 1 << 20
)

// GitHub signs users in with a GitHub OAuth app.
type GitHub struct {
	cfg   ProviderConfig
	oauth *oauth2.Config
}

// NewGitHub returns the GitHub provider. It makes no requests.
func NewGitHub(cfg ProviderConfig) (*GitHub, error) {
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("configure github: %w", err)
	}
	endpoint := endpoints.GitHub
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &GitHub{
		cfg: cfg,
		oauth: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     endpoint,
			Scopes:       []string{"read:user", "user:email"},
		},
	}, nil
}

// Name returns "github".
func (g *GitHub) Name() string { return "github" }

// AuthURL returns GitHub's consent page address. GitHub is not an OpenID
// provider, so nonce is unused.
func (g *GitHub) AuthURL(state, _, verifier string) string {
	return g.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// Exchange trades code for an access token and reads the user with it. Email
// is the primary address when it is verified and empty otherwise. Nonce is
// unused.
func (g *GitHub) Exchange(ctx context.Context, code, _, verifier string) (Identity, error) {
	token, err := g.cfg.exchange(ctx, g.oauth, code, verifier)
	if err != nil {
		return Identity{}, fmt.Errorf("github: %w", err)
	}
	var user struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
		Name  string `json:"name"`
	}
	if err := g.get(ctx, token, "/user", &user); err != nil {
		return Identity{}, err
	}
	if user.ID == 0 {
		return Identity{}, errors.New("github: user has no id")
	}
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := g.get(ctx, token, "/user/emails?per_page=100", &emails); err != nil {
		return Identity{}, err
	}
	identity := Identity{Provider: g.Name(), Subject: strconv.FormatInt(user.ID, 10), Name: user.Name}
	if identity.Name == "" {
		identity.Name = user.Login
	}
	for _, e := range emails {
		if e.Primary && e.Verified && e.Email != "" {
			identity.Email, identity.EmailVerified = e.Email, true
		}
	}
	return identity, nil
}

func (g *GitHub) get(ctx context.Context, token *oauth2.Token, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, githubAPI+path, nil)
	if err != nil {
		return fmt.Errorf("github: build request: %w", err)
	}
	token.SetAuthHeader(req)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	resp, err := g.cfg.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("github: get %s: %s", path, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(into); err != nil {
		return fmt.Errorf("github: decode %s: %w", path, err)
	}
	return nil
}
