package main

import (
	"strings"
	"testing"
)

const sigFixture = sigBegin + "\nU1NIU0lH\n-----END SSH SIGNATURE-----\n"

func TestStatementRoundTrip(t *testing.T) {
	st := statement{Tree: "abc", Checks: "lint,test", Module: "m@v1", Engine: "v1.0.0", Time: "2026-12-14T00:00:00Z", Signer: "dev"}
	want := "attest-v1\ntree abc\nchecks lint,test\nmodule m@v1\nengine v1.0.0\ntime 2026-12-14T00:00:00Z\nsigner dev\n"
	if got := string(st.bytes()); got != want {
		t.Fatalf("bytes:\n%s\nwant:\n%s", got, want)
	}
	stmt, sig, err := splitNote(append(st.bytes(), sigFixture...))
	if err != nil {
		t.Fatal(err)
	}
	if string(stmt) != want || string(sig) != sigFixture {
		t.Errorf("split: %q / %q", stmt, sig)
	}
	got, err := parseStatement(stmt)
	if err != nil || got != st {
		t.Errorf("parse: %+v, %v", got, err)
	}
}

func TestStatementDefaultsToNone(t *testing.T) {
	got := string(statement{Tree: "t", Checks: "c", Time: "x", Signer: "s"}.bytes())
	if !strings.Contains(got, "module none\nengine none\n") {
		t.Errorf("got:\n%s", got)
	}
}

func TestSplitNoteNeedsOneSignature(t *testing.T) {
	body := "attest-v1\ntree t\n"
	for name, note := range map[string]string{
		"none":     body,
		"two":      body + sigFixture + sigFixture,
		"indented": body + " " + sigFixture,
	} {
		if _, _, err := splitNote([]byte(note)); err == nil {
			t.Errorf("%s: split accepted %q", name, note)
		}
	}
}

func TestParseStatementRejects(t *testing.T) {
	ok := "tree t\nchecks c\nmodule m\nsigner s\n"
	tests := map[string]string{
		"old version":    "attest-v0\n" + ok,
		"no version":     ok,
		"two trees":      "attest-v1\ntree u\n" + ok,
		"no signer":      "attest-v1\ntree t\nchecks c\nmodule m\n",
		"no module":      "attest-v1\ntree t\nchecks c\nsigner s\n",
		"two engines":    "attest-v1\n" + ok + "engine a\nengine b\n",
		"no checks line": "attest-v1\ntree t\nmodule m\nsigner s\n",
	}
	for name, in := range tests {
		if _, err := parseStatement([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := parseStatement([]byte("attest-v1\n" + ok)); err != nil {
		t.Errorf("minimal statement: %v", err)
	}
}

func TestHasChecks(t *testing.T) {
	tests := []struct {
		have, want string
		ok         bool
	}{
		{"lint,test", "lint,test", true},
		{"lint,test", "test", true},
		{"lint,test", "", true},
		{"lint,test", "lint,e2e", false},
		{"lint-x,test", "lint", false},
	}
	for _, tc := range tests {
		if _, ok := hasChecks(tc.have, tc.want); ok != tc.ok {
			t.Errorf("hasChecks(%q, %q) = %v", tc.have, tc.want, ok)
		}
	}
}

func TestParseDagger(t *testing.T) {
	tests := []struct {
		name, json, module, engine string
	}{
		{"toolchain", daggerJSONFixture, "github.com/jwhumphries/app-base/dagger@v0.1.0", "v1.0.0"},
		{"template", `{"engineVersion":"v1.0.0","toolchains":[{"name":"app-base","source":"../dagger"}]}`, "../dagger", "v1.0.0"},
		{"dependency", `{"dependencies":[{"name":"x","source":"github.com/x/y@v1"},{"name":"base","source":"github.com/jwhumphries/app-base/dagger@v2"}]}`, "github.com/jwhumphries/app-base/dagger@v2", "none"},
		{"other module", `{"toolchains":[{"name":"x","source":"github.com/x/y@v1"}]}`, "github.com/x/y@v1", "none"},
		{"empty", `{}`, "none", "none"},
		{"not json", `nope`, "none", "none"},
	}
	for _, tc := range tests {
		m, e := parseDagger([]byte(tc.json))
		if m != tc.module || e != tc.engine {
			t.Errorf("%s: got %s %s, want %s %s", tc.name, m, e, tc.module, tc.engine)
		}
	}
}

func TestParseDaggerTOML(t *testing.T) {
	tests := []struct{ name, toml, module string }{
		{"pinned commit", daggerTOMLFixture, "github.com/jwhumphries/app-base/dagger@918ac6b9063f8ac62b4757e85ceba385f6ee8c05"},
		{"template", "[modules.app-base]\nsource = \"../dagger\"\n", "../dagger"},
		{"settings source only", "[modules.app-base.settings]\nsource = \"/spa\"\n", "none"},
		{"no app-base", "[modules.x]\nsource = \"github.com/x/y@v1\"\n", "none"},
		{"empty", "", "none"},
	}
	for _, tc := range tests {
		if m := parseDaggerTOML([]byte(tc.toml)); m != tc.module {
			t.Errorf("%s: got %s, want %s", tc.name, m, tc.module)
		}
	}
}

func TestExpandHome(t *testing.T) {
	if got := expandHome("~/.ssh/k", "/h"); got != "/h/.ssh/k" {
		t.Errorf("got %s", got)
	}
	if got := expandHome("/k", "/h"); got != "/k" {
		t.Errorf("got %s", got)
	}
}
