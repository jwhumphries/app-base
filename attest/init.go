package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const defaultKeyPath = "~/.ssh/attest_ed25519"

func (a *app) initCmd(args []string) error {
	var o options
	fs := a.flags("init", &o)
	fs.StringVar(&o.key, "key", "", "public key to list in allowed_signers (default: git config attest.key)")
	fs.StringVar(&o.identity, "identity", "", "principal for allowed_signers (git config attest.identity, user.email)")
	fs.StringVar(&o.allowedPath, "allowed-path", "", "allowed_signers path in the working tree (default <dir>/"+allowedFile+")")
	fs.BoolVar(&o.write, "write", false, "append the allowed_signers line to the file in the working tree")
	if err := fs.Parse(args); err != nil {
		return usageErr(err)
	}
	a.resolve(&o)
	identity := first(o.identity, "you@example.com")

	pubLine := fmt.Sprintf("$(cat %s.pub)", defaultKeyPath)
	if o.key != "" {
		b, err := os.ReadFile(pubPath(o.key))
		if err != nil {
			return fail(exitError, "read public key: %v", err)
		}
		pubLine = strings.TrimSpace(string(b))
	}
	line := fmt.Sprintf("%s namespaces=%q %s", identity, o.namespace, pubLine)

	a.print(fmt.Sprintf(`# 1. Create a dedicated ed25519 key for this machine (once):
ssh-keygen -t ed25519 -C "attest $(hostname -s)" -f %[1]s

# 2. Add it to the macOS ssh-agent; the keychain keeps the passphrase:
ssh-add --apple-use-keychain %[1]s

# 3. Sign through the agent from this repo (repo-local config):
git config attest.key %[1]s.pub
git config attest.identity %[2]s

# 4. Commit this line to %[3]s on main; CI trusts main's copy only:
%[4]s
`, defaultKeyPath, identity, o.allowedPath, line))

	if !o.write {
		return nil
	}
	if o.key == "" {
		return fail(exitError, "--write needs --key or git config attest.key")
	}
	return a.appendSigner(o.allowedPath, line)
}

func pubPath(key string) string {
	if strings.HasSuffix(key, ".pub") {
		return key
	}
	return key + ".pub"
}

func (a *app) appendSigner(rel, line string) error {
	top, err := a.gitLine("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	p := filepath.Join(top, filepath.FromSlash(rel))
	old, err := os.ReadFile(p) //nolint:gosec // G304: path inside the repo, from the user's flags
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for l := range strings.SplitSeq(string(old), "\n") {
		if strings.TrimSpace(l) == line {
			a.logf("%s already lists this key", rel)
			return nil
		}
	}
	if len(old) > 0 && !bytes.HasSuffix(old, []byte("\n")) {
		old = append(old, '\n')
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { //nolint:gosec // G301: a directory in the working tree
		return err
	}
	if err := os.WriteFile(p, append(old, line+"\n"...), 0o644); err != nil { //nolint:gosec // G306: a committed, public file
		return err
	}
	a.logf("added %s to %s; commit it on main", identity(line), rel)
	return nil
}

func identity(line string) string {
	id, _, _ := strings.Cut(line, " ")
	return id
}
