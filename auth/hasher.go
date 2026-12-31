package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/alexedwards/argon2id"
)

// DefaultHashLimit is how many hashes run at once when NewHasher gets 0.
const DefaultHashLimit = 2

// Hasher hashes passwords with argon2id. Each hash uses 64 MB, so a Hasher
// runs a limited number at once; share one across the app.
type Hasher struct {
	slots  chan struct{}
	params *argon2id.Params
	dummy  string
}

// NewHasher returns a Hasher that runs at most limit hashes at once, or
// DefaultHashLimit when limit is not positive.
func NewHasher(limit int) *Hasher {
	if limit <= 0 {
		limit = DefaultHashLimit
	}
	// The library's default parallelism is the CPU count, which would make
	// the cost of a hash depend on the machine that created it.
	params := &argon2id.Params{Memory: 64 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
	return &Hasher{slots: make(chan struct{}, limit), params: params, dummy: dummyHash(params)}
}

// Hash returns the encoded argon2id hash of password. It waits for a free
// slot until ctx is done.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	hash, err := argon2id.CreateHash(password, h.params)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return hash, nil
}

// Verify reports whether password matches hash. An empty hash never matches
// but costs the same as a real one: pass "" when the user does not exist or
// has no password, so the response time does not tell them apart.
func (h *Hasher) Verify(ctx context.Context, password, hash string) (bool, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	known := hash != ""
	if !known {
		hash = h.dummy
	}
	match, err := argon2id.ComparePasswordAndHash(password, hash)
	if err != nil {
		return false, fmt.Errorf("verify password: %w", err)
	}
	return known && match, nil
}

func (h *Hasher) acquire(ctx context.Context) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("wait to hash password: %w", err)
	}
	select {
	case h.slots <- struct{}{}:
		return func() { <-h.slots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait to hash password: %w", ctx.Err())
	}
}

// dummyHash encodes a random key instead of computing one, so NewHasher
// costs nothing.
func dummyHash(p *argon2id.Params) string {
	b := make([]byte, p.SaltLength+p.KeyLength)
	_, _ = rand.Read(b)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		p.Memory, p.Iterations, p.Parallelism,
		enc.EncodeToString(b[:p.SaltLength]), enc.EncodeToString(b[p.SaltLength:]))
}
