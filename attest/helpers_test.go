package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Shared by every test: throwaway keys and the built binary used by the hook.
type suite struct {
	dir     string
	bin     string
	devKey  string
	evilKey string
}

var shared suite

func TestMain(m *testing.M) {
	os.Exit(testMain(m)) //nolint:forbidigo // TestMain owns the exit code
}

func testMain(m *testing.M) int {
	for _, tool := range []string{"git", "ssh-keygen"} {
		if _, err := exec.LookPath(tool); err != nil {
			fmt.Fprintf(os.Stderr, "attest tests need %s: %v\n", tool, err)
			return 1
		}
	}
	dir, err := os.MkdirTemp("", "attest-test-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	// Never touch the user's git config, ssh-agent or home directory.
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL":   "/dev/null",
		"GIT_CONFIG_NOSYSTEM": "1",
		"HOME":                dir,
		"GIT_AUTHOR_NAME":     "Test Dev",
		"GIT_AUTHOR_EMAIL":    "dev@example.com",
		"GIT_COMMITTER_NAME":  "Test Dev",
		"GIT_COMMITTER_EMAIL": "dev@example.com",
		"GIT_TERMINAL_PROMPT": "0",
		"LC_ALL":              "C",
	} {
		_ = os.Setenv(k, v)
	}
	for _, k := range []string{"SSH_AUTH_SOCK", "SSH_AGENT_PID", "GIT_DIR", "GIT_WORK_TREE", "ATTEST_KEY", "ATTEST_IDENTITY", "ATTEST_INNER_PUSH"} {
		_ = os.Unsetenv(k)
	}

	shared = suite{
		dir:     dir,
		bin:     filepath.Join(dir, "bin", "attest"),
		devKey:  filepath.Join(dir, "keys", "dev"),
		evilKey: filepath.Join(dir, "keys", "attacker"),
	}
	steps := [][]string{
		{"go", "build", "-o", shared.bin, "."},
		{"mkdir", "-p", filepath.Join(dir, "keys")},
		{"ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "dev", "-f", shared.devKey},
		{"ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "attacker", "-f", shared.evilKey},
	}
	for _, s := range steps {
		if out, err := exec.Command(s[0], s[1:]...).CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "%v: %v\n%s", s, err, out)
			return 1
		}
	}
	return m.Run()
}

func run(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s in %s: %v\n%s", name, strings.Join(args, " "), dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return run(t, dir, "git", args...)
}

func gitCode(dir string, args ...string) int {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok { //nolint:errorlint // exec returns *ExitError directly
			return ee.ExitCode()
		}
		return -1
	}
	return 0
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pub(t *testing.T, key string) string {
	t.Helper()
	b, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func signerLine(t *testing.T, id, key string) string {
	t.Helper()
	return fmt.Sprintf("%s namespaces=\"app-base-checks\" %s\n", id, pub(t, key))
}

const checkScript = "#!/bin/sh\nif [ -f FAIL ]; then echo 'lint: FAIL file present'; exit 1; fi\necho 'lint ok; test ok'\n"

const daggerJSONFixture = `{
  "name": "app",
  "engineVersion": "v1.0.0",
  "toolchains": [{"name": "app-base", "source": "github.com/jwhumphries/app-base/dagger@v0.1.0"}]
}
`

const daggerTOMLFixture = `[modules.other]
source = "github.com/x/y@v1"

[modules.app-base]
source = "github.com/jwhumphries/app-base/dagger@918ac6b9063f8ac62b4757e85ceba385f6ee8c05" # v0.5.1
legacy-default-path = true

[modules.app-base.settings]
source = "/spa"
appName = "app"
`

// repo is a bare "remote" plus clones of it.
type repo struct {
	t      *testing.T
	root   string
	remote string
	runs   string // every check run appends a line here
}

// newRepo pushes main with check.sh, dagger.json and allowed_signers
// trusting the dev key.
func newRepo(t *testing.T) *repo {
	t.Helper()
	root := t.TempDir()
	r := &repo{t: t, root: root, remote: filepath.Join(root, "remote.git"), runs: filepath.Join(root, "check-runs")}
	git(t, root, "init", "--quiet", "--bare", "--initial-branch=main", r.remote)
	a := r.clone("seed")
	write(t, a, ".attest/allowed_signers", "# trusted keys\n"+signerLine(t, "dev", shared.devKey))
	write(t, a, "check.sh", checkScript)
	write(t, a, "dagger.json", daggerJSONFixture)
	r.commit(a, "README.md", "app\n")
	git(t, a, "push", "--quiet", "--no-verify", "origin", "main")
	return r
}

// clone makes a working clone configured to sign with the dev key.
func (r *repo) clone(name string) string {
	r.t.Helper()
	dir := filepath.Join(r.root, name)
	git(r.t, r.root, "clone", "--quiet", r.remote, dir)
	git(r.t, dir, "checkout", "--quiet", "-B", "main")
	for k, v := range map[string]string{
		"attest.key":      shared.devKey,
		"attest.identity": "dev",
		"attest.checkCmd": "sh ./check.sh && echo run >> " + r.runs,
		"attest.bin":      shared.bin,
	} {
		git(r.t, dir, "config", k, v)
	}
	return dir
}

func (r *repo) commit(dir, file, content string) string {
	r.t.Helper()
	write(r.t, dir, file, content)
	git(r.t, dir, "add", "-A")
	git(r.t, dir, "commit", "--quiet", "-m", file)
	return git(r.t, dir, "rev-parse", "HEAD")
}

func (r *repo) checkRuns() int {
	b, err := os.ReadFile(r.runs)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		r.t.Fatal(err)
	}
	return bytes.Count(b, []byte("\n"))
}

// attest runs the tool in-process in dir and returns its exit code and stderr.
func attest(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	a := &app{
		ctx:    t.Context(),
		dir:    dir,
		getenv: func(string) string { return "" },
		stdout: &out,
		stderr: &errb,
		now:    time.Now,
	}
	code := a.main(args)
	return code, out.String() + errb.String()
}

func mustAttest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	code, out := attest(t, dir, args...)
	if code != 0 {
		t.Fatalf("attest %s: exit %d\n%s", strings.Join(args, " "), code, out)
	}
	return out
}

// ciVerify does what CI does: a depth-1 fetch of ref, of main and of the
// notes, then verifies the checked out tree against main's allowed_signers.
func (r *repo) ciVerify(ref string) (int, string) {
	r.t.Helper()
	dir := r.t.TempDir()
	git(r.t, dir, "init", "--quiet")
	git(r.t, dir, "remote", "add", "origin", r.remote)
	git(r.t, dir, "fetch", "--quiet", "--depth=1", "--no-tags", "origin", ref)
	git(r.t, dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
	git(r.t, dir, "fetch", "--quiet", "--depth=1", "--no-tags", "origin", "+refs/heads/main:refs/remotes/origin/main")
	_ = gitCode(dir, "fetch", "--quiet", "--depth=1", "--no-tags", "origin", "+refs/notes/checks:refs/notes/checks")
	return attest(r.t, dir, "verify", "--rev", "HEAD", "--allowed-from", "origin/main", "--require-checks", "lint,test")
}

func (r *repo) wantCI(ref string, want int) {
	r.t.Helper()
	if got, out := r.ciVerify(ref); got != want {
		r.t.Errorf("ci verify %s: exit %d, want %d\n%s", ref, got, want, out)
	}
}

func (r *repo) remoteNotes() string {
	r.t.Helper()
	cmd := exec.Command("git", "ls-remote", r.remote, "refs/notes/checks")
	out, err := cmd.Output()
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// putNote stores exact bytes as the note on tree and pushes the notes ref.
func putNote(t *testing.T, dir, tree string, note []byte) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "note")
	if err := os.WriteFile(f, note, 0o644); err != nil {
		t.Fatal(err)
	}
	blob := git(t, dir, "hash-object", "-w", f)
	git(t, dir, "notes", "--ref=checks", "add", "-f", "-C", blob, tree)
	git(t, dir, "push", "--quiet", "--no-verify", "origin", "refs/notes/checks")
}

func tree(t *testing.T, dir, rev string) string {
	t.Helper()
	return git(t, dir, "rev-parse", rev+"^{tree}")
}
