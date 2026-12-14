package main

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (a *app) sign(tree string, o *options) error {
	if o.key == "" {
		return fail(exitError, "no signing key: pass --key, set ATTEST_KEY or git config attest.key")
	}
	if o.identity == "" {
		return fail(exitError, "no identity: pass --identity or git config attest.identity")
	}
	st := statement{
		Tree:   tree,
		Checks: o.checks,
		Module: o.module,
		Engine: o.engine,
		Time:   a.now().UTC().Format(timeLayout),
		Signer: o.identity,
	}
	tmp, err := os.MkdirTemp("", "attest-sign-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	file := filepath.Join(tmp, "statement")
	if err := os.WriteFile(file, st.bytes(), 0o600); err != nil {
		return err
	}
	cmd := exec.CommandContext(a.ctx, "ssh-keygen", "-Y", "sign", "-n", o.namespace, "-f", o.key, file) //nolint:gosec // G204: fixed program, arguments are not shell-interpreted
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return fail(exitError, "ssh-keygen sign with %s failed: %s", o.key, oneLine(errb.String(), err))
	}
	sig, err := os.ReadFile(file + ".sig") //nolint:gosec // G304: our own temp file
	if err != nil {
		return err
	}
	note := append(st.bytes(), sig...)
	// hash-object + notes add -C stores the bytes as they are; -m/-F would run stripspace.
	blob, err := a.git(note, "hash-object", "-w", "--stdin")
	if err != nil {
		return err
	}
	_, err = a.git(nil, "notes", "--ref="+o.notesRef, "add", "-f", "-C", strings.TrimSpace(string(blob)), tree)
	return err
}

func (a *app) allowedSigners(o *options) ([]byte, string, error) {
	if o.allowedFile != "" {
		b, err := os.ReadFile(o.allowedFile)
		if err != nil {
			return nil, "", fail(exitError, "read allowed signers: %v", err)
		}
		return b, o.allowedFile, nil
	}
	src := o.allowedFrom + ":" + o.allowedPath
	b, err := a.git(nil, "cat-file", "blob", src)
	if err != nil {
		return nil, "", fail(exitError, "no %s at %s", o.allowedPath, o.allowedFrom)
	}
	return b, src, nil
}

func hasSigners(b []byte) bool {
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l != "" && !strings.HasPrefix(l, "#") {
			return true
		}
	}
	return false
}

func (a *app) verify(tree string, o *options) (statement, error) {
	allowed, src, err := a.allowedSigners(o)
	if err != nil {
		return statement{}, err
	}
	if !hasSigners(allowed) {
		return statement{}, fail(exitError, "no signers in %s", src)
	}
	blob, err := a.gitLine("notes", "--ref="+o.notesRef, "list", tree)
	if err != nil || blob == "" {
		return statement{}, fail(exitMissing, "MISSING: no attestation for tree %s", tree)
	}
	note, err := a.git(nil, "cat-file", "blob", blob)
	if err != nil {
		return statement{}, err
	}
	invalid := func(format string, args ...any) error {
		return fail(exitInvalid, "INVALID: "+format, args...)
	}
	stmt, sig, err := splitNote(note)
	if err != nil {
		return statement{}, invalid("%v", err)
	}
	st, err := parseStatement(stmt)
	if err != nil {
		return statement{}, invalid("%v", err)
	}

	tmp, err := os.MkdirTemp("", "attest-verify-")
	if err != nil {
		return statement{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	allowedPath, sigPath := filepath.Join(tmp, "allowed_signers"), filepath.Join(tmp, "sig")
	if err := os.WriteFile(allowedPath, allowed, 0o600); err != nil {
		return statement{}, err
	}
	if err := os.WriteFile(sigPath, sig, 0o600); err != nil {
		return statement{}, err
	}
	cmd := exec.CommandContext(a.ctx, "ssh-keygen", "-Y", "verify", "-f", allowedPath, "-I", st.Signer, "-n", o.namespace, "-s", sigPath) //nolint:gosec // G204: fixed program, arguments are not shell-interpreted
	cmd.Stdin = bytes.NewReader(stmt)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return statement{}, invalid("signature check failed for %q: %s", st.Signer, oneLine(out.String(), err))
	}
	if st.Tree != tree {
		return statement{}, invalid("statement is for tree %s, not %s", st.Tree, tree)
	}
	if o.module != "" && st.Module != o.module {
		return statement{}, invalid("module %s, expected %s", st.Module, o.module)
	}
	if c, ok := hasChecks(st.Checks, o.require); !ok {
		return statement{}, invalid("required check %q not attested", c)
	}
	return st, nil
}

func oneLine(s string, err error) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return err.Error()
	}
	return s
}
