package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func (a *app) git(stdin []byte, args ...string) ([]byte, error) {
	return a.gitEnv(nil, stdin, args...)
}

func (a *app) gitEnv(env []string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(a.ctx, "git", args...) //nolint:gosec // G204: fixed program, arguments are not shell-interpreted
	cmd.Dir = a.dir
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.Bytes(), nil
}

func (a *app) gitLine(args ...string) (string, error) {
	b, err := a.git(nil, args...)
	return strings.TrimSpace(string(b)), err
}

// config reads one git config value, or "" when it is unset.
func (a *app) config(key string, extra ...string) string {
	args := append([]string{"config"}, extra...)
	v, err := a.gitLine(append(args, "--get", key)...)
	if err != nil {
		return ""
	}
	return v
}

// cleanEnv drops the variables git sets for hooks, so commands run in an
// extracted tree do not act on the repository the hook runs in.
func cleanEnv() []string {
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
		"GIT_COMMON_DIR": true, "GIT_PREFIX": true, "GIT_NAMESPACE": true,
		"GIT_QUARANTINE_PATH": true, "ATTEST_INNER_PUSH": true,
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			env = append(env, kv)
		}
	}
	return env
}
