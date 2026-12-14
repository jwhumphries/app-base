// Command attest signs and verifies check attestations stored as git notes on
// tree objects. See README.md.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	a := &app{
		ctx:    ctx,
		dir:    ".",
		getenv: os.Getenv, //nolint:forbidigo // a CLI reads ATTEST_* from its environment
		stdout: os.Stdout,
		stderr: os.Stderr,
		now:    time.Now,
	}
	code := a.main(os.Args[1:])
	stop()
	os.Exit(code) //nolint:forbidigo // only main exits
}
