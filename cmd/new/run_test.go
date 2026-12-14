package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func runNew(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := run(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

func TestRunFixture(t *testing.T) {
	repo, tagged, head := fixtureRepo(t)
	dest := filepath.Join(t.TempDir(), "my-app")
	out, stderr, err := runNew(t, "--from", repo, "--flavor", "spa", "--name", "my-app", "--module", "github.com/acme/my-app",
		"--dir", dest, "--holder", "Jane Doe", "--year", "2031", "--offline", "--commit")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "stdout", out, "pinned to v0.1.0", "gh repo create acme/my-app", "fly volumes create my_app_data", "task setup", "go tool attest init")
	mustNotContain(t, "stdout", out, "git add -A")
	mustContain(t, "stderr", stderr, "template copied from HEAD", "pins app-base v0.1.0")

	f := func(name string) string { return readFile(t, filepath.Join(dest, name)) }
	mustContain(t, "main.go", f("cmd/my-app/main.go"), "// Command my-app runs the My App server.", `"github.com/acme/my-app/internal/config"`,
		"name = \"my-app\" // kebab\n\tx    = 1        // aligned")
	mustContain(t, "config.go", f("internal/config/config.go"), `EnvPrefix = "MY_APP"`, `"/data/my_app.db"`)
	mustContain(t, "names.txt", f("internal/names.txt"), "MyApp myapp")
	mustContain(t, "later.txt", f("internal/later.txt"), "My App later")
	mustContain(t, "go.mod", f("go.mod"), "module github.com/acme/my-app\n", "require github.com/jwhumphries/app-base/attest v0.1.0\n", "tool github.com/jwhumphries/app-base/attest\n")
	mustContain(t, "dagger.json", f("dagger.json"), `"name": "my-app"`, `"source": "github.com/jwhumphries/app-base/dagger@v0.1.0"`, `"pin": "`+tagged+`"`, `{"argument": "appName", "default": "my-app"}`)
	mustContain(t, "ci.yml", f(".github/workflows/ci.yml"), "checks.yml@"+tagged+" # v0.1.0")
	mustContain(t, ".golangci.yml", f(".golangci.yml"), "- github.com/acme\n")
	mustContain(t, "Taskfile.yml", f("Taskfile.yml"), "APP: my-app", "IMAGE: ghcr.io/acme/my-app", "CHART: oci://ghcr.io/acme/charts/my-app")
	mustContain(t, "fly.toml", f("fly.toml"), `app = "my-app"`, `MY_APP_DB_PATH = "/data/my_app.db"`, `source = "my_app_data"`)
	mustContain(t, "Chart.yaml", f("chart/Chart.yaml"), "name: my-app", "description: My App,", "home: https://github.com/acme/my-app")
	mustContain(t, "values.yaml", f("chart/values.yaml"), "repository: ghcr.io/acme/my-app")
	mustContain(t, "package.json", f("frontend/package.json"), `"name": "my-app"`)
	mustContain(t, "docker-compose.yml", f("docker-compose.yml"), "name: my-app", "ghcr.io/jwhumphries/app-base-dev:latest")
	mustContain(t, "README.md", f("README.md"), "# My App", "## License\n\nCopyright (C) 2031 Jane Doe.")
	mustContain(t, "LICENSE", f("LICENSE"), "GNU AFFERO GENERAL PUBLIC LICENSE")
	mustContain(t, "AGENTS.md", f("AGENTS.md"), "https://github.com/jwhumphries/app-base/tree/main/docs")

	if fi, err := os.Stat(filepath.Join(dest, ".githooks/pre-push")); err != nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("pre-push mode: %v %v", fi.Mode(), err)
	}
	if fi, _ := os.Stat(filepath.Join(dest, "go.mod")); fi.Mode().Perm() != 0o644 {
		t.Errorf("go.mod mode %v", fi.Mode())
	}
	if target, err := os.Readlink(filepath.Join(dest, "CLAUDE.md")); err != nil || target != "AGENTS.md" {
		t.Errorf("CLAUDE.md symlink: %q %v", target, err)
	}
	if got := f("frontend/public/logo.bin"); got != "\x00\x01binary\x00" {
		t.Errorf("binary changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "internal/app-base-only.txt")); !os.IsNotExist(err) {
		t.Errorf("export-ignore file copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "cmd/blank-slate")); !os.IsNotExist(err) {
		t.Error("cmd/blank-slate exists")
	}

	if got := mustGit(t, dest, "branch", "--show-current"); got != "main" {
		t.Errorf("branch %q", got)
	}
	mustContain(t, "log", mustGit(t, dest, "log", "--format=%s"), "Scaffold my-app from app-base v0.1.0 (spa)")
	if st := mustGit(t, dest, "status", "--porcelain"); st != "" {
		t.Errorf("uncommitted files after --commit:\n%s", st)
	}
	_ = head
}

func TestRunNoCommitLicenseNone(t *testing.T) {
	repo, _, head := fixtureRepo(t)
	dest := filepath.Join(t.TempDir(), "app")
	out, _, err := runNew(t, "--from", repo, "--ref", "v0.1.0", "--pin", head, "--flavor", "spa", "--name", "notes",
		"--module", "example.com/team/notes", "--owner", "acme", "--dir", dest, "--license", "none", "--offline")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "stdout", out, "git add -A", "pinned to "+head)
	if _, err := os.Stat(filepath.Join(dest, "LICENSE")); !os.IsNotExist(err) {
		t.Error("LICENSE written for --license none")
	}
	mustNotContain(t, "README.md", readFile(t, filepath.Join(dest, "README.md")), "## License")
	mustContain(t, "go.mod", readFile(t, filepath.Join(dest, "go.mod")), "attest v0.1.1-0.")
	mustContain(t, "Chart.yaml", readFile(t, filepath.Join(dest, "chart/Chart.yaml")), "home: https://github.com/acme/notes")
	mustContain(t, ".golangci.yml", readFile(t, filepath.Join(dest, ".golangci.yml")), "- example.com/team/notes")
	if _, err := os.Stat(filepath.Join(dest, "internal/later.txt")); !os.IsNotExist(err) {
		t.Error("--ref v0.1.0 copied a later file")
	}
	if _, err := git(dest, "rev-parse", "HEAD"); err == nil {
		t.Error("a commit was made without --commit")
	}
}

func TestRunRemote(t *testing.T) {
	repo, tagged, _ := fixtureRepo(t)
	t.Chdir(t.TempDir())
	dest := filepath.Join(t.TempDir(), "my-app")
	_, _, err := runNew(t, "--repo", "file://"+repo, "--ref", "v0.1.0", "--flavor", "spa", "--name", "my-app",
		"--module", "github.com/acme/my-app", "--dir", dest, "--holder", "Jane", "--offline")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "dagger.json", readFile(t, filepath.Join(dest, "dagger.json")), "dagger@v0.1.0", tagged)
	mustContain(t, "go.mod", readFile(t, filepath.Join(dest, "go.mod")), "attest v0.1.0")

	_, _, err = runNew(t, "--repo", "file://"+repo, "--flavor", "spa", "--name", "my-app", "--module", "github.com/acme/my-app",
		"--dir", filepath.Join(t.TempDir(), "x"), "--holder", "Jane")
	if err == nil || !strings.Contains(err.Error(), "not in an app-base checkout") {
		t.Errorf("remote without a version: %v", err)
	}
	_, _, err = runNew(t, "--repo", "file://"+repo, "--ref", "main", "--flavor", "spa", "--name", "my-app", "--module", "github.com/acme/my-app",
		"--dir", filepath.Join(t.TempDir(), "x"), "--holder", "Jane")
	if err == nil || !strings.Contains(err.Error(), "vX.Y.Z tag or a full commit SHA") {
		t.Errorf("remote with a branch ref: %v", err)
	}
}

func TestRunRefusesNonEmptyDir(t *testing.T) {
	repo, _, _ := fixtureRepo(t)
	dest := t.TempDir()
	keep := filepath.Join(dest, "keep.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := runNew(t, "--from", repo, "--flavor", "spa", "--name", "my-app", "--module", "github.com/acme/my-app", "--dir", dest, "--holder", "J", "--offline")
	if err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("existing file touched: %v", err)
	}
}

func TestRunSelfCheckFailsAndCleansUp(t *testing.T) {
	repo, _, _ := fixtureRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "spa", "internal", "odd.txt"), []byte("ok\nBlank-Slate\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "add", "-A")
	mustGit(t, repo, "commit", "--quiet", "-m", "odd")
	parent := t.TempDir()
	dest := filepath.Join(parent, "my-app")
	_, _, err := runNew(t, "--from", repo, "--flavor", "spa", "--name", "my-app", "--module", "github.com/acme/my-app", "--dir", dest, "--holder", "J", "--offline")
	if err == nil || !strings.Contains(err.Error(), "internal/odd.txt:2: Blank-Slate") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("failed scaffold left %s behind", dest)
	}

	empty := t.TempDir()
	_, _, _ = runNew(t, "--from", repo, "--flavor", "spa", "--name", "my-app", "--module", "github.com/acme/my-app", "--dir", empty, "--holder", "J", "--offline")
	if entries, _ := os.ReadDir(empty); len(entries) != 0 {
		t.Errorf("failed scaffold left files in an existing empty dir: %v", entries)
	}
}

func TestRunFlagErrors(t *testing.T) {
	repo, _, _ := fixtureRepo(t)
	tests := []struct {
		args []string
		want string
	}{
		{nil, "missing --flavor, --name, --module, --dir"},
		{[]string{"--flavor", "spa", "--name", "a", "--module", "github.com/a/a", "--dir", "x", "extra"}, "unexpected arguments"},
		{[]string{"--from", repo, "--flavor", "spa", "--name", "a", "--module", "github.com/a/a", "--dir", "x", "--license", "gpl", "--holder", "J"}, "license"},
		{[]string{"--from", repo, "--flavor", "templ", "--name", "a", "--module", "github.com/a/a", "--dir", filepath.Join(t.TempDir(), "x"), "--license", "none", "--offline"}, "dagger.json"},
	}
	for _, tt := range tests {
		if _, _, err := runNew(t, tt.args...); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("run(%q) = %v; want %q", tt.args, err, tt.want)
		}
	}
}

// TestFlavors scaffolds both real templates from this checkout, including
// uncommitted edits. APPBASE_NEW_E2E=1 also runs go get, go generate,
// go build and go vet in the new apps, which needs the network.
func TestFlavors(t *testing.T) {
	root := checkoutRoot(".")
	if root == "" {
		t.Skip("not in an app-base checkout")
	}
	ref, err := git(root, "stash", "create")
	if err != nil || ref == "" {
		ref = mustGit(t, root, "rev-parse", "HEAD")
	}
	online := os.Getenv("APPBASE_NEW_E2E") == "1"
	pinArgs := []string{"--pin", mustGit(t, root, "rev-parse", "HEAD"), "--offline"}
	if online {
		pinArgs = []string{"--pin", envOr("APPBASE_NEW_E2E_PIN", "v0.2.0")}
	}
	for _, flavor := range flavors {
		t.Run(flavor, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "my-app")
			args := append([]string{"--from", root, "--ref", ref, "--flavor", flavor, "--name", "my-app",
				"--module", "github.com/acme/my-app", "--dir", dest, "--holder", "Jane Doe"}, pinArgs...)
			if _, _, err := runNew(t, args...); err != nil {
				t.Fatal(err)
			}
			checkFlavorOutput(t, root, ref, flavor, dest)
			if !online {
				return
			}
			goTool(t, dest, "tool", "-n", "attest")
			if flavor == "templ" {
				goTool(t, dest, "generate", "./...")
			}
			goTool(t, dest, "build", "./...")
			goTool(t, dest, "vet", "./...")
		})
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func checkFlavorOutput(t *testing.T, root, ref, flavor, dest string) {
	t.Helper()
	s, _ := newSpec(flavor, "my-app", "github.com/acme/my-app", "")
	want := map[string]string{}
	for _, line := range strings.Split(mustGit(t, root, "ls-tree", "-r", ref, flavor+"/"), "\n") {
		meta, path, _ := strings.Cut(line, "\t")
		want[apply(s.rules(), strings.TrimPrefix(path, flavor+"/"))] = strings.Fields(meta)[0]
	}
	want["LICENSE"] = "100644"
	got := map[string]string{}
	err := filepath.WalkDir(dest, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.Name() == ".git" {
				return filepath.SkipDir
			}
			return err
		}
		rel, _ := filepath.Rel(dest, p)
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			got[rel] = "120000"
		case fi.Mode().Perm()&0o111 != 0:
			got[rel] = "100755"
		default:
			got[rel] = "100644"
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for p, m := range want {
		if got[p] != m {
			t.Errorf("%s: mode %q; want %q", p, got[p], m)
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok && p != "go.sum" {
			t.Errorf("unexpected file %s", p)
		}
	}

	f := func(name string) string { return readFile(t, filepath.Join(dest, name)) }
	mustContain(t, "go.mod", f("go.mod"), "module github.com/acme/my-app\n")
	if !regexp.MustCompile(`(?m)^(tool |\t)github\.com/jwhumphries/app-base/attest$`).MatchString(f("go.mod")) {
		t.Errorf("go.mod has no attest tool directive:\n%s", f("go.mod"))
	}
	var dj struct {
		Name       string `json:"name"`
		Toolchains []struct {
			Name, Source, Pin string
			Customizations    []map[string]string
		} `json:"toolchains"`
	}
	if err := json.Unmarshal([]byte(f("dagger.json")), &dj); err != nil {
		t.Fatal(err)
	}
	tc := dj.Toolchains[0]
	if dj.Name != "my-app" || tc.Name != "app-base" || !strings.HasPrefix(tc.Source, "github.com/jwhumphries/app-base/dagger@") || len(tc.Pin) != 40 {
		t.Errorf("dagger.json: %+v", dj)
	}
	for _, c := range tc.Customizations {
		if c["argument"] == "source" {
			t.Errorf("dagger.json keeps the source customization: %v", c)
		}
		if c["argument"] == "appName" && c["default"] != "my-app" {
			t.Errorf("appName = %q", c["default"])
		}
	}
	for _, w := range []string{"ci.yml", "release.yml"} {
		mustContain(t, w, f(".github/workflows/"+w), "@"+tc.Pin+" # ")
	}
	mustContain(t, "fly.toml", f("fly.toml"), `app = "my-app"`, `source = "my_app_data"`, "MY_APP_")
	mustContain(t, "Chart.yaml", f("chart/Chart.yaml"), "name: my-app", "https://github.com/acme/my-app")
	mustContain(t, "values.yaml", f("chart/values.yaml"), "repository: ghcr.io/acme/my-app", `"/usr/local/bin/my-app"`)
	mustContain(t, "Taskfile.yml", f("Taskfile.yml"), "APP: my-app", "IMAGE: ghcr.io/acme/my-app", "oci://ghcr.io/acme/charts/my-app")
	mustContain(t, "package.json", f("frontend/package.json"), `"name": "my-app"`)
	mustContain(t, "docker-compose.yml", f("docker-compose.yml"), "name: my-app", "MY_APP_DB_PATH: /data/my_app.db")
	mustContain(t, "config.go", f("internal/config/config.go"), `EnvPrefix = "MY_APP"`)
	if err := selfCheck(dest, s); err != nil {
		t.Error(err)
	}
}
