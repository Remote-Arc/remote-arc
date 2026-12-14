//go:build !darwin && !windows

package loginwindow

import (
	"context"
	"errors"
	"io"
)

var errMacOnly = errors.New("the login window helper is for macOS")

func install(context.Context, io.Writer) error { return errMacOnly }
func uninstall([]string, io.Writer) error      { return errMacOnly }
func serve(context.Context) error              { return errMacOnly }

func runningApp() (string, error) { return "", errMacOnly }
