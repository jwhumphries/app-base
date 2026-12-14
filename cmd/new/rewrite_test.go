package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewForms(t *testing.T) {
	tests := []struct {
		in   string
		want forms
	}{
		{"my-app", forms{"my-app", "my_app", "MY_APP", "My App", "MyApp", "myapp"}},
		{"notes", forms{"notes", "notes", "NOTES", "Notes", "Notes", "notes"}},
		{"read-will-be2", forms{"read-will-be2", "read_will_be2", "READ_WILL_BE2", "Read Will Be2", "ReadWillBe2", "readwillbe2"}},
	}
	for _, tt := range tests {
		got, err := newForms(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("newForms(%q) = %+v, %v; want %+v", tt.in, got, err, tt.want)
		}
	}
}

func TestNewSpecRejects(t *testing.T) {
	tests := []struct{ flavor, name, module, owner, want string }{
		{"vue", "my-app", "github.com/a/my-app", "", "flavor"},
		{"spa", "My-App", "github.com/a/my-app", "", "kebab-case"},
		{"spa", "my--app", "github.com/a/my-app", "", "kebab-case"},
		{"spa", "1app", "github.com/a/my-app", "", "kebab-case"},
		{"spa", "my-app-", "github.com/a/my-app", "", "kebab-case"},
		{"spa", strings.Repeat("a", 31), "github.com/a/x", "", "kebab-case"},
		{"spa", "blank-slate", "github.com/a/x", "", "reserved"},
		{"spa", "my-blank-slate", "github.com/a/x", "", "reserved"},
		{"spa", "app-base", "github.com/a/x", "", "reserved"},
		{"spa", "my-app", "my-app", "", "not a module path"},
		{"spa", "my-app", "github.com/a b/my-app", "", "not a module path"},
		{"spa", "my-app", "github.com/a", "", "github.com/<owner>/<repo>"},
		{"spa", "my-app", "github.com/jwhumphries/app-base/spa", "", "reserved"},
		{"spa", "my-app", "github.com/a/blank-slate", "", "reserved"},
		{"spa", "my-app", "example.com/my-app", "", "--owner is required"},
		{"spa", "my-app", "github.com/a/my-app", "bad_owner", "owner"},
	}
	for _, tt := range tests {
		_, err := newSpec(tt.flavor, tt.name, tt.module, tt.owner)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("newSpec(%q, %q, %q, %q) = %v; want error containing %q", tt.flavor, tt.name, tt.module, tt.owner, err, tt.want)
		}
	}
}

func TestNewSpecOwnerAndRepo(t *testing.T) {
	tests := []struct{ module, owner, wantOwner, wantRepo string }{
		{"github.com/acme/my-app", "", "acme", "github.com/acme/my-app"},
		{"github.com/acme/monorepo/apps/my-app", "", "acme", "github.com/acme/monorepo"},
		{"github.com/acme/my-app", "Other", "Other", "github.com/acme/my-app"},
		{"example.com/x/my-app", "acme", "acme", "github.com/acme/my-app"},
	}
	for _, tt := range tests {
		s, err := newSpec("spa", "my-app", tt.module, tt.owner)
		if err != nil || s.Owner != tt.wantOwner || s.Repo != tt.wantRepo {
			t.Errorf("newSpec(%q, owner %q) = owner %q repo %q, %v; want %q %q", tt.module, tt.owner, s.Owner, s.Repo, err, tt.wantOwner, tt.wantRepo)
		}
	}
}

func TestPlaceholderFormsDisjoint(t *testing.T) {
	f, _ := newForms(placeholder)
	all := []string{f.Kebab, f.Snake, f.Upper, f.Title, f.Camel, f.Flat}
	for i, a := range all {
		if !leftoverRE.MatchString(a) {
			t.Errorf("self-check pattern misses %q", a)
		}
		for j, b := range all {
			if i != j && strings.Contains(a, b) {
				t.Errorf("form %q contains form %q", a, b)
			}
		}
	}
}

func TestRules(t *testing.T) {
	s, err := newSpec("templ", "my-app", "github.com/acme/my-app", "")
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]string{
		`import "github.com/jwhumphries/app-base/templ/internal/views"`: `import "github.com/acme/my-app/internal/views"`,
		"-X github.com/jwhumphries/app-base/templ/version.Version":      "-X github.com/acme/my-app/version.Version",
		"CHART: oci://ghcr.io/jwhumphries/charts/blank-slate":           "CHART: oci://ghcr.io/acme/charts/my-app",
		"repository: ghcr.io/jwhumphries/blank-slate":                   "repository: ghcr.io/acme/my-app",
		"home: https://github.com/jwhumphries/blank-slate":              "home: https://github.com/acme/my-app",
		`const EnvPrefix = "BLANK_SLATE"`:                               `const EnvPrefix = "MY_APP"`,
		`source = "blank_slate_data"`:                                   `source = "my_app_data"`,
		"<title>Notes · Blank Slate</title>":                            "<title>Notes · My App</title>",
		"BlankSlate blankslate":                                         "MyApp myapp",
		`"name": "blank-slate"`:                                         `"name": "my-app"`,
		"cmd/blank-slate/main.go":                                       "cmd/my-app/main.go",
		"ghcr.io/jwhumphries/app-base-dev:latest":                       "ghcr.io/jwhumphries/app-base-dev:latest",
		"uses: jwhumphries/app-base/.github/workflows/checks.yml@x":     "uses: jwhumphries/app-base/.github/workflows/checks.yml@x",
		`"extends": ["github>jwhumphries/renovate-config"]`:             `"extends": ["github>jwhumphries/renovate-config"]`,
		"dagger call app-base lint-go":                                  "dagger call app-base lint-go",
		`namespaces="app-base-checks"`:                                  `namespaces="app-base-checks"`,
	}
	for in, want := range tests {
		if got := apply(s.rules(), in); got != want {
			t.Errorf("apply(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestRulesUppercaseImageOwner(t *testing.T) {
	s, err := newSpec("spa", "my-app", "github.com/AcMe/my-app", "")
	if err != nil {
		t.Fatal(err)
	}
	got := apply(s.rules(), "ghcr.io/jwhumphries/blank-slate oci://ghcr.io/jwhumphries/charts/blank-slate github.com/jwhumphries/blank-slate")
	if want := "ghcr.io/acme/my-app oci://ghcr.io/acme/charts/my-app github.com/AcMe/my-app"; got != want {
		t.Errorf("got %q; want %q", got, want)
	}
}

var testPin = pin{Label: "v1.2.3", Commit: testPinSHA, GoVersion: "v1.2.3"}

func TestDaggerJSONFlavors(t *testing.T) {
	for _, flavor := range flavors {
		in, err := os.ReadFile(filepath.Join("..", "..", flavor, "dagger.json"))
		if err != nil {
			t.Fatal(err)
		}
		out, err := daggerJSON(in, testPin)
		if err != nil {
			t.Fatalf("%s: %v", flavor, err)
		}
		var doc struct {
			Toolchains []map[string]any `json:"toolchains"`
		}
		if err := json.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		tc := doc.Toolchains[0]
		if tc["source"] != "github.com/jwhumphries/app-base/dagger@v1.2.3" || tc["pin"] != testPinSHA || tc["name"] != "app-base" {
			t.Errorf("%s: toolchain %v", flavor, tc)
		}
		mustNotContain(t, flavor+"/dagger.json", string(out), "defaultPath", "../dagger")
		mustContain(t, flavor+"/dagger.json", string(out), `{"argument": "appName", "default": "blank-slate"}`)
	}
}

func TestDaggerJSONNeedsLocalSource(t *testing.T) {
	if _, err := daggerJSON([]byte(`{"toolchains": [{"source": "github.com/x/y@v1"}]}`), testPin); err == nil {
		t.Fatal("want error for a dagger.json without ../dagger")
	}
}

func TestDaggerJSONLastCustomization(t *testing.T) {
	in := `{
  "toolchains": [
    {
      "source": "../dagger",
      "customizations": [
        {"argument": "appName", "default": "x"},
        {"argument": "source", "defaultPath": "/spa"}
      ]
    }
  ]
}`
	if _, err := daggerJSON([]byte(in), testPin); err == nil {
		t.Fatal("want an error rather than a dangling comma")
	}
}

func TestWorkflowFlavors(t *testing.T) {
	for _, flavor := range flavors {
		for name, called := range map[string]string{"ci.yml": "checks.yml", "release.yml": "release.yml"} {
			in, err := os.ReadFile(filepath.Join("..", "..", flavor, ".github", "workflows", name))
			if err != nil {
				t.Fatal(err)
			}
			out, n := workflow(in, testPin)
			if n != 1 {
				t.Errorf("%s/%s: %d pinned refs; want 1", flavor, name, n)
			}
			mustContain(t, name, string(out), "/.github/workflows/"+called+"@"+testPinSHA+" # v1.2.3")
		}
	}
}

func TestWorkflowKeepsOtherActions(t *testing.T) {
	in := "uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\nuses: jwhumphries/app-base/.github/workflows/release.yml@fd8501742be02d76ff633f7e4fe74cfeae48e7d3 # v0.2.0\n"
	out, n := workflow([]byte(in), pin{Label: "my-branch", Commit: testPinSHA})
	want := "uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\nuses: jwhumphries/app-base/.github/workflows/release.yml@" + testPinSHA + " # my-branch\n"
	if n != 1 || string(out) != want {
		t.Errorf("got %d %q; want 1 %q", n, out, want)
	}
}

func TestGolangci(t *testing.T) {
	in, err := os.ReadFile(filepath.Join("..", "..", "spa", ".golangci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct{ module, owner, want string }{
		{"github.com/acme/my-app", "", "        - github.com/acme\n"},
		{"github.com/jwhumphries/my-app", "", "        - github.com/jwhumphries\n"},
		{"example.com/x/my-app", "acme", "        - example.com/x/my-app\n"},
	}
	for _, tt := range tests {
		s, err := newSpec("spa", "my-app", tt.module, tt.owner)
		if err != nil {
			t.Fatal(err)
		}
		out := string(golangci(in, s))
		mustContain(t, tt.module, out, "local-prefixes:\n"+tt.want)
	}
}

func TestGoModTool(t *testing.T) {
	got := string(goModTool([]byte("module x\n\ngo 1.27.5\n\ntool github.com/a-h/templ/cmd/templ\n"), "v1.2.3"))
	want := "module x\n\ngo 1.27.5\n\ntool github.com/a-h/templ/cmd/templ\n\nrequire github.com/jwhumphries/app-base/attest v1.2.3\n\ntool github.com/jwhumphries/app-base/attest\n"
	if got != want {
		t.Errorf("got %q; want %q", got, want)
	}
}

func TestLicense(t *testing.T) {
	text, section, err := license("agpl-3.0", "Jane Doe", 2031)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(text))
	if got := hex.EncodeToString(sum[:]); got != "8486a10c4393cee1c25392769ddd3b2d6c242d6ec7928e1414efff7dfb2f07ef" {
		t.Errorf("AGPL text sha256 %s is not the FSF text", got)
	}
	mustContain(t, "agpl section", section, "Copyright (C) 2031 Jane Doe.", "GNU Affero General Public\nLicense v3.0")

	text, section, err = license("mit", "Jane Doe", 2031)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "mit", text, "MIT License\n\nCopyright (c) 2031 Jane Doe\n", "THE SOFTWARE IS PROVIDED \"AS IS\"")
	mustNotContain(t, "mit", text, "{{")
	mustContain(t, "mit section", section, "MIT License")

	if text, section, err = license("none", "", 2031); text != "" || section != "" || err != nil {
		t.Errorf("none = %q %q %v", text, section, err)
	}
	if _, _, err := license("gpl-2.0", "x", 2031); err == nil {
		t.Error("want error for an unknown license")
	}
}

func TestPseudoVersion(t *testing.T) {
	dir, tagged, head := fixtureRepo(t)
	stamp := func(rev string) string {
		ct := mustGit(t, dir, "show", "-s", "--format=%ct", rev)
		var sec int64
		for _, c := range ct {
			sec = sec*10 + int64(c-'0')
		}
		return time.Unix(sec, 0).UTC().Format("20060102150405")
	}
	got, err := pseudoVersion(dir, head)
	if err != nil {
		t.Fatal(err)
	}
	if want := "v0.1.1-0." + stamp(head) + "-" + head[:12]; got != want {
		t.Errorf("after attest/v0.1.0: %s; want %s", got, want)
	}

	mustGit(t, dir, "tag", "-d", "attest/v0.1.0")
	if got, _ := pseudoVersion(dir, tagged); got != "v0.0.0-"+stamp(tagged)+"-"+tagged[:12] {
		t.Errorf("no attest tag: %s", got)
	}
	mustGit(t, dir, "tag", "attest/v0.2.0-rc.1", tagged)
	if got, _ := pseudoVersion(dir, head); got != "v0.2.0-rc.1.0."+stamp(head)+"-"+head[:12] {
		t.Errorf("after a pre-release: %s", got)
	}
}

func TestResolvePin(t *testing.T) {
	dir, tagged, head := fixtureRepo(t)
	p, err := resolvePin(dir, "", head)
	if err != nil {
		t.Fatal(err)
	}
	if p != (pin{Label: "v0.1.0", Commit: tagged, GoVersion: "v0.1.0"}) {
		t.Errorf("default pin = %+v", p)
	}
	mustGit(t, dir, "branch", "feature", head)
	p, err = resolvePin(dir, "feature", head)
	if err != nil {
		t.Fatal(err)
	}
	if p.Label != "feature" || p.Commit != head || !strings.HasPrefix(p.GoVersion, "v0.1.1-0.") {
		t.Errorf("branch pin = %+v", p)
	}
	if _, err := resolvePin(dir, "nope", head); err == nil {
		t.Error("want error for an unknown pin")
	}
	mustGit(t, dir, "tag", "-d", "v0.1.0")
	if _, err := resolvePin(dir, "", head); err == nil || !strings.Contains(err.Error(), "--pin") {
		t.Errorf("no release tag: %v", err)
	}
}

func tarOf(t *testing.T, entries ...*tar.Header) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range entries {
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(h.Name))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(h.Name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func TestExtractRefusesEscapes(t *testing.T) {
	tests := map[string]*tar.Header{
		"dotdot":  {Name: "spa/../../evil", Typeflag: tar.TypeReg, Mode: 0o644},
		"symlink": {Name: "spa/link", Typeflag: tar.TypeSymlink, Linkname: "../../etc/passwd"},
		"abs":     {Name: "spa/link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
		"fifo":    {Name: "spa/fifo", Typeflag: tar.TypeFifo},
	}
	for name, h := range tests {
		if _, err := extract(tarOf(t, h), "spa", t.TempDir(), nil); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if _, err := extract(tarOf(t, &tar.Header{Name: "templ/x", Typeflag: tar.TypeReg}), "spa", t.TempDir(), nil); err == nil {
		t.Error("want error for an archive without the flavor")
	}
}

func TestExtractGoFormatError(t *testing.T) {
	h := &tar.Header{Name: "spa/x.go", Typeflag: tar.TypeReg, Mode: 0o644}
	if _, err := extract(tarOf(t, h), "spa", t.TempDir(), nil); err == nil {
		t.Error("want gofmt error for invalid Go")
	}
}
