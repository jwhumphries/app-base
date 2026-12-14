package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

func (a *app) runCmd(args []string) error {
	var o options
	fs := a.flags("run", &o)
	fs.StringVar(&o.rev, "rev", "HEAD", "commit (or tag) being pushed")
	fs.StringVar(&o.remote, "remote", "origin", "remote the notes are pushed to")
	fs.StringVar(&o.checkCmd, "check-cmd", "", "command run in an export of the tree (git config attest.checkCmd, default \""+defaultCheckCmd+"\")")
	signFlags(fs, &o)
	verifyFlags(fs, &o)
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	a.resolve(&o)
	tree, err := a.treeOf(&o)
	if err != nil {
		return err
	}

	o.require = o.checks
	if _, err := a.verify(tree, &o); err == nil {
		a.logf("tree %s already attested, skipping checks", tree)
		if !a.notesPublished(o.remote, o.notesRef) {
			if err := a.pushNotes(o.remote, o.notesRef); err != nil {
				a.logf("WARNING %v; CI will run checks", err)
			}
		}
		return nil
	}
	if o.key == "" || o.identity == "" {
		a.logf("attest.key or attest.identity not set; pushing without attestation (CI will run checks)")
		return nil
	}

	work, err := os.MkdirTemp("", "attest-run-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	if err := a.extract(tree, work); err != nil {
		return err
	}
	a.logf("running %q for tree %s", o.checkCmd, tree)
	if err := a.check(work, o.dir, o.checkCmd); err != nil {
		return fail(exitInvalid, "checks FAILED for tree %s (%v); push blocked (git push --no-verify skips this)", tree, err)
	}

	o.module, o.engine = a.daggerInfo(tree, o.dir)
	if err := a.sign(tree, &o); err != nil {
		a.logf("WARNING %v; pushing without attestation (CI will run checks)", err)
		return nil
	}
	a.logf("signed tree %s as %s", tree, o.identity)
	if err := a.pushNotes(o.remote, o.notesRef); err != nil {
		a.logf("WARNING %v; CI will run checks", err)
	}
	return nil
}

// check runs cmd in dir of the extracted tree. The extract root becomes an
// empty git repo so tools that look for the repo root (Dagger) stop there.
func (a *app) check(root, dir, cmdline string) error {
	env := cleanEnv()
	init := exec.CommandContext(a.ctx, "git", "init", "--quiet", root) //nolint:gosec // G204: fixed program, arguments are not shell-interpreted
	init.Env = env
	if out, err := init.CombinedOutput(); err != nil {
		return fmt.Errorf("git init: %w: %s", err, out)
	}
	cmd := exec.CommandContext(a.ctx, "sh", "-c", cmdline) //nolint:gosec // G204: the check command is the user's own config
	cmd.Dir = filepath.Join(root, filepath.FromSlash(dir))
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = a.stderr, a.stderr
	return cmd.Run()
}

// extract writes `git archive <tree>` into dst: the committed tree only.
func (a *app) extract(tree, dst string) error {
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	cmd := exec.CommandContext(a.ctx, "git", "archive", "--format=tar", tree) //nolint:gosec // G204: fixed program, arguments are not shell-interpreted
	cmd.Dir = a.dir
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	xerr := untar(root, tar.NewReader(out))
	_, _ = io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("git archive %s: %w: %s", tree, err, errb.String())
	}
	return xerr
}

func untar(root *os.Root, tr *tar.Reader) error {
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.FromSlash(h.Name)
		switch h.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(name, 0o755)
		case tar.TypeReg:
			err = writeFile(root, name, h.FileInfo().Mode().Perm(), tr)
		case tar.TypeSymlink:
			if err = root.MkdirAll(filepath.Dir(name), 0o755); err == nil {
				err = root.Symlink(h.Linkname, name)
			}
		}
		if err != nil {
			return fmt.Errorf("extract %s: %w", h.Name, err)
		}
	}
}

func writeFile(root *os.Root, name string, perm os.FileMode, r io.Reader) error {
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
