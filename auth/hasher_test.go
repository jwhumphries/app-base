package auth

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/alexedwards/argon2id"
)

func mustVerify(t *testing.T, h *Hasher, password, hash string) bool {
	t.Helper()
	ok, err := h.Verify(t.Context(), password, hash)
	if err != nil {
		t.Fatalf("Verify(%q): %v", hash, err)
	}
	return ok
}

func TestHashRoundTrip(t *testing.T) {
	h := NewHasher(0)
	hash, err := h.Hash(t.Context(), "correct horse")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=1,p=1$") {
		t.Errorf("hash = %q", hash)
	}
	if !mustVerify(t, h, "correct horse", hash) {
		t.Error("correct password rejected")
	}
	if mustVerify(t, h, "wrong horse", hash) {
		t.Error("wrong password accepted")
	}
	again, err := h.Hash(t.Context(), "correct horse")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if again == hash {
		t.Error("the same password hashed twice gives the same hash")
	}
}

func TestVerifyAcceptsHashesWithOtherParams(t *testing.T) {
	hash, err := argon2id.CreateHash("pw", &argon2id.Params{Memory: 1024, Iterations: 2, Parallelism: 3, SaltLength: 16, KeyLength: 32})
	if err != nil {
		t.Fatal(err)
	}
	if !mustVerify(t, NewHasher(0), "pw", hash) {
		t.Error("hash with other parameters rejected")
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	if ok, err := NewHasher(0).Verify(t.Context(), "pw", "not-a-hash"); ok || err == nil {
		t.Errorf("Verify = %v, %v; want false and an error", ok, err)
	}
}

func TestVerifyWithoutHashCostsARealHash(t *testing.T) {
	h := NewHasher(0)
	for _, password := range []string{"", "anything"} {
		if mustVerify(t, h, password, "") {
			t.Errorf("password %q matched the empty hash", password)
		}
	}
	hash, err := h.Hash(t.Context(), "pw")
	if err != nil {
		t.Fatal(err)
	}
	want, wantSalt, wantKey, err := argon2id.DecodeHash(hash)
	if err != nil {
		t.Fatal(err)
	}
	got, salt, key, err := argon2id.DecodeHash(h.dummy)
	if err != nil {
		t.Fatal(err)
	}
	if *got != *want || len(salt) != len(wantSalt) || len(key) != len(wantKey) {
		t.Errorf("dummy hash parameters %+v, want %+v", got, want)
	}
}

func TestHasherLimit(t *testing.T) {
	for _, tt := range []struct{ limit, want int }{{0, DefaultHashLimit}, {-1, DefaultHashLimit}, {1, 1}, {3, 3}} {
		synctest.Test(t, func(t *testing.T) {
			h := NewHasher(tt.limit)
			var releases []func()
			for range tt.want {
				release, err := h.acquire(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				releases = append(releases, release)
			}
			var finished sync.WaitGroup
			done := false
			finished.Go(func() {
				if _, err := h.Hash(t.Context(), "pw"); err != nil {
					t.Errorf("Hash: %v", err)
				}
				done = true
			})
			synctest.Wait()
			if done {
				t.Errorf("limit %d: a hash ran while %d were running", tt.limit, tt.want)
			}
			releases[0]()
			finished.Wait()
			if len(h.slots) != tt.want-1 {
				t.Errorf("limit %d: %d slots taken after the hash, want %d", tt.limit, len(h.slots), tt.want-1)
			}
		})
	}
}

func TestHasherWaitStopsWithContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHasher(1)
		release, err := h.acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		errs := make(chan error, 2)
		go func() { _, err := h.Hash(ctx, "pw"); errs <- err }()
		go func() { _, err := h.Verify(ctx, "pw", ""); errs <- err }()
		synctest.Wait()
		if len(errs) != 0 {
			t.Fatal("a hash did not wait for the slot")
		}
		cancel()
		for range 2 {
			if err := <-errs; !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want context.Canceled", err)
			}
		}
		release()
		if _, err := h.Hash(ctx, "pw"); !errors.Is(err, context.Canceled) {
			t.Errorf("free slot, cancelled ctx: error = %v, want context.Canceled", err)
		}
	})
}
