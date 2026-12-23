//go:build !linux

package cli

import "testing"

func useStandIn(t *testing.T) { t.Fatal("there is a stand-in for systemd only") }
