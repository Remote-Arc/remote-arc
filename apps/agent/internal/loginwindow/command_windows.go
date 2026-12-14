//go:build windows

package loginwindow

import (
	"context"
	"errors"
	"io"
)

// Command explains that the login window helper is for macOS.
func Command(context.Context, []string, io.Reader, io.Writer) error {
	return errors.New("the login window helper is for macOS")
}
