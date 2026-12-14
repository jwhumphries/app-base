package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var flavors = []string{"spa", "templ"}

func hookDir(t *testing.T, flavor string) string {
	t.Helper()
	d, err := filepath.Abs(filepath.Join("..", flavor, ".githooks"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// hookClone is a clone whose pre-push hook is the flavor's committed hook.
func (r *repo) hookClone(name, flavor string) string {
	r.t.Helper()
	dir := r.clone(name)
	git(r.t, dir, "config", "core.hooksPath", hookDir(r.t, flavor))
	return dir
}

func push(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"push"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok { //nolint:errorlint // exec returns *ExitError directly
			return ee.ExitCode(), string(out)
		}
		t.Fatal(err)
	}
	return 0, string(out)
}

func TestHookIsSharedAndExecutable(t *testing.T) {
	var first []byte
	for _, f := range flavors {
		p := filepath.Join(hookDir(t, f), "pre-push")
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if first != nil && !bytes.Equal(first, b) {
			t.Errorf("%s differs from spa's hook", p)
		}
		first = b
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm()&0o111 == 0 {
			t.Errorf("%s is not executable", p)
		}
	}
}

func TestHookAttestedPush(t *testing.T) {
	for _, flavor := range flavors {
		t.Run(flavor, func(t *testing.T) {
			r := newRepo(t)
			a := r.hookClone("a", flavor)
			git(t, a, "switch", "--quiet", "-c", "f1")
			r.commit(a, "f1.txt", "f1\n")
			code, out := push(t, a, "origin", "f1")
			if code != 0 || !strings.Contains(out, "pushed refs/notes/checks") {
				t.Fatalf("push: exit %d\n%s", code, out)
			}
			r.wantCI("f1", exitOK)
			if r.checkRuns() != 1 {
				t.Errorf("checks ran %d times", r.checkRuns())
			}
		})
	}
}

func TestHookFailingCheckBlocksPush(t *testing.T) {
	r := newRepo(t)
	a := r.hookClone("a", "spa")
	git(t, a, "switch", "--quiet", "-c", "f9")
	r.commit(a, "FAIL", "x\n")
	before := r.remoteNotes()
	code, out := push(t, a, "origin", "f9")
	if code == 0 || !strings.Contains(out, "checks FAILED") {
		t.Errorf("push: exit %d, want failure\n%s", code, out)
	}
	if git(t, a, "ls-remote", r.remote, "refs/heads/f9") != "" {
		t.Error("branch reached the remote")
	}
	if r.remoteNotes() != before {
		t.Error("remote notes changed")
	}
}

func TestHookNoVerifySkips(t *testing.T) {
	r := newRepo(t)
	a := r.hookClone("a", "spa")
	git(t, a, "switch", "--quiet", "-c", "f2")
	r.commit(a, "f2.txt", "f2\n")
	before := r.remoteNotes()
	if code, out := push(t, a, "--no-verify", "origin", "f2"); code != 0 {
		t.Fatalf("push: %d\n%s", code, out)
	}
	if r.remoteNotes() != before || r.checkRuns() != 0 {
		t.Error("--no-verify ran the hook")
	}
	r.wantCI("f2", exitMissing)
}

func TestHookTagsDeletesAndSeveralRefs(t *testing.T) {
	r := newRepo(t)
	a := r.hookClone("a", "templ")
	git(t, a, "switch", "--quiet", "-c", "f1")
	r.commit(a, "f1.txt", "f1\n")
	git(t, a, "switch", "--quiet", "-c", "f2", "main")
	r.commit(a, "f2.txt", "f2\n")
	if code, out := push(t, a, "origin", "f1", "f2"); code != 0 {
		t.Fatalf("push two branches: %d\n%s", code, out)
	}
	r.wantCI("f1", exitOK)
	r.wantCI("f2", exitOK)
	runs := r.checkRuns()

	git(t, a, "tag", "v0.1.0", "f1")
	git(t, a, "tag", "-a", "-m", "rel", "v0.1.1", "f2")
	code, out := push(t, a, "origin", "v0.1.0", "v0.1.1")
	if code != 0 || strings.Count(out, "already attested") != 2 || r.checkRuns() != runs {
		t.Errorf("tag push: exit %d, runs %d->%d\n%s", code, runs, r.checkRuns(), out)
	}
	r.wantCI("v0.1.1", exitOK)

	if code, out := push(t, a, "origin", "--delete", "f2"); code != 0 || r.checkRuns() != runs {
		t.Errorf("delete: exit %d\n%s", code, out)
	}
	if code, out := push(t, a, "origin", "refs/notes/checks"); code != 0 || r.checkRuns() != runs {
		t.Errorf("notes push: exit %d\n%s", code, out)
	}
}

func TestHookWithoutToolLetsPushThrough(t *testing.T) {
	r := newRepo(t)
	a := r.hookClone("a", "spa")
	git(t, a, "config", "--unset", "attest.bin")
	git(t, a, "switch", "--quiet", "-c", "f1")
	r.commit(a, "f1.txt", "f1\n")
	code, out := push(t, a, "origin", "f1")
	if code != 0 || !strings.Contains(out, "attest not found") {
		t.Errorf("exit %d\n%s", code, out)
	}
	r.wantCI("f1", exitMissing)
}

func TestHookInnerPushDoesNotRecurse(t *testing.T) {
	r := newRepo(t)
	a := r.hookClone("a", "spa")
	git(t, a, "switch", "--quiet", "-c", "f1")
	r.commit(a, "FAIL", "x\n")
	cmd := exec.Command("git", "push", "origin", "f1")
	cmd.Dir = a
	cmd.Env = append(os.Environ(), "ATTEST_INNER_PUSH=1")
	if out, err := cmd.CombinedOutput(); err != nil || r.checkRuns() != 0 {
		t.Errorf("inner push ran the hook: %v\n%s", err, out)
	}
}
