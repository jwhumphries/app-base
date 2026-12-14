package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

const defaultRepoURL = "https://" + repoModule

var (
	releaseRE = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$`)
	shaRE     = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// checkoutRoot returns the app-base checkout containing dir, or "".
func checkoutRoot(dir string) string {
	top, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	f, err := os.Open(filepath.Join(top, "go.mod"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "module "+repoModule {
			return top
		}
	}
	return ""
}

// toolVersion is the version `go run .../cmd/new@vX.Y.Z` was built at.
func toolVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return ""
	}
	return info.Main.Version
}

// fetchSource makes a temporary bare repo holding ref and pin from url.
func fetchSource(url, ref, pinLabel string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "app-base-new-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if _, err := git(dir, "init", "--quiet", "--bare"); err != nil {
		cleanup()
		return "", nil, err
	}
	for _, rev := range []string{ref, pinLabel} {
		if _, err := git(dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}"); err == nil {
			continue
		}
		if _, err := git(dir, "fetch", "--quiet", "--depth=1", url, "+"+fetchSpec(rev)); err != nil {
			cleanup()
			return "", nil, err
		}
		if releaseRE.MatchString(rev) {
			_, _ = git(dir, "fetch", "--quiet", "--depth=1", url, "+refs/tags/attest/"+rev+":refs/tags/attest/"+rev)
		}
	}
	return dir, cleanup, nil
}

func fetchSpec(rev string) string {
	switch {
	case shaRE.MatchString(rev):
		return rev + ":refs/app-base/" + rev
	case releaseRE.MatchString(rev):
		return "refs/tags/" + rev + ":refs/tags/" + rev
	}
	return "refs/heads/" + rev + ":refs/heads/" + rev
}

// resolvePin finds the release the app pins. With no label it is the
// newest vX.Y.Z tag at or before the copied commit.
func resolvePin(dir, label, refCommit string) (pin, error) {
	if label == "" {
		tag, err := git(dir, "describe", "--tags", "--abbrev=0", "--match", "v[0-9]*", refCommit)
		if err != nil {
			return pin{}, errors.New("no vX.Y.Z tag at or before the template commit; pass --pin <tag|branch|sha>")
		}
		label = tag
	}
	commit, err := git(dir, "rev-parse", "--verify", label+"^{commit}")
	if err != nil {
		return pin{}, fmt.Errorf("pin %q: %w", label, err)
	}
	p := pin{Label: label, Commit: commit}
	if releaseRE.MatchString(label) {
		if c, err := git(dir, "rev-parse", "--verify", "refs/tags/attest/"+label+"^{commit}"); err == nil && c == commit {
			p.GoVersion = label
			return p, nil
		}
	}
	p.GoVersion, err = pseudoVersion(dir, commit)
	return p, err
}

// pseudoVersion is the version Go gives the attest module at commit.
func pseudoVersion(dir, commit string) (string, error) {
	ct, err := git(dir, "show", "-s", "--format=%ct", commit)
	if err != nil {
		return "", err
	}
	sec, err := strconv.ParseInt(ct, 10, 64)
	if err != nil {
		return "", err
	}
	stamp := time.Unix(sec, 0).UTC().Format("20060102150405") + "-" + commit[:12]
	tag, err := git(dir, "describe", "--tags", "--abbrev=0", "--match", "attest/v[0-9]*", commit)
	if err != nil {
		return "v0.0.0-" + stamp, nil
	}
	base := strings.TrimPrefix(tag, "attest/")
	m := releaseRE.FindStringSubmatch(base)
	if m == nil {
		return "v0.0.0-" + stamp, nil
	}
	if m[4] != "" {
		return base + ".0." + stamp, nil
	}
	patch, _ := strconv.Atoi(m[3])
	return fmt.Sprintf("v%s.%s.%d-0.%s", m[1], m[2], patch+1, stamp), nil
}

// copyFlavor streams `git archive <commit> <flavor>/` into extract.
func copyFlavor(dir, commit, flavor, dest string, rules []rule) (int, error) {
	cmd := exec.Command("git", "-C", dir, "archive", "--format=tar", commit, flavor+"/")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	n, xerr := extract(out, flavor, dest, rules)
	if xerr != nil {
		_ = cmd.Process.Kill()
	}
	werr := cmd.Wait()
	if xerr != nil {
		return n, xerr
	}
	if werr != nil {
		return n, fmt.Errorf("git archive: %w: %s", werr, strings.TrimSpace(stderr.String()))
	}
	return n, nil
}
