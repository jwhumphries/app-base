package auth

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
)

const (
	testRPID   = "app.example.com"
	testOrigin = "https://app.example.com"
)

const (
	flagUserPresent  = 0x01
	flagUserVerified = 0x04
	flagAttested     = 0x40
)

type b64 []byte

func (b b64) MarshalJSON() ([]byte, error) {
	return json.Marshal(base64.RawURLEncoding.EncodeToString(b))
}

func (b *b64) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	*b = raw
	return err
}

// authenticator is a software passkey with one ES256 credential. It plays the
// browser too: it takes the options JSON and returns the response JSON.
type authenticator struct {
	origin string
	key    *ecdsa.PrivateKey
	id     []byte
	handle []byte
	count  uint32
}

func newAuthenticator(t *testing.T) *authenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &authenticator{origin: testOrigin, key: key, id: []byte(rand.Text())}
}

func (a *authenticator) authData(rpID string, flags byte) []byte {
	hash := sha256.Sum256([]byte(rpID))
	return binary.BigEndian.AppendUint32(append(hash[:], flags), a.count)
}

func (a *authenticator) clientData(t *testing.T, kind string, challenge b64) []byte {
	t.Helper()
	return mustJSON(t, map[string]any{"type": kind, "challenge": challenge, "origin": a.origin, "crossOrigin": false})
}

func (a *authenticator) register(t *testing.T, options []byte) []byte {
	t.Helper()
	var opts struct {
		Challenge b64
		RP        struct{ ID string }
		User      struct{ ID b64 }
	}
	mustDecode(t, options, &opts)
	a.handle = opts.User.ID

	point, err := a.key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	cose := mustCBOR(t, webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{KeyType: int64(webauthncose.EllipticKey), Algorithm: int64(webauthncose.AlgES256)},
		Curve:         int64(webauthncose.P256),
		XCoord:        point[1:33],
		YCoord:        point[33:],
	})
	data := a.authData(opts.RP.ID, flagUserPresent|flagUserVerified|flagAttested)
	data = append(data, make([]byte, 16)...) // AAGUID
	data = binary.BigEndian.AppendUint16(data, uint16(len(a.id)))
	data = append(append(data, a.id...), cose...)
	return mustJSON(t, map[string]any{
		"id": b64(a.id), "rawId": b64(a.id), "type": "public-key", "clientExtensionResults": map[string]any{},
		"response": map[string]any{
			"clientDataJSON":    b64(a.clientData(t, "webauthn.create", opts.Challenge)),
			"attestationObject": b64(mustCBOR(t, map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": data})),
			"transports":        []string{"internal"},
		},
	})
}

func (a *authenticator) signIn(t *testing.T, options []byte) []byte {
	t.Helper()
	var opts struct {
		Challenge b64
		RPID      string
	}
	mustDecode(t, options, &opts)
	a.count++
	authData := a.authData(opts.RPID, flagUserPresent|flagUserVerified)
	clientData := a.clientData(t, "webauthn.get", opts.Challenge)
	clientHash := sha256.Sum256(clientData)
	digest := sha256.Sum256(append(slices.Clone(authData), clientHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return mustJSON(t, map[string]any{
		"id": b64(a.id), "rawId": b64(a.id), "type": "public-key", "clientExtensionResults": map[string]any{},
		"response": map[string]any{
			"clientDataJSON": b64(clientData), "authenticatorData": b64(authData), "signature": b64(sig), "userHandle": b64(a.handle),
		},
	})
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustCBOR(t *testing.T, v any) []byte {
	t.Helper()
	data, err := webauthncbor.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func mustDecode(t *testing.T, data []byte, into any) {
	t.Helper()
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
}

func testPasskeys(t *testing.T) *Passkeys {
	t.Helper()
	p, err := NewPasskeys(PasskeyConfig{ID: testRPID, Name: "App", Origins: []string{testOrigin}})
	if err != nil {
		t.Fatalf("NewPasskeys: %v", err)
	}
	return p
}

func testUser() PasskeyUser {
	handle := make([]byte, 64)
	_, _ = rand.Read(handle)
	return PasskeyUser{Handle: handle, Name: "ada@example.com", DisplayName: "Ada"}
}

func beginRegistration(t *testing.T, p *Passkeys, user PasskeyUser) PasskeyCeremony {
	t.Helper()
	c, err := p.BeginRegistration(user)
	if err != nil {
		t.Fatalf("BeginRegistration: %v", err)
	}
	return c
}

func beginLogin(t *testing.T, p *Passkeys) PasskeyCeremony {
	t.Helper()
	c, err := p.BeginLogin()
	if err != nil {
		t.Fatalf("BeginLogin: %v", err)
	}
	return c
}

// register returns user with a new passkey held by the returned authenticator.
func register(t *testing.T, p *Passkeys, user PasskeyUser) (PasskeyUser, *authenticator) {
	t.Helper()
	a := newAuthenticator(t)
	c := beginRegistration(t, p, user)
	credential, err := p.FinishRegistration(user, c.Session, a.register(t, c.PublicKey))
	if err != nil {
		t.Fatalf("FinishRegistration: %v", err)
	}
	if !bytes.Equal(credential.ID, a.id) {
		t.Errorf("credential id = %x, want %x", credential.ID, a.id)
	}
	user.Credentials = append(slices.Clone(user.Credentials), credential.Data)
	return user, a
}

func finder(users ...PasskeyUser) func([]byte) (PasskeyUser, error) {
	return func(handle []byte) (PasskeyUser, error) {
		for _, u := range users {
			if bytes.Equal(u.Handle, handle) {
				return u, nil
			}
		}
		return PasskeyUser{}, errNoUser
	}
}

var errNoUser = errors.New("no such user")

func signCount(t *testing.T, data []byte) uint32 {
	t.Helper()
	var c struct {
		Authenticator struct{ SignCount uint32 }
	}
	mustDecode(t, data, &c)
	return c.Authenticator.SignCount
}

func TestPasskeyConfig(t *testing.T) {
	for name, cfg := range map[string]PasskeyConfig{
		"no id":      {Name: "App", Origins: []string{testOrigin}},
		"no name":    {ID: testRPID, Origins: []string{testOrigin}},
		"no origins": {ID: testRPID, Name: "App"},
		"url as id":  {ID: testOrigin, Name: "App", Origins: []string{testOrigin}},
	} {
		if _, err := NewPasskeys(cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPasskeyRegistrationAndSignIn(t *testing.T) {
	p := testPasskeys(t)
	ada, key := register(t, p, testUser())
	grace, _ := register(t, p, testUser())

	for want := uint32(1); want <= 2; want++ {
		c := beginLogin(t, p)
		var found PasskeyUser
		credential, err := p.FinishLogin(c.Session, key.signIn(t, c.PublicKey), func(handle []byte) (PasskeyUser, error) {
			var err error
			found, err = finder(grace, ada)(handle)
			return found, err
		})
		if err != nil {
			t.Fatalf("FinishLogin %d: %v", want, err)
		}
		if !bytes.Equal(found.Handle, ada.Handle) || !bytes.Equal(credential.ID, key.id) {
			t.Error("signed in as the wrong user")
		}
		if got := signCount(t, credential.Data); got != want {
			t.Errorf("sign count = %d, want %d", got, want)
		}
		ada.Credentials[0] = credential.Data
	}
}

func TestPasskeyOptions(t *testing.T) {
	p := testPasskeys(t)
	user, key := register(t, p, testUser())

	var create struct {
		RP                     struct{ ID, Name string }
		User                   struct{ ID b64 }
		AuthenticatorSelection struct {
			ResidentKey, UserVerification string
			RequireResidentKey            bool
		}
		ExcludeCredentials []struct{ ID b64 }
	}
	mustDecode(t, beginRegistration(t, p, user).PublicKey, &create)
	if create.RP.ID != testRPID || create.RP.Name != "App" || !bytes.Equal(create.User.ID, user.Handle) {
		t.Errorf("rp %+v, user %x", create.RP, create.User.ID)
	}
	if s := create.AuthenticatorSelection; s.ResidentKey != "required" || !s.RequireResidentKey || s.UserVerification != "preferred" {
		t.Errorf("authenticatorSelection = %+v", s)
	}
	if e := create.ExcludeCredentials; len(e) != 1 || !bytes.Equal(e[0].ID, key.id) {
		t.Errorf("excludeCredentials = %v, want the existing passkey", e)
	}

	var get struct {
		RPID             string
		UserVerification string
		AllowCredentials []any
	}
	mustDecode(t, beginLogin(t, p).PublicKey, &get)
	if get.RPID != testRPID || get.UserVerification != "preferred" || len(get.AllowCredentials) != 0 {
		t.Errorf("sign-in options = %+v", get)
	}
}

func TestPasskeyCloneWarning(t *testing.T) {
	p := testPasskeys(t)
	user, key := register(t, p, testUser())
	clone := *key

	c := beginLogin(t, p)
	credential, err := p.FinishLogin(c.Session, key.signIn(t, c.PublicKey), finder(user))
	if err != nil {
		t.Fatalf("FinishLogin: %v", err)
	}
	user.Credentials[0] = credential.Data

	c = beginLogin(t, p)
	got, err := p.FinishLogin(c.Session, clone.signIn(t, c.PublicKey), finder(user))
	if !errors.Is(err, ErrPasskeyCloned) {
		t.Errorf("error = %v, want ErrPasskeyCloned", err)
	}
	if got.ID != nil || got.Data != nil {
		t.Error("a cloned passkey returned a credential")
	}
}

func TestPasskeyWithoutASignCount(t *testing.T) {
	p := testPasskeys(t)
	user, key := register(t, p, testUser())
	for range 2 {
		key.count = ^uint32(0) // signIn adds one, so synced passkeys' constant 0
		c := beginLogin(t, p)
		if _, err := p.FinishLogin(c.Session, key.signIn(t, c.PublicKey), finder(user)); err != nil {
			t.Fatalf("FinishLogin: %v", err)
		}
	}
}

func TestPasskeySignInRejections(t *testing.T) {
	p := testPasskeys(t)
	user, key := register(t, p, testUser())
	forger := *newAuthenticator(t)
	forger.id, forger.handle = key.id, key.handle
	phished := *key
	phished.origin = "https://app.example.com.evil.example"
	removed := user
	removed.Credentials = nil
	broken := user
	broken.Credentials = [][]byte{[]byte("{")}

	c := beginLogin(t, p)
	other := beginLogin(t, p)
	registration := beginRegistration(t, p, user)
	for _, tt := range []struct {
		name     string
		session  []byte
		response []byte
		find     func([]byte) (PasskeyUser, error)
		want     error
	}{
		{"another key", c.Session, forger.signIn(t, c.PublicKey), finder(user), ErrPasskeyRejected},
		{"another origin", c.Session, phished.signIn(t, c.PublicKey), finder(user), ErrPasskeyRejected},
		{"another challenge", other.Session, key.signIn(t, c.PublicKey), finder(user), ErrPasskeyRejected},
		{"a registration's session", registration.Session, key.signIn(t, registration.PublicKey), finder(user), ErrPasskeyRejected},
		{"a removed passkey", c.Session, key.signIn(t, c.PublicKey), finder(removed), ErrPasskeyRejected},
		{"not json", c.Session, []byte("nope"), finder(user), ErrPasskeyRejected},
		{"an unknown user", c.Session, key.signIn(t, c.PublicKey), finder(), errNoUser},
	} {
		got, err := p.FinishLogin(tt.session, tt.response, tt.find)
		if !errors.Is(err, tt.want) || got.ID != nil {
			t.Errorf("%s: FinishLogin = %x, %v; want %v", tt.name, got.ID, err, tt.want)
		}
	}
	for name, err := range map[string]error{
		"broken session":    finishError(p, []byte("{"), key.signIn(t, c.PublicKey), finder(user)),
		"broken credential": finishError(p, c.Session, key.signIn(t, c.PublicKey), finder(broken)),
	} {
		if err == nil || errors.Is(err, ErrPasskeyRejected) {
			t.Errorf("%s: error = %v, want one that does not blame the passkey", name, err)
		}
	}
}

func finishError(p *Passkeys, session, response []byte, find func([]byte) (PasskeyUser, error)) error {
	_, err := p.FinishLogin(session, response, find)
	return err
}

func TestPasskeyRegistrationRejections(t *testing.T) {
	p := testPasskeys(t)
	user := testUser()
	c := beginRegistration(t, p, user)
	phished := newAuthenticator(t)
	phished.origin = "https://evil.example"
	for _, tt := range []struct {
		name     string
		user     PasskeyUser
		session  []byte
		response []byte
	}{
		{"another user", testUser(), c.Session, newAuthenticator(t).register(t, c.PublicKey)},
		{"another challenge", user, beginRegistration(t, p, user).Session, newAuthenticator(t).register(t, c.PublicKey)},
		{"another origin", user, c.Session, phished.register(t, c.PublicKey)},
		{"a sign-in's session", user, beginLogin(t, p).Session, newAuthenticator(t).register(t, c.PublicKey)},
		{"not json", user, c.Session, []byte("nope")},
	} {
		if _, err := p.FinishRegistration(tt.user, tt.session, tt.response); !errors.Is(err, ErrPasskeyRejected) {
			t.Errorf("%s: error = %v, want ErrPasskeyRejected", tt.name, err)
		}
	}
}

func TestPasskeyCeremoniesExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := testPasskeys(t)
		user, key := register(t, p, testUser())
		create, get := beginRegistration(t, p, user), beginLogin(t, p)
		time.Sleep(PasskeyTTL + time.Second)
		if _, err := p.FinishRegistration(user, create.Session, newAuthenticator(t).register(t, create.PublicKey)); !errors.Is(err, ErrPasskeyRejected) {
			t.Errorf("registration: error = %v, want ErrPasskeyRejected", err)
		}
		if _, err := p.FinishLogin(get.Session, key.signIn(t, get.PublicKey), finder(user)); !errors.Is(err, ErrPasskeyRejected) {
			t.Errorf("sign-in: error = %v, want ErrPasskeyRejected", err)
		}
	})
}
