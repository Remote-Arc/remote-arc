package agent

import (
	"context"
	"slices"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// startCoreWork continues what the Core was doing when the Agent stopped, and
// keeps the store of deleted files in order while the Agent runs.
func (a *Agent) startCoreWork(ctx context.Context) {
	a.resumeTransfers()
	go execution.KeepTidy(ctx)
}

// callCore runs a tool of the Core, or answers the owner about deleted files. The
// Relay sends those requests for the Dashboard and the apps, never for an AI. The
// Core refuses them, so that an AI on this computer has no way to them either.
func (a *Agent) callCore(ctx context.Context, tool string, args map[string]any, p protocol.Policy) (protocol.Result, error) {
	if slices.Contains(execution.OwnerDeletedFilesTools, tool) {
		answer, err := a.Core.OwnerDeletedFiles(ctx, tool, args)
		if err != nil {
			return protocol.Result{}, err
		}
		return protocol.TextResult(answer), nil
	}
	return a.Core.Call(ctx, tool, args, p)
}
