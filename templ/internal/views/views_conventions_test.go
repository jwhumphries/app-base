package views

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/afero"
)

// The mechanical templ conventions. Rationale: app-base docs, templ structure.
var templRules = []struct {
	name    string
	pattern *regexp.Regexp
	allow   map[string]bool
}{
	{name: "Go code belongs in a sibling .go file", pattern: regexp.MustCompile(`(?m)^(func|type|var|const) `)},
	{name: "no templ script or css blocks", pattern: regexp.MustCompile(`(?m)^(script|css) `)},
	{name: "no inline or CDN scripts; scripts come from static.Tags", pattern: regexp.MustCompile(`<script`)},
	{name: "no CDN assets", pattern: regexp.MustCompile(`unpkg\.com|jsdelivr|cdnjs|src="http`)},
	{name: "asset URLs come from the Vite manifest", pattern: regexp.MustCompile(`"/(static|assets)/`)},
	{name: "no templ.Raw", pattern: regexp.MustCompile(`templ\.Raw\(`)},
	{name: "island props are typed structs", pattern: regexp.MustCompile(`map\[string\](any|interface\{\})`)},
	{name: "class names are literals", pattern: regexp.MustCompile(`class=\{[^}\n]*(Sprintf|"\s*\+|\+\s*")`)},
	{name: "DaisyUI 5 class names only", pattern: regexp.MustCompile(`\b(input|select|textarea|file-input)-bordered\b|\bform-control\b|\blabel-text\b|\bbtm-nav\b|\bcard-bordered\b`)},
	{name: "render errors are returned", pattern: regexp.MustCompile(`_ = .*\.Render\(`)},
	{name: "islands go through their typed constructor", pattern: regexp.MustCompile(`@islandElement\(`), allow: map[string]bool{"island.templ": true}},
}

var (
	srcFS       = afero.NewReadOnlyFs(afero.NewOsFs())
	templDecl   = regexp.MustCompile(`(?m)^templ (\w+)\(`)
	layoutCall  = regexp.MustCompile(`@Layout\(`)
	importBlock = regexp.MustCompile(`(?s)import \(.*?\)|import "[^"]+"`)
)

func templFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := afero.Walk(srcFS, ".", func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".templ") {
			return err
		}
		b, err := afero.ReadFile(srcFS, path)
		files[path] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("found no .templ files")
	}
	return files
}

func TestTemplRules(t *testing.T) {
	for path, src := range templFiles(t) {
		for _, rule := range templRules {
			if rule.allow[path] {
				continue
			}
			if loc := rule.pattern.FindStringIndex(src); loc != nil {
				line := strings.Count(src[:loc[0]], "\n") + 1
				t.Errorf("%s:%d: %s (%q)", path, line, rule.name, src[loc[0]:loc[1]])
			}
		}
	}
}

// templBodies splits a file into its templ declarations by name.
func templBodies(src string) map[string]string {
	bodies := map[string]string{}
	locs := templDecl.FindAllStringSubmatchIndex(src, -1)
	for i, loc := range locs {
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		bodies[src[loc[2]:loc[3]]] = src[loc[0]:end]
	}
	return bodies
}

func TestPagesAreNamedPageAndTested(t *testing.T) {
	tests, err := afero.Glob(srcFS, "*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var testSrc strings.Builder
	for _, f := range tests {
		b, err := afero.ReadFile(srcFS, f)
		if err != nil {
			t.Fatal(err)
		}
		testSrc.Write(b)
	}
	for path, src := range templFiles(t) {
		for name, body := range templBodies(src) {
			isPage := strings.HasSuffix(name, "Page")
			if layoutCall.MatchString(body) && !isPage {
				t.Errorf("%s: %s renders @Layout, so its name must end in Page", path, name)
			}
			if isPage && !strings.Contains(testSrc.String(), name+"(") {
				t.Errorf("%s: %s has no render test in internal/views", path, name)
			}
		}
	}
}

func TestComponentsImportNothingInternal(t *testing.T) {
	files, err := afero.Glob(srcFS, "components/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasSuffix(f, ".go") && !strings.HasSuffix(f, ".templ") || strings.HasSuffix(f, "_templ.go") {
			continue
		}
		b, err := afero.ReadFile(srcFS, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range importBlock.FindAllString(string(b), -1) {
			if strings.Contains(imp, "/internal/") {
				t.Errorf("%s imports an internal package; components take only templ and the standard library", f)
			}
		}
	}
}

func TestTemplFilesAreFormatted(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go tool templ")
	}
	for path, src := range templFiles(t) {
		cmd := exec.Command("go", "tool", "templ", "fmt", "-stdin-filepath", path)
		cmd.Stdin = strings.NewReader(src)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("templ fmt %s: %v\n%s", path, err, stderr.String())
		}
		if string(out) != src {
			t.Errorf("%s is not formatted; run task fmt", path)
		}
	}
}
