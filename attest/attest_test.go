package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// push runs the pre-push flow for rev, then pushes the branch without hooks.
func (r *repo) attestedPush(dir, ref string) {
	r.t.Helper()
	mustAttest(r.t, dir, "run", "--rev", ref)
	git(r.t, dir, "push", "--quiet", "--no-verify", "origin", ref)
}

func TestAttestedPushVerifies(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "f1")
	r.commit(a, "f1.txt", "f1\n")
	r.attestedPush(a, "f1")

	r.wantCI("f1", exitOK)
	if r.checkRuns() != 1 {
		t.Errorf("checks ran %d times, want 1", r.checkRuns())
	}
	note := git(t, a, "notes", "--ref=checks", "show", tree(t, a, "f1"))
	for _, want := range []string{
		"attest-v1\ntree " + tree(t, a, "f1") + "\nchecks lint,test\n",
		"module github.com/jwhumphries/app-base/dagger@v0.1.0\nengine v1.0.0\n",
		"signer dev\n-----BEGIN SSH SIGNATURE-----\n",
	} {
		if !strings.Contains(note, want) {
			t.Errorf("note lacks %q:\n%s", want, note)
		}
	}
}

func TestNoNoteIsMissing(t *testing.T) {
	r := newRepo(t)
	bot := r.clone("bot")
	git(t, bot, "switch", "--quiet", "-c", "bot1")
	r.commit(bot, "dep.txt", "bump\n")
	git(t, bot, "push", "--quiet", "--no-verify", "origin", "bot1")
	r.wantCI("bot1", exitMissing)

	// The remote now has notes, but none for this tree.
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "f1")
	r.commit(a, "f1.txt", "f1\n")
	r.attestedPush(a, "f1")
	r.wantCI("bot1", exitMissing)
}

func TestTamperedStatementIsInvalid(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "f3")
	r.commit(a, "f3.txt", "f3\n")
	r.attestedPush(a, "f3")
	tr := tree(t, a, "f3")
	note := git(t, a, "notes", "--ref=checks", "show", tr) + "\n"
	tampered := strings.Replace(note, "dagger@v0.1.0", "dagger@v9.9.9", 1)
	putNote(t, a, tr, []byte(tampered))

	got, out := r.ciVerify("f3")
	if got != exitInvalid || !strings.Contains(out, "signature check failed") {
		t.Errorf("exit %d, want 1 with a signature failure:\n%s", got, out)
	}
}

func TestNoteCopiedToAnotherTreeIsInvalid(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "f1")
	r.commit(a, "f1.txt", "f1\n")
	r.attestedPush(a, "f1")
	note := git(t, a, "notes", "--ref=checks", "show", tree(t, a, "f1")) + "\n"

	git(t, a, "switch", "--quiet", "-c", "f2", "main")
	r.commit(a, "f2.txt", "f2\n")
	git(t, a, "push", "--quiet", "--no-verify", "origin", "f2")
	putNote(t, a, tree(t, a, "f2"), []byte(note))

	got, out := r.ciVerify("f2")
	if got != exitInvalid || !strings.Contains(out, "statement is for tree") {
		t.Errorf("exit %d, want 1 for a tree mismatch:\n%s", got, out)
	}
}

func TestKeyNotInAllowedSignersIsInvalid(t *testing.T) {
	for _, id := range []string{"dev", "attacker"} {
		t.Run("claims "+id, func(t *testing.T) {
			r := newRepo(t)
			a := r.clone("a")
			git(t, a, "switch", "--quiet", "-c", "f4")
			r.commit(a, "f4.txt", "f4\n")
			git(t, a, "push", "--quiet", "--no-verify", "origin", "f4")
			mustAttest(t, a, "sign", "--rev", "f4", "--key", shared.evilKey, "--identity", id)
			git(t, a, "push", "--quiet", "--no-verify", "origin", "refs/notes/checks")
			r.wantCI("f4", exitInvalid)
		})
	}
}

func TestAllowedSignersOnBranchIsIgnored(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "evil")
	f, err := os.OpenFile(filepath.Join(a, ".attest/allowed_signers"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(signerLine(t, "attacker", shared.evilKey))
	_ = f.Close()
	r.commit(a, "evil.txt", "evil\n")
	git(t, a, "push", "--quiet", "--no-verify", "origin", "evil")
	mustAttest(t, a, "sign", "--rev", "evil", "--key", shared.evilKey, "--identity", "attacker")
	git(t, a, "push", "--quiet", "--no-verify", "origin", "refs/notes/checks")

	r.wantCI("evil", exitInvalid)
	// The branch's own file would accept it, which is why main's copy is used.
	if code, out := attest(t, a, "verify", "--rev", "evil", "--allowed-from", "evil"); code != exitOK {
		t.Errorf("control: exit %d, want 0\n%s", code, out)
	}
	if code, out := attest(t, a, "verify", "--rev", "evil"); code != exitInvalid {
		t.Errorf("default --allowed-from origin/main: exit %d, want 1\n%s", code, out)
	}
}

func TestSameTreeReusesAttestation(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "f1")
	r.commit(a, "f1.txt", "f1\n")
	r.commit(a, "f1b.txt", "f1b\n")
	r.attestedPush(a, "f1")
	runs := r.checkRuns()

	reuse := func(name, ref string) {
		t.Helper()
		code, out := attest(t, a, "run", "--rev", ref)
		if code != exitOK || !strings.Contains(out, "already attested") {
			t.Errorf("%s: exit %d, want 0 and a skip\n%s", name, code, out)
		}
		if r.checkRuns() != runs {
			t.Errorf("%s: checks ran again", name)
		}
		git(t, a, "push", "--quiet", "--no-verify", "--force", "origin", ref)
		r.wantCI(ref, exitOK)
	}

	git(t, a, "switch", "--quiet", "-c", "merge", "main")
	git(t, a, "merge", "--quiet", "--no-ff", "-m", "merge f1", "f1")
	reuse("merge commit, base unchanged", "merge")

	git(t, a, "switch", "--quiet", "-c", "squash", "main")
	git(t, a, "merge", "--quiet", "--squash", "f1")
	git(t, a, "commit", "--quiet", "-m", "squash f1")
	reuse("squash merge, base unchanged", "squash")

	git(t, a, "tag", "v0.1.0", "f1")
	reuse("lightweight tag", "v0.1.0")
	git(t, a, "tag", "-a", "-m", "release", "v0.1.1", "squash")
	reuse("annotated tag", "v0.1.1")

	git(t, a, "switch", "--quiet", "f1")
	git(t, a, "commit", "--quiet", "--amend", "-m", "f1 reworded")
	reuse("message-only amend", "f1")
}

func TestChangedTreeHasNoNote(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "f8")
	r.commit(a, "f8.txt", "f8\n")
	r.attestedPush(a, "f8")

	write(t, a, "f8.txt", "f8 changed\n")
	git(t, a, "commit", "--quiet", "--all", "--amend", "--no-edit")
	git(t, a, "push", "--quiet", "--no-verify", "--force", "origin", "f8")
	r.wantCI("f8", exitMissing)

	r.attestedPush(a, "f8")
	r.wantCI("f8", exitOK)

	// Merge and squash onto a base that moved make new trees.
	git(t, a, "switch", "--quiet", "-c", "f5", "main")
	r.commit(a, "f5.txt", "f5\n")
	r.attestedPush(a, "f5")
	git(t, a, "switch", "--quiet", "main")
	r.commit(a, "m2.txt", "m2\n")
	git(t, a, "branch", "base", "main")
	git(t, a, "merge", "--quiet", "--no-ff", "-m", "merge f5", "f5")
	git(t, a, "push", "--quiet", "--no-verify", "origin", "main")
	r.wantCI("main", exitMissing)

	git(t, a, "switch", "--quiet", "-c", "sq", "base")
	git(t, a, "merge", "--quiet", "--squash", "f5")
	git(t, a, "commit", "--quiet", "-m", "squash f5")
	git(t, a, "push", "--quiet", "--no-verify", "origin", "sq")
	r.wantCI("sq", exitMissing)
}

func TestCheckFailureBlocksAndWritesNoNote(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "f9")
	r.commit(a, "FAIL", "x\n")
	before := r.remoteNotes()

	code, out := attest(t, a, "run", "--rev", "f9")
	if code != exitInvalid || !strings.Contains(out, "checks FAILED") {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
	if gitCode(a, "notes", "--ref=checks", "list", tree(t, a, "f9")) == 0 {
		t.Error("a note was written for a failing tree")
	}
	if r.remoteNotes() != before {
		t.Error("remote notes changed")
	}
}

func TestChecksRunOnTheCommittedTree(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "clean")
	r.commit(a, "ok.txt", "ok\n")
	write(t, a, "FAIL", "untracked\n")
	if code, out := attest(t, a, "run", "--rev", "clean"); code != exitOK {
		t.Errorf("untracked FAIL file changed the result: exit %d\n%s", code, out)
	}
	if err := os.Remove(filepath.Join(a, "FAIL")); err != nil {
		t.Fatal(err)
	}

	git(t, a, "switch", "--quiet", "-c", "dirty", "main")
	r.commit(a, "FAIL", "committed\n")
	git(t, a, "rm", "--quiet", "FAIL") // staged, not committed
	if code, out := attest(t, a, "run", "--rev", "dirty"); code != exitInvalid {
		t.Errorf("deleting FAIL in the worktree hid a failing tree: exit %d\n%s", code, out)
	}
}

func TestCheckEnvironment(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	out := filepath.Join(r.root, "env")
	git(t, a, "config", "attest.checkCmd",
		fmt.Sprintf("{ pwd; ls -a; git rev-parse --show-toplevel; echo \"dir=${GIT_DIR:-}\"; } > %s", out))
	git(t, a, "switch", "--quiet", "-c", "env")
	r.commit(a, "x.txt", "x\n")
	cmd := exec.Command(shared.bin, "run", "--rev", "env")
	cmd.Dir = a
	cmd.Env = append(os.Environ(), "GIT_DIR="+filepath.Join(a, ".git"))
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	pwd := lines[0]
	if strings.HasPrefix(pwd, a) {
		t.Errorf("check ran in the clone %s", pwd)
	}
	if filepath.Base(lines[len(lines)-2]) != filepath.Base(pwd) {
		t.Errorf("repo root %q is not the extracted tree %q", lines[len(lines)-2], pwd)
	}
	if lines[len(lines)-1] != "dir=" {
		t.Errorf("GIT_DIR leaked into the check: %q", lines[len(lines)-1])
	}
	for _, want := range []string{"check.sh", "x.txt", ".attest"} {
		if !strings.Contains(string(b), "\n"+want+"\n") {
			t.Errorf("extracted tree lacks %s:\n%s", want, b)
		}
	}
}

func TestDaggerConfigLocations(t *testing.T) {
	tests := []struct {
		name, path, dir, module, engine string
	}{
		{"repo root", "dagger.json", "", "github.com/jwhumphries/app-base/dagger@v0.1.0", "v1.0.0"},
		{".dagger dir", ".dagger/dagger.json", "", "github.com/jwhumphries/app-base/dagger@v0.1.0", "v1.0.0"},
		{"app subdirectory", "app/dagger.json", "app", "github.com/jwhumphries/app-base/dagger@v0.1.0", "v1.0.0"},
		{"app subdirectory, .dagger", "app/.dagger/dagger.json", "app", "github.com/jwhumphries/app-base/dagger@v0.1.0", "v1.0.0"},
		{"dagger.toml", "dagger.toml", "", "github.com/jwhumphries/app-base/dagger@918ac6b9063f8ac62b4757e85ceba385f6ee8c05", "none"},
		{"app subdirectory, dagger.toml", "app/dagger.toml", "app", "github.com/jwhumphries/app-base/dagger@918ac6b9063f8ac62b4757e85ceba385f6ee8c05", "none"},
		{"absent", "", "", "none", "none"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRepo(t)
			a := r.clone("a")
			git(t, a, "rm", "--quiet", "dagger.json")
			if tc.path != "" {
				body := daggerJSONFixture
				if strings.HasSuffix(tc.path, ".toml") {
					body = daggerTOMLFixture
				}
				write(t, a, tc.path, body)
			}
			if tc.dir != "" {
				write(t, a, tc.dir+"/check.sh", checkScript)
				git(t, a, "config", "attest.dir", tc.dir)
			}
			r.commit(a, "x.txt", "x\n")
			mustAttest(t, a, "run", "--rev", "HEAD")
			note := git(t, a, "notes", "--ref=checks", "show", tree(t, a, "HEAD"))
			want := fmt.Sprintf("module %s\nengine %s\n", tc.module, tc.engine)
			if !strings.Contains(note, want) {
				t.Errorf("note lacks %q:\n%s", want, note)
			}
		})
	}
}

func TestAppDirReadsItsOwnAllowedSigners(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	write(t, a, "app/check.sh", checkScript)
	git(t, a, "mv", ".attest", "app/")
	git(t, a, "config", "attest.dir", "app")
	r.commit(a, "app/x.txt", "x\n")
	git(t, a, "push", "--quiet", "--no-verify", "origin", "main")
	mustAttest(t, a, "run", "--rev", "HEAD")
	if code, out := attest(t, a, "verify"); code != exitOK || !strings.Contains(out, "OK tree") {
		t.Errorf("exit %d, want 0 from app/.attest/allowed_signers\n%s", code, out)
	}
}

func TestConcurrentClonesLoseNothing(t *testing.T) {
	r := newRepo(t)
	const clones, perClone = 3, 3
	dirs := make([]string, clones)
	for i := range dirs {
		dirs[i] = r.clone(fmt.Sprintf("c%d", i))
	}
	var wg sync.WaitGroup
	errs := make(chan string, clones*perClone)
	for i, dir := range dirs {
		wg.Go(func() {
			for j := range perClone {
				branch := fmt.Sprintf("c%d-%d", i, j)
				if gitCode(dir, "switch", "--quiet", "-c", branch, "origin/main") != 0 {
					errs <- "switch " + branch
					return
				}
				if os.WriteFile(filepath.Join(dir, branch+".txt"), []byte(branch+"\n"), 0o644) != nil {
					errs <- "write " + branch
					return
				}
				if gitCode(dir, "add", "-A") != 0 || gitCode(dir, "commit", "--quiet", "-m", branch) != 0 {
					errs <- "commit " + branch
					return
				}
				if code, out := attest(t, dir, "run", "--rev", branch); code != 0 {
					errs <- fmt.Sprintf("run %s: %d %s", branch, code, out)
				}
				if gitCode(dir, "push", "--quiet", "--no-verify", "origin", branch) != 0 {
					errs <- "push " + branch
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	for i := range clones {
		for j := range perClone {
			r.wantCI(fmt.Sprintf("c%d-%d", i, j), exitOK)
		}
	}
	if merges := git(t, r.remote, "rev-list", "--merges", "refs/notes/checks"); merges == "" {
		t.Error("remote notes history has no merge commits")
	}
}

func TestFreshCloneFirstPush(t *testing.T) {
	r := newRepo(t)
	c1, c2 := r.clone("c1"), r.clone("c2")
	git(t, c1, "switch", "--quiet", "-c", "cc1")
	r.commit(c1, "cc1.txt", "cc1\n")
	git(t, c2, "switch", "--quiet", "-c", "cc2")
	r.commit(c2, "cc2.txt", "cc2\n")
	r.attestedPush(c1, "cc1")

	// c2 has no local notes ref; its first note starts an unrelated history.
	if gitCode(c2, "rev-parse", "--verify", "--quiet", "refs/notes/checks") == 0 {
		t.Fatal("c2 already has a notes ref")
	}
	mustAttest(t, c2, "sign", "--rev", "cc2")
	if code := gitCode(c2, "push", "--quiet", "--no-verify", "origin", "refs/notes/checks"); code == 0 {
		t.Error("a plain notes push from a fresh clone was accepted; the merge step is untested")
	}
	mustAttest(t, c2, "push-notes")
	git(t, c2, "push", "--quiet", "--no-verify", "origin", "cc2")
	r.wantCI("cc1", exitOK)
	r.wantCI("cc2", exitOK)

	// A clone that has pushed before is rejected too once another clone pushed.
	git(t, c1, "switch", "--quiet", "-c", "cc3", "origin/main")
	r.commit(c1, "cc3.txt", "cc3\n")
	mustAttest(t, c1, "sign", "--rev", "cc3")
	if code := gitCode(c1, "push", "--quiet", "--no-verify", "origin", "refs/notes/checks"); code == 0 {
		t.Error("a plain non-fast-forward notes push was accepted")
	}
	r.attestedPush(c1, "cc3")
	r.wantCI("cc3", exitOK)
	r.wantCI("cc2", exitOK)
}

func TestSameTreeAttestedInTwoClones(t *testing.T) {
	r := newRepo(t)
	c1, c2 := r.clone("c1"), r.clone("c2")
	for _, c := range []struct{ dir, branch string }{{c1, "st1"}, {c2, "st2"}} {
		git(t, c.dir, "switch", "--quiet", "-c", c.branch)
		r.commit(c.dir, "same.txt", "same\n")
	}
	if tree(t, c1, "st1") != tree(t, c2, "st2") {
		t.Fatal("trees differ")
	}
	r.attestedPush(c1, "st1")
	mustAttest(t, c2, "sign", "--rev", "st2")
	mustAttest(t, c2, "push-notes")
	git(t, c2, "push", "--quiet", "--no-verify", "origin", "st2")
	r.wantCI("st2", exitOK)
	r.wantCI("st1", exitOK)
}

// Why push-notes merges with -s ours: union joins two notes into one blob.
func TestUnionMergeOfSameTreeIsInvalid(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	tr := tree(t, a, "HEAD")
	mustAttest(t, a, "sign")
	git(t, a, "update-ref", "refs/notes/one", "refs/notes/checks")
	git(t, a, "update-ref", "-d", "refs/notes/checks")
	mustAttest(t, a, "sign", "--checks", "lint,test,e2e")
	git(t, a, "notes", "--ref=checks", "merge", "--quiet", "-s", "union", "refs/notes/one")
	code, out := attest(t, a, "verify", "--tree", tr, "--allowed-signers", filepath.Join(a, ".attest/allowed_signers"))
	if code != exitInvalid || !strings.Contains(out, "exactly one signature block") {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
}

func TestNotesSurviveGC(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "switch", "--quiet", "-c", "f1")
	r.commit(a, "f1.txt", "f1\n")
	r.attestedPush(a, "f1")

	git(t, a, "switch", "--quiet", "-c", "gc1", "main")
	r.commit(a, "gc.txt", "gc\n")
	gt := tree(t, a, "HEAD")
	mustAttest(t, a, "sign")
	git(t, a, "switch", "--quiet", "main")
	git(t, a, "branch", "--quiet", "-D", "gc1")
	git(t, a, "reflog", "expire", "--expire=now", "--all")
	git(t, a, "gc", "--quiet", "--prune=now")
	if gitCode(a, "cat-file", "-e", gt) == 0 {
		t.Fatal("gc kept the unreachable tree")
	}
	if gitCode(a, "notes", "--ref=checks", "list", gt) != 0 {
		t.Error("gc dropped the note")
	}
	if !strings.Contains(git(t, a, "notes", "--ref=checks", "prune", "-n"), gt) {
		t.Error("notes prune -n would not drop the note; gc is what keeps it")
	}

	// The remote accepts a note for a tree it does not have, and keeps it.
	mustAttest(t, a, "push-notes")
	if gitCode(r.remote, "notes", "--ref=checks", "list", gt) != 0 {
		t.Error("remote cannot list the note")
	}
	git(t, r.remote, "fsck", "--no-progress")
	git(t, r.remote, "gc", "--quiet", "--prune=now")
	r.wantCI("f1", exitOK)
	if gitCode(r.remote, "notes", "--ref=checks", "list", gt) != 0 {
		t.Error("remote gc dropped the note")
	}
}

func TestShallowCloneReadsNotes(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	for i := range 3 {
		git(t, a, "switch", "--quiet", "-c", fmt.Sprintf("s%d", i), "main")
		r.commit(a, fmt.Sprintf("s%d.txt", i), "s\n")
		r.attestedPush(a, fmt.Sprintf("s%d", i))
	}
	d := t.TempDir()
	git(t, d, "init", "--quiet")
	git(t, d, "fetch", "--quiet", "--depth=1", r.remote, "+refs/notes/checks:refs/notes/checks")
	if n := git(t, d, "rev-list", "--count", "refs/notes/checks"); n != "1" {
		t.Errorf("depth-1 notes fetch has %s commits", n)
	}
	r.wantCI("s0", exitOK)
}

func TestVerifyErrors(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	mustAttest(t, a, "sign")
	comments := filepath.Join(r.root, "comments")
	write(t, r.root, "comments", "# nothing trusted yet\n\n")
	tests := []struct {
		name string
		args []string
		code int
		msg  string
	}{
		{"valid", []string{"verify"}, exitOK, "OK tree"},
		{"no allowed_signers on ref", []string{"verify", "--allowed-from", "main", "--allowed-path", "nope"}, exitError, "no nope at main"},
		{"comment-only allowed_signers", []string{"verify", "--allowed-signers", comments}, exitError, "no signers"},
		{"unknown ref", []string{"verify", "--rev", "nope"}, exitError, "cannot resolve tree"},
		{"bad tree", []string{"verify", "--tree", "abc"}, exitError, "full SHA"},
		{"missing check", []string{"verify", "--require-checks", "lint,e2e"}, exitInvalid, `"e2e" not attested`},
		{"module mismatch", []string{"verify", "--module", "other"}, exitInvalid, "expected other"},
		{"wrong namespace", []string{"verify", "--namespace", "git"}, exitInvalid, "signature check failed"},
		{"unknown flag", []string{"verify", "--nope"}, exitError, "not defined"},
		{"unknown command", []string{"nope"}, exitError, "unknown command"},
		{"no command", nil, exitError, "usage"},
		{"sign without key", []string{"sign", "--identity", "x"}, exitError, "no signing key"},
	}
	git(t, a, "config", "--unset", "attest.key")
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out := attest(t, a, tc.args...)
			lines := strings.Split(strings.TrimSpace(out), "\n")
			if code != tc.code || !strings.Contains(out, tc.msg) {
				t.Errorf("exit %d, want %d with %q\n%s", code, tc.code, tc.msg, out)
			}
			if tc.code != exitOK && tc.args != nil && tc.name != "unknown command" && tc.name != "unknown flag" && len(lines) != 1 {
				t.Errorf("want one line on stderr, got %d:\n%s", len(lines), out)
			}
		})
	}
}

func TestRunWithoutKeyLetsPushThrough(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "config", "--unset", "attest.key")
	r.commit(a, "x.txt", "x\n")
	code, out := attest(t, a, "run")
	if code != exitOK || !strings.Contains(out, "pushing without attestation") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if r.checkRuns() != 0 {
		t.Error("checks ran without a key")
	}
}

func TestSignFailureLetsPushThrough(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	git(t, a, "config", "attest.key", filepath.Join(r.root, "no-such-key"))
	r.commit(a, "x.txt", "x\n")
	code, out := attest(t, a, "run")
	if code != exitOK || !strings.Contains(out, "WARNING") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if gitCode(a, "notes", "--ref=checks", "list", tree(t, a, "HEAD")) == 0 {
		t.Error("note written although signing failed")
	}
}

func TestAgentSigning(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("no ssh-agent")
	}
	// A private agent on a short socket path, holding only the throwaway key.
	sockDir, err := os.MkdirTemp("/tmp", "ag") //nolint:usetesting // unix socket paths must be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "s")
	agent := exec.Command("ssh-agent", "-D", "-a", sock)
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = agent.Process.Kill(); _ = agent.Wait() })
	t.Setenv("SSH_AUTH_SOCK", sock)
	for i := 0; ; i++ {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		if i > 100 {
			t.Fatal("agent socket did not appear")
		}
		run(t, "", "sleep", "0.05")
	}
	run(t, "", "ssh-add", "-q", shared.devKey)

	r := newRepo(t)
	a := r.clone("a")
	pubOnly := filepath.Join(r.root, "dev.pub")
	write(t, r.root, "dev.pub", pub(t, shared.devKey)+"\n")
	git(t, a, "config", "attest.key", pubOnly)
	git(t, a, "switch", "--quiet", "-c", "ag")
	r.commit(a, "ag.txt", "ag\n")
	r.attestedPush(a, "ag")
	r.wantCI("ag", exitOK)
}

func TestInit(t *testing.T) {
	r := newRepo(t)
	a := r.clone("a")
	out := mustAttest(t, a, "init")
	for _, want := range []string{
		"ssh-keygen -t ed25519",
		"ssh-add --apple-use-keychain ~/.ssh/attest_ed25519",
		"git config attest.key ~/.ssh/attest_ed25519.pub",
		"git config attest.identity dev",
		`dev namespaces="app-base-checks" ` + pub(t, shared.devKey),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("init output lacks %q:\n%s", want, out)
		}
	}
	if git(t, a, "status", "--porcelain") != "" {
		t.Error("init without --write changed the working tree")
	}

	git(t, a, "config", "attest.identity", "laptop")
	for range 2 {
		mustAttest(t, a, "init", "--write")
	}
	b, err := os.ReadFile(filepath.Join(a, ".attest/allowed_signers"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "laptop namespaces="); n != 1 {
		t.Errorf("allowed_signers lists the key %d times:\n%s", n, b)
	}
	git(t, a, "commit", "--quiet", "-am", "trust laptop")
	git(t, a, "push", "--quiet", "--no-verify", "origin", "main")
	r.commit(a, "y.txt", "y\n")
	r.attestedPush(a, "main")
	r.wantCI("main", exitOK)
}
