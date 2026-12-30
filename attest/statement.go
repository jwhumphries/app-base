package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

const (
	statementVersion = "attest-v1"
	sigBegin         = "-----BEGIN SSH SIGNATURE-----"
	timeLayout       = "2006-01-02T15:04:05Z"
)

type statement struct {
	Tree, Checks, Module, Engine, Time, Signer string
}

func (s statement) bytes() []byte {
	var b strings.Builder
	b.WriteString(statementVersion + "\n")
	fmt.Fprintf(&b, "tree %s\n", s.Tree)
	fmt.Fprintf(&b, "checks %s\n", s.Checks)
	fmt.Fprintf(&b, "module %s\n", first(s.Module, "none"))
	fmt.Fprintf(&b, "engine %s\n", first(s.Engine, "none"))
	fmt.Fprintf(&b, "time %s\n", s.Time)
	fmt.Fprintf(&b, "signer %s\n", s.Signer)
	return []byte(b.String())
}

// splitNote returns the signed statement (every byte before the signature's
// first line) and the armored signature.
func splitNote(note []byte) (stmt, sig []byte, err error) {
	at, n := -1, 0
	for off := 0; off < len(note); {
		end := bytes.IndexByte(note[off:], '\n')
		line := note[off:]
		next := len(note)
		if end >= 0 {
			line = note[off : off+end]
			next = off + end + 1
		}
		if string(line) == sigBegin {
			at = off
			n++
		}
		off = next
	}
	if n != 1 {
		return nil, nil, errors.New("note must hold exactly one signature block")
	}
	return note[:at], note[at:], nil
}

func parseStatement(stmt []byte) (statement, error) {
	lines := strings.Split(strings.TrimSuffix(string(stmt), "\n"), "\n")
	if len(lines) == 0 || lines[0] != statementVersion {
		return statement{}, errors.New("unknown statement version")
	}
	fields := map[string][]string{}
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		_, v, _ := strings.Cut(l, " ")
		fields[f[0]] = append(fields[f[0]], v)
	}
	one := func(k string, required bool) (string, error) {
		vs := fields[k]
		if len(vs) == 1 || (!required && len(vs) == 0) {
			return strings.Join(vs, ""), nil
		}
		return "", fmt.Errorf("statement needs exactly one %s line", k)
	}
	var s statement
	var err error
	for _, f := range []struct {
		key      string
		dst      *string
		required bool
	}{
		{"tree", &s.Tree, true},
		{"checks", &s.Checks, true},
		{"module", &s.Module, true},
		{"signer", &s.Signer, true},
		{"engine", &s.Engine, false},
		{"time", &s.Time, false},
	} {
		if *f.dst, err = one(f.key, f.required); err != nil {
			return statement{}, err
		}
	}
	return s, nil
}

func hasChecks(have, want string) (string, bool) {
	got := map[string]bool{}
	for _, c := range strings.Split(have, ",") {
		got[c] = true
	}
	for _, c := range strings.Split(want, ",") {
		if c != "" && !got[c] {
			return c, false
		}
	}
	return "", true
}

type daggerJSON struct {
	EngineVersion string `json:"engineVersion"`
	Toolchains    []dep  `json:"toolchains"`
	Dependencies  []dep  `json:"dependencies"`
}

type dep struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// parseDagger returns the app-base module source (or the first toolchain or
// dependency) and the engine version, "none" for anything absent.
func parseDagger(b []byte) (module, engine string) {
	var d daggerJSON
	if json.Unmarshal(b, &d) != nil {
		return "none", "none"
	}
	all := append(append([]dep{}, d.Toolchains...), d.Dependencies...)
	for _, x := range all {
		if x.Name == "app-base" || strings.Contains(x.Source, "app-base") {
			module = x.Source
			break
		}
	}
	if module == "" && len(all) > 0 {
		module = all[0].Source
	}
	return first(module, "none"), first(d.EngineVersion, "none")
}

var tomlModuleSourceRE = regexp.MustCompile(`(?m)^\[modules\.app-base\]\n(?:[^\[\n].*\n|\n)*?source = "([^"]+)"`)

// parseDaggerTOML returns the app-base module source, or "none".
func parseDaggerTOML(b []byte) string {
	if m := tomlModuleSourceRE.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return "none"
}

// daggerInfo reads dagger.toml, which records no engine version, or else
// dagger.json in dir or dir/.dagger from the tree.
func (a *app) daggerInfo(tree, dir string) (module, engine string) {
	if b, err := a.git(nil, "cat-file", "blob", tree+":"+path.Join(dir, "dagger.toml")); err == nil {
		return parseDaggerTOML(b), "none"
	}
	for _, p := range []string{path.Join(dir, "dagger.json"), path.Join(dir, ".dagger", "dagger.json")} {
		b, err := a.git(nil, "cat-file", "blob", tree+":"+p)
		if err == nil {
			return parseDagger(b)
		}
	}
	return "none", "none"
}
