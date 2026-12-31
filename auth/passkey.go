package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// PasskeyTTL is how long a ceremony may take. Finishing later fails.
const PasskeyTTL = 5 * time.Minute

var (
	// ErrPasskeyRejected means the browser's response did not pass a check.
	ErrPasskeyRejected = errors.New("passkey rejected")
	// ErrPasskeyCloned means the passkey's sign count did not go up, so a copy
	// of its private key may be in use.
	ErrPasskeyCloned = errors.New("passkey may be cloned")
)

// PasskeyConfig describes the site that passkeys belong to.
type PasskeyConfig struct {
	// ID is the relying party id: the site's host, without scheme or port.
	// Passkeys stop working when it changes.
	ID string
	// Name is the app's name in the browser's prompt.
	Name string
	// Origins are the addresses the site is served from, such as
	// "https://example.com".
	Origins []string
}

// PasskeyUser is the owner of passkeys.
type PasskeyUser struct {
	// Handle identifies the user to authenticators: 64 random bytes, never
	// the user's id or email.
	Handle      []byte
	Name        string
	DisplayName string
	// Credentials holds the Data of each of the user's credentials.
	Credentials [][]byte
}

// PasskeyCredential is one passkey as the app stores it.
type PasskeyCredential struct {
	// ID is unique across all users.
	ID []byte
	// Data is the whole credential as JSON, public key and sign count included.
	Data []byte
}

// PasskeyCeremony is one started registration or sign-in.
type PasskeyCeremony struct {
	// PublicKey is the options object for the browser.
	PublicKey json.RawMessage
	// Session goes back to the matching Finish call. Keep it on the server
	// and use it once.
	Session []byte
}

// Passkeys registers passkeys and signs users in with them.
type Passkeys struct {
	web *webauthn.WebAuthn
}

// NewPasskeys returns Passkeys for one site.
func NewPasskeys(cfg PasskeyConfig) (*Passkeys, error) {
	if cfg.ID == "" || cfg.Name == "" {
		return nil, errors.New("configure passkeys: id and name are required")
	}
	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: PasskeyTTL, TimeoutUVD: PasskeyTTL}
	web, err := webauthn.New(&webauthn.Config{
		RPID:                  cfg.ID,
		RPDisplayName:         cfg.Name,
		RPOrigins:             cfg.Origins,
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
	if err != nil {
		return nil, fmt.Errorf("configure passkeys: %w", err)
	}
	return &Passkeys{web: web}, nil
}

// BeginRegistration starts adding a passkey to user. Authenticators that
// already hold one of the user's passkeys are excluded.
func (p *Passkeys) BeginRegistration(user PasskeyUser) (PasskeyCeremony, error) {
	owner, err := newPasskeyOwner(user)
	if err != nil {
		return PasskeyCeremony{}, err
	}
	exclude := webauthn.Credentials(owner.credentials).CredentialDescriptors()
	options, session, err := p.web.BeginRegistration(owner, webauthn.WithExclusions(exclude))
	if err != nil {
		return PasskeyCeremony{}, fmt.Errorf("begin passkey registration: %w", err)
	}
	return newCeremony(options.Response, session)
}

// FinishRegistration checks the browser's JSON response and returns the new
// credential to store.
func (p *Passkeys) FinishRegistration(user PasskeyUser, session, response []byte) (PasskeyCredential, error) {
	owner, err := newPasskeyOwner(user)
	if err != nil {
		return PasskeyCredential{}, err
	}
	data, err := decodeSession(session)
	if err != nil {
		return PasskeyCredential{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return PasskeyCredential{}, fmt.Errorf("%w: %w", ErrPasskeyRejected, err)
	}
	credential, err := p.web.CreateCredential(owner, data, parsed)
	if err != nil {
		return PasskeyCredential{}, fmt.Errorf("%w: %w", ErrPasskeyRejected, err)
	}
	return newPasskeyCredential(credential)
}

// BeginLogin starts a sign-in where the browser offers the user's passkeys
// for this site, so no username is needed.
func (p *Passkeys) BeginLogin() (PasskeyCeremony, error) {
	options, session, err := p.web.BeginDiscoverableLogin()
	if err != nil {
		return PasskeyCeremony{}, fmt.Errorf("begin passkey sign-in: %w", err)
	}
	return newCeremony(options.Response, session)
}

// FinishLogin checks the browser's JSON response. It calls find with the user
// handle from the response to load the user; an error from find is wrapped,
// so errors.Is still matches it. Until FinishLogin returns without an error,
// nobody has proved to be that user. Store the returned credential over the
// old one: its sign count and flags have changed.
func (p *Passkeys) FinishLogin(session, response []byte, find func(handle []byte) (PasskeyUser, error)) (PasskeyCredential, error) {
	data, err := decodeSession(session)
	if err != nil {
		return PasskeyCredential{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return PasskeyCredential{}, fmt.Errorf("%w: %w", ErrPasskeyRejected, err)
	}
	var findErr error
	load := func(_, handle []byte) (webauthn.User, error) {
		user, err := find(handle)
		if err != nil {
			findErr = fmt.Errorf("find passkey user: %w", err)
			return nil, findErr
		}
		owner, err := newPasskeyOwner(user)
		if err != nil {
			findErr = err
			return nil, findErr
		}
		return owner, nil
	}
	_, credential, err := p.web.ValidatePasskeyLogin(load, data, parsed)
	if findErr != nil {
		return PasskeyCredential{}, findErr
	}
	if err != nil {
		return PasskeyCredential{}, fmt.Errorf("%w: %w", ErrPasskeyRejected, err)
	}
	if credential.Authenticator.CloneWarning {
		return PasskeyCredential{}, ErrPasskeyCloned
	}
	return newPasskeyCredential(credential)
}

func newCeremony(options any, session *webauthn.SessionData) (PasskeyCeremony, error) {
	publicKey, err := json.Marshal(options)
	if err != nil {
		return PasskeyCeremony{}, fmt.Errorf("encode passkey options: %w", err)
	}
	data, err := json.Marshal(session)
	if err != nil {
		return PasskeyCeremony{}, fmt.Errorf("encode passkey session: %w", err)
	}
	return PasskeyCeremony{PublicKey: publicKey, Session: data}, nil
}

func decodeSession(session []byte) (webauthn.SessionData, error) {
	var data webauthn.SessionData
	if err := json.Unmarshal(session, &data); err != nil {
		return data, fmt.Errorf("decode passkey session: %w", err)
	}
	return data, nil
}

func newPasskeyCredential(c *webauthn.Credential) (PasskeyCredential, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return PasskeyCredential{}, fmt.Errorf("encode passkey: %w", err)
	}
	return PasskeyCredential{ID: c.ID, Data: data}, nil
}

// passkeyOwner adapts PasskeyUser to the library's User interface.
type passkeyOwner struct {
	user        PasskeyUser
	credentials []webauthn.Credential
}

func newPasskeyOwner(user PasskeyUser) (*passkeyOwner, error) {
	owner := &passkeyOwner{user: user, credentials: make([]webauthn.Credential, len(user.Credentials))}
	for i, data := range user.Credentials {
		if err := json.Unmarshal(data, &owner.credentials[i]); err != nil {
			return nil, fmt.Errorf("decode stored passkey: %w", err)
		}
	}
	return owner, nil
}

func (o *passkeyOwner) WebAuthnID() []byte                         { return o.user.Handle }
func (o *passkeyOwner) WebAuthnName() string                       { return o.user.Name }
func (o *passkeyOwner) WebAuthnDisplayName() string                { return o.user.DisplayName }
func (o *passkeyOwner) WebAuthnCredentials() []webauthn.Credential { return o.credentials }
