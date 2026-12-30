package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// pin is the app-base release a new app builds against.
type pin struct {
	Label  string // what the app records: a vX.Y.Z tag, a branch or a SHA
	Commit string // full commit SHA of Label
	// GoVersion is the attest module version: vX.Y.Z for a release, else a
	// pseudo-version.
	GoVersion string
}

var (
	moduleSourceRE  = regexp.MustCompile(`(?m)^source = "\.\./dagger"$`)
	settingSourceRE = regexp.MustCompile(`(?m)^source = "\."\n`)
	workflowRefRE   = regexp.MustCompile(`(jwhumphries/app-base/\.github/workflows/[A-Za-z0-9_.-]+\.ya?ml)@[0-9a-f]{40}(?: # \S+)?`)
	localPrefixRE   = regexp.MustCompile(`(?m)^([ \t]*- )github\.com/` + templateOwner + `[ \t]*$`)
)

// daggerTOML points the module at the pinned commit and drops the source
// setting that only makes sense inside app-base. Dagger ignores a module's
// `pin` key, so the commit goes in the source.
func daggerTOML(data []byte, p pin) ([]byte, error) {
	for _, re := range []*regexp.Regexp{moduleSourceRE, settingSourceRE} {
		if n := len(re.FindAllIndex(data, -1)); n != 1 {
			return nil, fmt.Errorf("dagger.toml: %d matches for %s; want 1", n, re)
		}
	}
	data = moduleSourceRE.ReplaceAll(data, []byte(`source = "`+daggerModule+"@"+p.Commit+`" # `+p.Label))
	return settingSourceRE.ReplaceAll(data, nil), nil
}

// workflow re-pins the reusable app-base workflows to the pin's commit.
func workflow(data []byte, p pin) ([]byte, int) {
	n := len(workflowRefRE.FindAllIndex(data, -1))
	return workflowRefRE.ReplaceAll(data, []byte("${1}@"+p.Commit+" # "+p.Label)), n
}

// golangci points goimports' local prefix at the new owner.
func golangci(data []byte, s spec) []byte {
	local := "github.com/" + s.Owner
	if !strings.HasPrefix(s.Module, "github.com/") {
		local = s.Module
	}
	return localPrefixRE.ReplaceAll(data, []byte("${1}"+local))
}

// goModTool adds the attest tool directive without the network. go.sum is
// left for `go mod tidy`.
func goModTool(data []byte, version string) []byte {
	s := strings.TrimRight(string(data), "\n")
	return []byte(s + "\n\nrequire " + attestModule + " " + version + "\n\ntool " + attestModule + "\n")
}

var (
	//go:embed licenses/agpl-3.0.txt
	agplText string
	//go:embed licenses/mit.txt
	mitText string
)

var licenses = []string{"agpl-3.0", "mit", "none"}

// license returns the LICENSE text (empty for none) and the README section.
func license(id, holder string, year int) (string, string, error) {
	notice := "Copyright (C) " + strconv.Itoa(year) + " " + holder + "."
	switch id {
	case "agpl-3.0":
		return agplText, "\n## License\n\n" + notice + " Licensed under the GNU Affero General Public\nLicense v3.0; see [LICENSE](LICENSE).\n", nil
	case "mit":
		text := strings.NewReplacer("{{YEAR}}", strconv.Itoa(year), "{{HOLDER}}", holder).Replace(mitText)
		return text, "\n## License\n\n" + notice + " Licensed under the MIT License; see\n[LICENSE](LICENSE).\n", nil
	case "none":
		return "", "", nil
	}
	return "", "", fmt.Errorf("license %q must be one of %s", id, strings.Join(licenses, ", "))
}

// finish applies the edits that need more than literal renames.
func finish(dir string, s spec, p pin, lic, holder string, year int) error {
	edit := func(rel string, fn func([]byte) ([]byte, error)) error {
		file := filepath.Join(dir, rel)
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if data, err = fn(data); err != nil {
			return err
		}
		return os.WriteFile(file, data, 0o644)
	}
	if err := edit("dagger.toml", func(b []byte) ([]byte, error) { return daggerTOML(b, p) }); err != nil {
		return err
	}
	pinned, _ := filepath.Glob(filepath.Join(dir, ".github", "workflows", "*.y*ml"))
	refs := 0
	for _, file := range pinned {
		rel, _ := filepath.Rel(dir, file)
		if err := edit(rel, func(b []byte) ([]byte, error) {
			out, n := workflow(b, p)
			refs += n
			return out, nil
		}); err != nil {
			return err
		}
	}
	if refs == 0 {
		return errors.New(".github/workflows: no pinned app-base reusable workflow to re-pin")
	}
	if err := edit(".golangci.yml", func(b []byte) ([]byte, error) { return golangci(b, s), nil }); err != nil {
		return err
	}
	text, section, err := license(lic, holder, year)
	if err != nil {
		return err
	}
	if text != "" {
		if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte(text), 0o644); err != nil {
			return err
		}
	}
	if section != "" {
		return edit("README.md", func(b []byte) ([]byte, error) {
			return []byte(strings.TrimRight(string(b), "\n") + "\n" + section), nil
		})
	}
	return nil
}
