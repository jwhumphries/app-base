package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path"
	"regexp"
	"time"
)

const (
	exitOK      = 0
	exitInvalid = 1
	exitMissing = 2
	exitError   = 3

	defaultNamespace = "app-base-checks"
	defaultNotesRef  = "refs/notes/checks"
	defaultChecks    = "lint,test"
	defaultFrom      = "origin/main"
	defaultCheckCmd  = "dagger check"
	allowedFile      = ".attest/allowed_signers"
)

const usage = `usage: attest <command> [flags]

commands:
  sign         sign the tree of a commit and store the note on it
  verify       verify the note on a commit's tree
  run          pre-push flow for one commit: verify, else check, sign, push notes
  push-notes   fetch and merge (-s ours) remote notes, then push them
  init         print the one-time key setup

verify exits 0 valid, 1 invalid, 2 missing, 3 error.
run exits 0 when the push may go ahead, 1 when checks failed, 3 on error.
Run "attest <command> -h" for flags.
`

type app struct {
	ctx    context.Context
	dir    string
	getenv func(string) string
	stdout io.Writer
	stderr io.Writer
	now    func() time.Time
}

type exitCodeError struct {
	code int
	msg  string
}

func (e *exitCodeError) Error() string { return e.msg }

func (a *app) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(a.stderr, "attest: "+format+"\n", args...)
}

func (a *app) print(s string) {
	_, _ = fmt.Fprint(a.stdout, s)
}

func fail(code int, format string, args ...any) error {
	return &exitCodeError{code: code, msg: fmt.Sprintf(format, args...)}
}

func (a *app) main(args []string) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(a.stderr, usage)
		return exitError
	}
	cmds := map[string]func([]string) error{
		"sign":       a.signCmd,
		"verify":     a.verifyCmd,
		"run":        a.runCmd,
		"push-notes": a.pushNotesCmd,
		"init":       a.initCmd,
	}
	switch args[0] {
	case "help", "-h", "--help":
		a.print(usage)
		return exitOK
	}
	cmd, ok := cmds[args[0]]
	if !ok {
		a.logf("unknown command %q\n%s", args[0], usage)
		return exitError
	}
	err := cmd(args[1:])
	var e *exitCodeError
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.As(err, &e):
		a.logf("%s", e.msg)
		return e.code
	default:
		a.logf("%v", err)
		return exitError
	}
}

type options struct {
	rev, tree     string
	dir           string
	notesRef      string
	namespace     string
	key, identity string
	checks        string
	module        string
	engine        string
	allowedFrom   string
	allowedFile   string
	allowedPath   string
	require       string
	remote        string
	checkCmd      string
	write         bool
}

func (a *app) flags(name string, o *options) *flag.FlagSet {
	fs := flag.NewFlagSet("attest "+name, flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	fs.StringVar(&o.dir, "dir", "", "app directory inside the repo, holding dagger.json and .attest/ (git config attest.dir, default .)")
	fs.StringVar(&o.notesRef, "notes-ref", defaultNotesRef, "notes ref holding attestations")
	fs.StringVar(&o.namespace, "namespace", defaultNamespace, "ssh-keygen signature namespace")
	return fs
}

func revFlags(fs *flag.FlagSet, o *options) {
	fs.StringVar(&o.rev, "rev", "HEAD", "commit (or tag) whose tree is attested")
	fs.StringVar(&o.tree, "tree", "", "tree SHA, instead of --rev")
}

func signFlags(fs *flag.FlagSet, o *options) {
	fs.StringVar(&o.key, "key", "", "private key, or .pub of a key held in ssh-agent ($ATTEST_KEY, git config attest.key)")
	fs.StringVar(&o.identity, "identity", "", "principal in allowed_signers ($ATTEST_IDENTITY, git config attest.identity, user.email)")
	fs.StringVar(&o.checks, "checks", "", "comma list of checks that passed (git config attest.checks, default "+defaultChecks+")")
}

func verifyFlags(fs *flag.FlagSet, o *options) {
	fs.StringVar(&o.allowedFrom, "allowed-from", "", "ref whose allowed_signers is trusted (git config attest.allowedFrom, default "+defaultFrom+")")
	fs.StringVar(&o.allowedFile, "allowed-signers", "", "allowed_signers file, instead of --allowed-from")
	fs.StringVar(&o.allowedPath, "allowed-path", "", "path of allowed_signers in the repo (default <dir>/"+allowedFile+")")
}

// resolve fills unset options from the environment and repo-local git config.
func (a *app) resolve(o *options) {
	o.dir = first(o.dir, a.config("attest.dir"), ".")
	o.key = first(o.key, expandHome(a.getenv("ATTEST_KEY"), a.getenv("HOME")), a.config("attest.key", "--type=path"))
	o.identity = first(o.identity, a.getenv("ATTEST_IDENTITY"), a.config("attest.identity"), a.config("user.email"))
	o.checks = first(o.checks, a.config("attest.checks"), defaultChecks)
	o.allowedFrom = first(o.allowedFrom, a.config("attest.allowedFrom"), defaultFrom)
	o.allowedPath = first(o.allowedPath, path.Join(o.dir, allowedFile))
	o.checkCmd = first(o.checkCmd, a.config("attest.checkCmd"), defaultCheckCmd)
	o.remote = first(o.remote, "origin")
}

func first(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func expandHome(p, home string) string {
	if home != "" && len(p) > 1 && p[:2] == "~/" {
		return home + p[1:]
	}
	return p
}

var hexSHA = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func (a *app) treeOf(o *options) (string, error) {
	if o.tree != "" {
		if !hexSHA.MatchString(o.tree) {
			return "", fail(exitError, "--tree must be a full SHA")
		}
		return o.tree, nil
	}
	t, err := a.gitLine("rev-parse", "--verify", "--quiet", o.rev+"^{tree}")
	if err != nil || t == "" {
		return "", fail(exitError, "cannot resolve tree of %s", o.rev)
	}
	return t, nil
}

func (a *app) signCmd(args []string) error {
	var o options
	fs := a.flags("sign", &o)
	revFlags(fs, &o)
	signFlags(fs, &o)
	fs.StringVar(&o.module, "module", "", "Dagger module recorded in the statement (default: read from dagger.json in the tree)")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	a.resolve(&o)
	tree, err := a.treeOf(&o)
	if err != nil {
		return err
	}
	module, engine := a.daggerInfo(tree, o.dir)
	o.module = first(o.module, module)
	o.engine = engine
	if err := a.sign(tree, &o); err != nil {
		return err
	}
	a.logf("signed tree %s as %s", tree, o.identity)
	return nil
}

func (a *app) verifyCmd(args []string) error {
	var o options
	fs := a.flags("verify", &o)
	revFlags(fs, &o)
	verifyFlags(fs, &o)
	fs.StringVar(&o.require, "require-checks", "", "comma list of checks the statement must name")
	fs.StringVar(&o.module, "module", "", "module the statement must name")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	a.resolve(&o)
	tree, err := a.treeOf(&o)
	if err != nil {
		return err
	}
	st, err := a.verify(tree, &o)
	if err != nil {
		return err
	}
	a.logf("OK tree %s signed by %s checks=%s module=%s", tree, st.Signer, st.Checks, st.Module)
	return nil
}

func (a *app) pushNotesCmd(args []string) error {
	var o options
	fs := a.flags("push-notes", &o)
	fs.StringVar(&o.remote, "remote", "origin", "remote name or URL")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	a.resolve(&o)
	return a.pushNotes(o.remote, o.notesRef)
}

func usageErr(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	return fail(exitError, "%v", err)
}
