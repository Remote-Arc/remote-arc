//go:build !windows

package loginwindow

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Usage lists the login-window commands.
const Usage = `Usage: remotelink login-window <command>
  install     Let Live Desktop show and sign in at this Mac's login window, for this account (run with sudo)
  uninstall   Stop serving this account (run with sudo); --all removes it for every account
  update      Bring a running helper up to this app's version, without sudo
  status      Say whether the helper is running now (it runs only while the login window shows)
  frame FILE  Save a picture of the login window as a PNG
  sign-in     Sign in at the login window as this account, with the password read from standard input
`

// Command runs `remotelink login-window ...`. serve is what launchd starts.
func Command(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		_, err := fmt.Fprint(out, Usage)
		return err
	}
	client := NewClient(os.Getuid())
	switch args[0] {
	case "install":
		return install(ctx, out)
	case "uninstall":
		return uninstall(args[1:], out)
	case "serve":
		return serve(ctx)
	case "status":
		version, err := client.Hello(ctx)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "The login window helper is running (protocol %d).\n", version)
		return err
	case "frame":
		if len(args) != 2 {
			return errors.New("give the file to save the picture to")
		}
		png, err := client.Frame(ctx)
		if err != nil {
			return err
		}
		return os.WriteFile(args[1], png, 0o600)
	case "update":
		app, err := runningApp()
		if err != nil {
			return err
		}
		if err := client.Update(ctx, app); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "Updated the login window helper.")
		return err
	case "sign-in":
		password, err := readPassword(in)
		if err != nil {
			return err
		}
		return client.SignIn(ctx, password)
	}
	if probeCommand != nil {
		if handled, err := probeCommand(ctx, client, args, out); handled {
			return err
		}
	}
	return fmt.Errorf("unknown login-window command %q\n%s", args[0], Usage)
}

// readPassword reads one line, keeping its spaces: they can be part of it.
func readPassword(in io.Reader) (string, error) {
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return "", errors.New("no password on standard input")
	}
	return line, nil
}
