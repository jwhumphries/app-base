// Command new creates an app from an app-base flavor (spa or templ).
//
//	task new -- --flavor templ --name my-app --module github.com/me/my-app --dir ../my-app
//	go run github.com/jwhumphries/app-base/cmd/new@vX.Y.Z --flavor spa ...
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type options struct {
	Flavor, Name, Module, Dir, Owner string
	License, Holder                  string
	Year                             int
	From, Repo, Ref, Pin             string
	Commit, Offline                  bool
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "new:", err)
		os.Exit(1)
	}
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	var o options
	fl := flag.NewFlagSet("new", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.StringVar(&o.Flavor, "flavor", "", "template: spa (React SPA + Go API) or templ (templ + htmx + React islands)")
	fl.StringVar(&o.Name, "name", "", "kebab-case app name, e.g. my-app")
	fl.StringVar(&o.Module, "module", "", "Go module path, e.g. github.com/owner/my-app")
	fl.StringVar(&o.Dir, "dir", "", "directory to create (absent or empty)")
	fl.StringVar(&o.Owner, "owner", "", "GitHub owner for ghcr.io images and the chart repo (default: from --module)")
	fl.StringVar(&o.License, "license", "agpl-3.0", "agpl-3.0, mit or none")
	fl.StringVar(&o.Holder, "holder", "", "copyright holder (default: git config user.name)")
	fl.IntVar(&o.Year, "year", time.Now().Year(), "copyright year")
	fl.StringVar(&o.From, "from", "", "app-base git repo to copy from (default: the checkout around the working directory)")
	fl.StringVar(&o.Repo, "repo", defaultRepoURL, "app-base URL fetched when there is no checkout")
	fl.StringVar(&o.Ref, "ref", "", "app-base commit to copy the template from (default: HEAD of a checkout, else this tool's version)")
	fl.StringVar(&o.Pin, "pin", "", "app-base release the app pins its Dagger toolchain, workflows and attest to (default: newest vX.Y.Z tag at or before --ref)")
	fl.BoolVar(&o.Commit, "commit", false, "make the first commit")
	fl.BoolVar(&o.Offline, "offline", false, "write the attest tool directive without go get (go.sum is then left to go mod tidy)")
	if err := fl.Parse(args); err != nil {
		return o, err
	}
	if fl.NArg() > 0 {
		return o, fmt.Errorf("unexpected arguments: %s", strings.Join(fl.Args(), " "))
	}
	var missing []string
	for _, f := range []struct{ name, val string }{{"flavor", o.Flavor}, {"name", o.Name}, {"module", o.Module}, {"dir", o.Dir}} {
		if f.val == "" {
			missing = append(missing, "--"+f.name)
		}
	}
	if len(missing) > 0 {
		return o, fmt.Errorf("missing %s", strings.Join(missing, ", "))
	}
	return o, nil
}

func run(args []string, stdout, stderr io.Writer) error {
	o, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}
	s, err := newSpec(o.Flavor, o.Name, o.Module, o.Owner)
	if err != nil {
		return err
	}
	if o.License != "none" && o.Holder == "" {
		o.Holder, _ = git(".", "config", "user.name")
		if o.Holder == "" {
			return errors.New("--holder is required (no git config user.name)")
		}
	}
	if _, _, err := license(o.License, o.Holder, o.Year); err != nil {
		return err
	}
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return err
	}
	created, err := prepareDir(dir)
	if err != nil {
		return err
	}

	src, ref, cleanup, err := openSource(o)
	if err != nil {
		return undo(dir, created, err)
	}
	defer cleanup()
	refCommit, err := git(src, "rev-parse", "--verify", ref+"^{commit}")
	if err != nil {
		return undo(dir, created, err)
	}
	p, err := resolvePin(src, o.Pin, refCommit)
	if err != nil {
		return undo(dir, created, err)
	}
	if p.Commit != refCommit {
		fmt.Fprintf(stderr, "note: template copied from %s (%.12s), but the app pins app-base %s (%.12s); the pinned module and workflows may lag the template\n", ref, refCommit, p.Label, p.Commit)
	}

	n, err := copyFlavor(src, refCommit, s.Flavor, dir, s.rules())
	if err != nil {
		return undo(dir, created, err)
	}
	if err := finish(dir, s, p, o.License, o.Holder, o.Year); err != nil {
		return undo(dir, created, err)
	}
	if err := addAttestTool(dir, p, o.Offline); err != nil {
		return undo(dir, created, err)
	}
	if err := selfCheck(dir, s); err != nil {
		return undo(dir, created, err)
	}
	if _, err := git(dir, "init", "--quiet", "--initial-branch=main"); err != nil {
		return undo(dir, created, err)
	}
	if o.Commit {
		if _, err := git(dir, "add", "-A"); err != nil {
			return err
		}
		msg := fmt.Sprintf("Scaffold %s from app-base %s (%s)", s.Name.Kebab, p.Label, s.Flavor)
		if _, err := git(dir, "commit", "--quiet", "-m", msg); err != nil {
			return err
		}
	}
	fmt.Fprintf(stdout, "Created %s (%s, %d files) from app-base %.12s, pinned to %s.\n\n", dir, s.Flavor, n, refCommit, p.Label)
	nextSteps(stdout, o, s, dir)
	return nil
}

// prepareDir creates dir, or accepts an existing empty one.
func prepareDir(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true, os.MkdirAll(dir, 0o755)
	case err != nil:
		return false, err
	case len(entries) > 0:
		return false, fmt.Errorf("%s exists and is not empty", dir)
	}
	return false, nil
}

func undo(dir string, created bool, err error) error {
	if created {
		_ = os.RemoveAll(dir)
	} else if entries, rerr := os.ReadDir(dir); rerr == nil {
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	return err
}

// openSource returns a git repo holding the template and the ref to copy.
func openSource(o options) (string, string, func(), error) {
	noop := func() {}
	from := o.From
	if from == "" {
		from = checkoutRoot(".")
	}
	if from != "" {
		ref := o.Ref
		if ref == "" {
			ref = "HEAD"
		}
		return from, ref, noop, nil
	}
	ref := o.Ref
	if ref == "" {
		ref = toolVersion()
	}
	if ref == "" {
		return "", "", noop, errors.New("not in an app-base checkout and no version known: pass --from <checkout> or --ref <vX.Y.Z>, or use go run github.com/jwhumphries/app-base/cmd/new@vX.Y.Z")
	}
	if !releaseRE.MatchString(ref) && !shaRE.MatchString(ref) {
		return "", "", noop, fmt.Errorf("--ref %q: without a checkout, use a vX.Y.Z tag or a full commit SHA", ref)
	}
	pinLabel := o.Pin
	if pinLabel == "" {
		pinLabel = ref
	}
	dir, cleanup, err := fetchSource(o.Repo, ref, pinLabel)
	if err != nil {
		return "", "", noop, err
	}
	if shaRE.MatchString(ref) {
		return dir, ref, cleanup, nil
	}
	return dir, "refs/tags/" + ref, cleanup, nil
}

// addAttestTool pins attest as a go.mod tool at the app-base release.
func addAttestTool(dir string, p pin, offline bool) error {
	if offline {
		mod := filepath.Join(dir, "go.mod")
		data, err := os.ReadFile(mod)
		if err != nil {
			return err
		}
		return os.WriteFile(mod, goModTool(data, p.GoVersion), 0o644)
	}
	version := p.GoVersion
	if !releaseRE.MatchString(p.Label) {
		version = p.Commit
	}
	cmd := exec.Command("go", "get", "-tool", attestModule+"@"+version)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go get -tool %s@%s (use --offline to skip): %w\n%s", attestModule, version, err, out)
	}
	return nil
}

// selfCheck fails if any spelling of the placeholder, the template module
// path or the in-repo toolchain survived.
func selfCheck(dir string, s spec) error {
	leftovers := []string{
		`"../dagger"`, `"defaultPath"`, "github.com/" + templateOwner + "/" + placeholder,
	}
	for _, f := range flavors {
		leftovers = append(leftovers, repoModule+"/"+f)
	}
	var found []string
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, file)
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if leftoverRE.MatchString(rel) {
			found = append(found, rel+": path")
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		for i, line := range bytes.Split(data, []byte("\n")) {
			if m := leftoverRE.Find(line); m != nil {
				found = append(found, fmt.Sprintf("%s:%d: %s", rel, i+1, m))
			}
			for _, l := range leftovers {
				if bytes.Contains(line, []byte(l)) {
					found = append(found, fmt.Sprintf("%s:%d: %s", rel, i+1, l))
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(found) > 0 {
		sort.Strings(found)
		return fmt.Errorf("self-check: template placeholders remain (a template change needs a new rule in cmd/new):\n  %s", strings.Join(found, "\n  "))
	}
	return nil
}

func nextSteps(w io.Writer, o options, s spec, dir string) {
	repo := strings.TrimPrefix(s.Repo, "github.com/")
	commit := "  git add -A && git commit -m \"Scaffold " + s.Name.Kebab + "\"\n"
	if o.Commit {
		commit = ""
	}
	fmt.Fprintf(w, `Next steps (app-base docs/new-app.md has the details):

  cd %s
%s  task setup             # pre-push hook; reports what attested pushes still need
  go tool attest init    # once per machine: signing key, then commit .attest/allowed_signers
  task dev               # http://localhost:8080
  task check             # every check through the pinned Dagger module

Not done for you:
  gh repo create %s --private --source . --push
  branch protection or a ruleset on main requiring the "checks / checks" status
  add the repo to the central Renovate list in renovate-config
  gh secret set DOCKERHUB_USERNAME and DOCKERHUB_TOKEN (read-only Docker Hub token, docs/ci.md)
  fly apps create %s && fly volumes create %s_data, then FLY_API_TOKEN and fly: true
  (docs/deploy-fly.md); the chart publishes to oci://ghcr.io/%s/charts on release
`, dir, commit, repo, s.Name.Kebab, s.Name.Snake, strings.ToLower(s.Owner))
}
