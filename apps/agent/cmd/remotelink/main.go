package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/beforelogin"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/cli"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/loginwindow"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/stopreason"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == execution.WatchArgument {
		// This process watches one background command (execution/process_watcher.go).
		os.Exit(execution.Watch(os.Stdin, os.Stdout))
	}
	ctx, stop := stopreason.Notify(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	run := func() error { return cli.Main(ctx, os.Args[1:], version, os.Stdin, os.Stdout, os.Stderr) }
	if len(os.Args) > 1 && os.Args[1] == "login-window" {
		// The macOS login window helper (internal/loginwindow): installed with
		// sudo, then started by launchd at the login window.
		run = func() error { return loginwindow.Command(ctx, os.Args[2:], os.Stdin, os.Stdout) }
	}
	if len(os.Args) > 1 && os.Args[1] == "before-login" {
		// The owner's Agent before they sign in at a Mac (internal/beforelogin),
		// started by launchd at boot as their account.
		run = func() error { return beforelogin.Command(ctx, version) }
	}
	if e := run(); e != nil && !errors.Is(e, context.Canceled) {
		fmt.Fprintln(os.Stderr, "Remote Arc: "+e.Error())
		os.Exit(1)
	}
}
