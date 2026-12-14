package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	placeholder   = "blank-slate"
	templateOwner = "jwhumphries"
	repoModule    = "github.com/jwhumphries/app-base"
	attestModule  = repoModule + "/attest"
	daggerModule  = repoModule + "/dagger"
)

var flavors = []string{"spa", "templ"}

// forms are the spellings of one kebab-case app name.
type forms struct {
	Kebab, Snake, Upper, Title, Camel, Flat string
}

var (
	kebabRE  = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	moduleRE = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+(/[A-Za-z0-9._~-]+)+$`)
	ownerRE  = regexp.MustCompile(`^[A-Za-z0-9](-?[A-Za-z0-9])*$`)
	// leftoverRE matches every spelling of the placeholder, in any case.
	leftoverRE = regexp.MustCompile(`(?i)blank[-_ ]?slate`)
)

func newForms(kebab string) (forms, error) {
	if !kebabRE.MatchString(kebab) || len(kebab) > 30 {
		return forms{}, fmt.Errorf("name %q must be kebab-case (a-z, 0-9, single hyphens), start with a letter and be at most 30 characters", kebab)
	}
	words := strings.Split(kebab, "-")
	caps := make([]string, len(words))
	for i, w := range words {
		caps[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return forms{
		Kebab: kebab,
		Snake: strings.Join(words, "_"),
		Upper: strings.ToUpper(strings.Join(words, "_")),
		Title: strings.Join(caps, " "),
		Camel: strings.Join(caps, ""),
		Flat:  strings.Join(words, ""),
	}, nil
}

// spec is a validated description of the app to create.
type spec struct {
	Flavor string
	Name   forms
	Module string
	Owner  string
	// Repo is the app's source URL path, github.com/<owner>/<name> unless the
	// module path says otherwise.
	Repo string
}

func newSpec(flavor, name, module, owner string) (spec, error) {
	if !isFlavor(flavor) {
		return spec{}, fmt.Errorf("flavor %q must be one of %s", flavor, strings.Join(flavors, ", "))
	}
	f, err := newForms(name)
	if err != nil {
		return spec{}, err
	}
	if name == "app-base" || leftoverRE.MatchString(name) {
		return spec{}, fmt.Errorf("name %q is reserved", name)
	}
	if !moduleRE.MatchString(module) {
		return spec{}, fmt.Errorf("module %q is not a module path like github.com/owner/%s", module, name)
	}
	if module == repoModule || strings.HasPrefix(module, repoModule+"/") || leftoverRE.MatchString(module) {
		return spec{}, fmt.Errorf("module %q is reserved", module)
	}
	parts := strings.Split(module, "/")
	repo := ""
	if parts[0] == "github.com" {
		if len(parts) < 3 {
			return spec{}, fmt.Errorf("module %q needs github.com/<owner>/<repo>", module)
		}
		if owner == "" {
			owner = parts[1]
		}
		repo = strings.Join(parts[:3], "/")
	}
	if owner == "" {
		return spec{}, errors.New("--owner is required when the module is not github.com/<owner>/...")
	}
	if !ownerRE.MatchString(owner) {
		return spec{}, fmt.Errorf("owner %q is not a GitHub user or organization name", owner)
	}
	if repo == "" {
		repo = "github.com/" + owner + "/" + name
	}
	return spec{Flavor: flavor, Name: f, Module: module, Owner: owner, Repo: repo}, nil
}

func isFlavor(s string) bool {
	for _, f := range flavors {
		if s == f {
			return true
		}
	}
	return false
}

// rule is one literal search and replace.
type rule struct{ Old, New string }

// rules returns the literal replacements, most specific first.
func (s spec) rules() []rule {
	from, _ := newForms(placeholder)
	to := s.Name
	image := strings.ToLower(s.Owner)
	return []rule{
		{repoModule + "/" + s.Flavor, s.Module},
		{"ghcr.io/" + templateOwner + "/charts", "ghcr.io/" + image + "/charts"},
		{"ghcr.io/" + templateOwner + "/" + from.Kebab, "ghcr.io/" + image + "/" + to.Kebab},
		{"github.com/" + templateOwner + "/" + from.Kebab, s.Repo},
		{from.Upper, to.Upper},
		{from.Snake, to.Snake},
		{from.Title, to.Title},
		{from.Camel, to.Camel},
		{from.Flat, to.Flat},
		{from.Kebab, to.Kebab},
	}
}

func apply(rules []rule, s string) string {
	for _, r := range rules {
		s = strings.ReplaceAll(s, r.Old, r.New)
	}
	return s
}

// extract writes the entries of a `git archive` tar that sit under prefix/
// into dest, with names and text contents rewritten. It keeps exec bits and
// symlinks and gofmts Go files, because renames change alignment.
func extract(r io.Reader, prefix, dest string, rules []rule) (int, error) {
	prefix = strings.TrimSuffix(prefix, "/") + "/"
	n := 0
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return n, err
		}
		if h.Typeflag == tar.TypeXGlobalHeader || !strings.HasPrefix(h.Name, prefix) {
			continue
		}
		rel := strings.TrimPrefix(h.Name, prefix)
		if rel == "" {
			continue
		}
		clean := path.Clean(rel)
		if clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
			return n, fmt.Errorf("unsafe path %q in archive", h.Name)
		}
		out := filepath.Join(dest, filepath.FromSlash(apply(rules, clean)))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(out, 0o755); err != nil {
				return n, err
			}
			continue
		case tar.TypeSymlink:
			target := apply(rules, h.Linkname)
			if path.IsAbs(target) || strings.HasPrefix(path.Clean(path.Join(path.Dir(clean), target)), "../") {
				return n, fmt.Errorf("symlink %s points outside the app: %s", rel, h.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return n, err
			}
			if err := os.Symlink(target, out); err != nil {
				return n, err
			}
		case tar.TypeReg:
			data, err := io.ReadAll(tr)
			if err != nil {
				return n, err
			}
			if data, err = rewriteFile(clean, data, rules); err != nil {
				return n, err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return n, err
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			if err := os.WriteFile(out, data, mode); err != nil {
				return n, err
			}
			if err := os.Chmod(out, mode); err != nil {
				return n, err
			}
		default:
			return n, fmt.Errorf("%s: unsupported tar entry type %q", rel, h.Typeflag)
		}
		n++
	}
	if n == 0 {
		return 0, fmt.Errorf("no files under %s in the archive", prefix)
	}
	return n, nil
}

func rewriteFile(name string, data []byte, rules []rule) ([]byte, error) {
	if bytes.IndexByte(data, 0) >= 0 {
		return data, nil
	}
	data = []byte(apply(rules, string(data)))
	if strings.HasSuffix(name, ".go") {
		formatted, err := format.Source(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		data = formatted
	}
	return data, nil
}
