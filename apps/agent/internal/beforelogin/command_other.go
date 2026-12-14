//go:build !darwin

package beforelogin

import (
	"context"
	"errors"
)

// Command runs `remotelink before-login`, which only a Mac has: Linux
// starts the Agent at boot with systemd lingering, and Windows signs in by
// itself where Restart is offered.
func Command(context.Context, string) error {
	return errors.New("before-login runs only on a Mac")
}
