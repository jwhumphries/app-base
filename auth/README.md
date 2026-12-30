# auth

The sign-in parts that app-base apps share: argon2id password hashing, random
tokens, Google and GitHub OAuth, and passkeys. It has no storage, no HTTP
handlers and no web framework. The app owns its tables, cookies and routes and
calls this module in between.

```sh
go get github.com/jwhumphries/app-base/auth@v0.1.0
```

The module lives in a subdirectory, so its versions are tags named
`auth/vX.Y.Z`; the plain `vX.Y.Z` app-base tags do not version it.

| Part | What |
|---|---|
| `Hasher` | argon2id, a limited number at once |
| `NewToken`, `HashToken` | 256-bit random token for sessions and emailed links; the SHA-256 to store |
| `Provider`: `Google`, `GitHub` | consent page address; code to `Identity` |
| `OAuthState`, `StateSealer` | the signed 10-minute cookie value between redirect and callback |
| `Passkeys` | registration and sign-in without a username |

Build each once at startup and share it. All are safe for concurrent use.

## Passwords

```go
hasher := auth.NewHasher(0) // 0 means 2 at once

hash := "" // no such user, or a user without a password
if user != nil {
	hash = user.PasswordHash
}
ok, err := hasher.Verify(ctx, password, hash)
```

Always call `Verify`, also when there is nothing to check. An empty hash never
matches but takes as long as a real one, so the time does not show which
addresses have an account.

Each hash uses 64 MB, one pass and one thread. The parallelism is fixed instead
of following the CPU count, so a hash costs the same on every machine. Waiting
for a slot stops when `ctx` is done, and returns its error. On a small machine
also set `GOMEMLIMIT`, so finished hashes are collected in time. Limit the
password's length before hashing.

## Sessions and emailed links

Put `NewToken()` in the cookie or link and store only `HashToken(token)`. Look
it up by hash.

## Google and GitHub

```go
cfg := auth.ProviderConfig{
	ClientID: id, ClientSecret: secret,
	RedirectURL: baseURL + "/api/auth/oauth/google/callback",
	HTTPClient:  &http.Client{Timeout: 10 * time.Second},
}
google, err := auth.NewGoogle(cfg)       // likewise auth.NewGitHub
sealer, err := auth.NewStateSealer(key)  // at least 32 random bytes
```

Start:

```go
state := auth.NewOAuthState(p.Name())
value, err := sealer.Seal(state)
// Set value as an HttpOnly, SameSite=Lax cookie, Secure in production, with
// Max-Age auth.OAuthStateTTL. Then redirect to:
p.AuthURL(state.State, state.Nonce, state.Verifier)
```

Callback:

```go
// Clear the cookie. An "error" query parameter, such as access_denied, means
// the user or the provider stopped the sign-in.
state, err := sealer.Open(cookie.Value, p.Name(), query.Get("state"))
// ErrStateInvalid, ErrStateExpired: back to the sign-in page.
identity, err := p.Exchange(ctx, query.Get("code"), state.Nonce, state.Verifier)
```

`Open` checks the signature, the expiry, that the cookie is for this provider,
and that the state matches. The cookie value is signed, not encrypted.

| | Google | GitHub |
|---|---|---|
| Register | OAuth client, type web application | OAuth app |
| Scopes | `openid email profile` | `read:user user:email` |
| Protection | PKCE S256, nonce | PKCE S256 |
| `Subject` | `sub` | numeric id from `GET /user` |
| `Email` | `email` claim, with `EmailVerified` from `email_verified` | primary address from `GET /user/emails` if verified, else empty |
| `Name` | `name` claim, may be empty | name, else login |

Constructing a provider makes no requests and fails on an incomplete config or
an HTTP client without a timeout. Google's endpoints are fixed in `google.go`
instead of read from its discovery document, so an app starts while Google is
unreachable. If Google moves them, this module needs a release. Its signing
keys are fetched on first use and again when they rotate.

Emails come as the provider spells them. Trim and lower-case them as you do
for sign-up before comparing.

### Linking accounts

With the `Identity`, in one transaction, take the first rule that fits:

1. The (provider, subject) pair is known: sign in as its user.
2. Someone is signed in already: link the identity to their account.
3. The identity's email is verified and matches a user whose email is
   verified: link and sign in.
4. It matches a user whose email is **not** verified: remove everything that
   user could sign in with, mark the email verified, then link and sign in.
5. No verified email: do not create a user; send them to the sign-in page with
   an error.
6. Otherwise: create a user with a verified email.

**Why rule 4 exists.** Anyone can sign up with someone else's address and a
password of their own, then wait. When the real owner later signs in with
Google, plain linking would put them in an account the first person can still
open. The provider has just proved who owns the address, so whatever was set up
before that proof has to go: password, passkeys, sessions, **linked
identities** (rule 2 lets the first person link their own GitHub account) and
unused emailed tokens (one may have gone to an earlier address). Keep the rest
of the account, as it may be the owner's own unverified sign-up.

Match users by email only for rules 3 and 4, and only when `EmailVerified` is
true. Google vouches for `@gmail.com` and Workspace addresses. For others it
checked the address once, and warns that the mailbox may have changed hands
since. An app where that matters should ask for the password, or an emailed
link, before rule 3 links.

## Passkeys

```go
passkeys, err := auth.NewPasskeys(auth.PasskeyConfig{
	ID: "app.example.com", Name: "My App", Origins: []string{"https://app.example.com"},
})
```

Give each user a handle of 64 random bytes when creating them, and store it.

Registration, for a signed-in user:

```go
ceremony, err := passkeys.BeginRegistration(user)
// Store ceremony.Session under a random token for auth.PasskeyTTL; send the
// token and ceremony.PublicKey to the browser.
credential, err := passkeys.FinishRegistration(user, session, body)
// Store credential.ID (unique) and credential.Data.
```

Sign-in:

```go
ceremony, err := passkeys.BeginLogin()

var user *model.User
credential, err := passkeys.FinishLogin(session, body, func(handle []byte) (auth.PasskeyUser, error) {
	var err error
	user, err = repo.UserByPasskeyHandle(ctx, handle)
	if err != nil {
		return auth.PasskeyUser{}, err
	}
	return passkeyUser(user), nil // Credentials: the Data of each stored passkey
})
// Only now is user signed in. Save credential.Data over the stored one: the
// sign count and flags changed.
```

In the browser, `PublicKey` is what `@simplewebauthn/browser` takes as
`optionsJSON` in `startRegistration` and `startAuthentication`. `body` is the
JSON they return.

- Delete the stored session when it is read, so that a ceremony works once.
- `ErrPasskeyRejected`: the response failed a check. Answer 401.
- `ErrPasskeyCloned`: the sign count did not go up, so a copy of the key may be
  in use. Refuse the sign-in, keep the stored credential as it is, and log it.
- An error from the callback comes back wrapped, so `errors.Is` finds the
  app's own not-found error. Anything else is a server error.

Registration requires a resident key, prefers user verification, asks for no
attestation, and excludes authenticators the user has already added. A changed
`ID` makes every existing passkey useless.

## Tests

`task auth:test`, or `go test -race ./...` here. The providers run against
fakes of the Google and GitHub endpoints and the passkeys against a software
authenticator, so no test needs the network.
