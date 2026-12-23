# Execution Core

This module is part of the **Remote Arc monorepo**. It is not independently published or licensed as a separate open-source project.

It owns the Go device runtime's filesystem and process execution, policy/path enforcement, shared tool protocol, local Undo snapshots, and atomic writes. The Agent in `apps/agent` depends on it through a local Go module replacement.

`kept` is the store for important files that a command deletes: hard links in `~/.remotearc/deleted`, apart from the edits in `~/.remotearc/undo`, because earlier releases remove what they find there beyond 200 MB. `execution/deleted_files.go` keeps files before a command runs and settles them when it has ended; `execution/deletes.go` has what the deletion guard says the command deletes. Several processes may use this store at once; it has a lock for each command.

`homefolders` is the one place that says where the computer keeps Desktop, Documents and the other folders of the user's home, which OneDrive, the user or a Linux desktop in another language may have moved. Ask it instead of joining the name to the home folder.

## Compatibility constraints

- Keep the `~/.remotearc` configuration and Undo snapshot paths unchanged, including `REMOTEARC_HOME` handling.
- Preserve the existing JSON tool definitions, safety guards, wire protocol, execution log behavior, and file/Undo formats.
- Run `pnpm test:device` at repository root. It runs Go Core formatting, vet and race tests, Agent tests, Agent integration tests, MCP smoke, and recovery tests.
- `execution/tools.json`, `tool_modes.json` and `guards.json` are maintained by hand and are the source of truth for the tool contract. `pnpm docs:tools` generates the public tool reference from them.

The initial extraction intentionally moves shared configuration, protocol and policy packages with the core to avoid changing runtime semantics. Any future decoupling of device pairing/configuration must be a separate, explicitly tested change.

## Standalone Go development

```sh
cd packages/execution-core
go test ./...
go vet ./...
```

Import `github.com/Remote-Arc/remote-arc/packages/execution-core/execution`
and construct `execution.New(mode)`. The module has no Agent, Relay or Node
runtime dependency. RA home/config conventions remain part of this compatibility
API. One Core owner serializes mutations; independent processes must not share
an Undo store without external coordination.
