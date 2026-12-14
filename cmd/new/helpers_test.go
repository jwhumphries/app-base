package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "new-test-home-")
	if err != nil {
		panic(err)
	}
	cfg := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[user]\n\tname = Test\n\temail = test@example.com\n[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n"), 0o600); err != nil {
		panic(err)
	}
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY"} {
		_ = os.Unsetenv(k)
	}
	_ = os.Setenv("GIT_CONFIG_GLOBAL", cfg)
	_ = os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git(dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustContain(t *testing.T, name, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("%s does not contain %q:\n%s", name, w, got)
		}
	}
}

func mustNotContain(t *testing.T, name, got string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(got, b) {
			t.Errorf("%s contains %q:\n%s", name, b, got)
		}
	}
}

const testPinSHA = "0123456789abcdef0123456789abcdef01234567"

var fixtureFiles = map[string]string{
	"go.mod":                         "module github.com/jwhumphries/app-base\n\ngo 1.27.5\n",
	"spa/go.mod":                     "module github.com/jwhumphries/app-base/spa\n\ngo 1.27.5\n",
	"templ/go.mod":                   "module github.com/jwhumphries/app-base/templ\n\ngo 1.27.5\n",
	"spa/.gitattributes":             "internal/app-base-only.txt export-ignore\n",
	"spa/.gitignore":                 "/bin/\n",
	"spa/internal/app-base-only.txt": "only in app-base\n",
	"spa/cmd/blank-slate/main.go": `// Command blank-slate runs the Blank Slate server.
package main

import "github.com/jwhumphries/app-base/spa/internal/config"

const (
	name = "blank-slate" // kebab
	x    = 1             // aligned
)

func main() { _ = config.EnvPrefix + name }
`,
	"spa/internal/config/config.go": "package config\n\n// EnvPrefix is BLANK_SLATE.\nconst EnvPrefix = \"BLANK_SLATE\"\n\nconst db = \"/data/blank_slate.db\"\n",
	"spa/internal/names.txt":        "BlankSlate blankslate\n",
	"spa/dagger.json": `{
  "name": "blank-slate",
  "engineVersion": "v0.21.12",
  "toolchains": [
    {
      "name": "app-base",
      "source": "../dagger",
      "customizations": [
        {"argument": "source", "defaultPath": "/spa"},
        {"argument": "appName", "default": "blank-slate"}
      ]
    }
  ]
}
`,
	"spa/.github/workflows/ci.yml": "jobs:\n  checks:\n    uses: jwhumphries/app-base/.github/workflows/checks.yml@" + testPinSHA + " # v0.0.9\n",
	"spa/.golangci.yml":            "formatters:\n  settings:\n    goimports:\n      local-prefixes:\n        - github.com/jwhumphries\n",
	"spa/Taskfile.yml":             "vars:\n  APP: blank-slate\n  IMAGE: ghcr.io/jwhumphries/blank-slate\n  CHART: oci://ghcr.io/jwhumphries/charts/blank-slate\n",
	"spa/fly.toml":                 "app = \"blank-slate\"\n[env]\n  BLANK_SLATE_DB_PATH = \"/data/blank_slate.db\"\n[[mounts]]\n  source = \"blank_slate_data\"\n",
	"spa/chart/Chart.yaml":         "name: blank-slate\ndescription: Blank Slate, an app\nhome: https://github.com/jwhumphries/blank-slate\n",
	"spa/chart/values.yaml":        "image:\n  repository: ghcr.io/jwhumphries/blank-slate\n",
	"spa/frontend/package.json":    "{\n  \"name\": \"blank-slate\"\n}\n",
	"spa/docker-compose.yml":       "name: blank-slate\nx-dev-image: &dev-image ghcr.io/jwhumphries/app-base-dev:latest\n",
	"spa/README.md":                "# Blank Slate\n\nFrom the app-base `spa/` template.\n",
	"spa/AGENTS.md":                "# Blank Slate\n\nSee https://github.com/jwhumphries/app-base/tree/main/docs.\n",
	"spa/.githooks/pre-push":       "#!/bin/sh\nexit 0\n",
	"spa/frontend/public/logo.bin": "\x00\x01binary\x00",
	"templ/README.md":              "# Blank Slate\n",
}

// fixtureRepo builds a small app-base: v0.1.0 and attest/v0.1.0 on the
// first commit, then one untagged commit.
func fixtureRepo(t *testing.T) (dir, tagged, head string) {
	t.Helper()
	dir = t.TempDir()
	for name, body := range fixtureFiles {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(body, "#!") {
			mode = 0o755
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("AGENTS.md", filepath.Join(dir, "spa", "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "init", "--quiet")
	mustGit(t, dir, "add", "-A")
	mustGit(t, dir, "commit", "--quiet", "-m", "one")
	mustGit(t, dir, "tag", "-a", "v0.1.0", "-m", "v0.1.0")
	mustGit(t, dir, "tag", "attest/v0.1.0")
	tagged = mustGit(t, dir, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(dir, "spa", "internal", "later.txt"), []byte("Blank Slate later\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "add", "-A")
	mustGit(t, dir, "commit", "--quiet", "-m", "two")
	head = mustGit(t, dir, "rev-parse", "HEAD")
	return dir, tagged, head
}

func goTool(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
	return string(out)
}
