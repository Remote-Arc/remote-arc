# Security

RemoteArc lets AI clients work on real computers. Access is split into separate
credentials, checked by the cloud service on every call and checked again on
the computer itself.

## How access is separated

1. **Your Dashboard sign-in** (Google, Sign in with Apple or passwordless email sign-in) is for you alone.
2. **An OAuth 2.1 grant** lets one AI client, such as ChatGPT, act for you. You can revoke it without touching your computers.
3. **A per-computer credential** lets one paired computer connect. Removing a computer stops it before its next call.
4. **The cloud service** checks the account, the client's grant and the computer's permissions on every call, and forwards a call only to that account's own computers.
5. **The computer's permissions** decide which RemoteArc tools it offers at all.
6. **Trusted Write Locations** keep supported file changes inside the folders you choose.
7. **Approvals** pause a supported change outside those folders until you allow that one change.
8. **Sensitive paths** are blocked on the computer itself, whatever was allowed elsewhere.

## Credentials

- Computer credentials are random and kept only as one-way hashes.
- Sign-in sessions use secure cookies that page scripts cannot read.
- OAuth authorization codes are short-lived and single-use. Access tokens are short-lived, and refresh tokens change each time they are used.
- Sign-in and payment keys are kept out of source code.
- A computer you remove is refused before its next call, even if its connection has not closed yet.

## Local permissions

A newly paired computer is **Read only**, however it was paired: from the Dashboard,
from the command line or by the desktop app. AI can read files and list processes, and
nothing more, until the person chooses what it can do. In that step file editing and
terminal execution are switched on, limited to one trusted folder (the home folder
unless the person picks another), and take effect only when the person presses
Continue. Either can be turned off there or later. Skipping the step, closing it or a
save that fails leaves the computer Read only.

The **Edit files** preset adds file mutation plus conflict-safe Local Undo, and on
Pro and Max also desktop control (screen, mouse and keyboard) where the computer
offers it. The **Full access** preset additionally enables terminal execution. Presets are shortcuts;
the underlying policy remains a per-device list of individually controllable
skills.

The Go execution core enforces a local Safety Guard before terminal commands run (the TypeScript runtime is retired).
Safety Guard 2.0 resolves where a delete would actually land, following the real
shell's quoting, nested shells, scripts, `cd`, variables, wildcards and pipelines
from the command's working directory. It inspects text that runs, such as a
heredoc fed to a shell or a script the command executes, and not text that is
only written or read, such as a quoted heredoc saved to a file. It refuses deletes of drive and share
roots, home and personal folders, system folders, credential stores and the
Undo store. It also refuses delete targets it cannot resolve unambiguously.
Disk formatting, raw-disk overwrite and fork bombs stay blocked. Machine
shutdown and restart are blocked unless the computer's owner allows them for
that computer in the Dashboard; that switch is off by default. Narrow cleanup such as `node_modules` or temp folders stays allowed, and
normal development commands do not become an approval workflow. Like the other
local checks, it is defense in depth, not a sandbox.

Trusted Write Locations and Sensitive Path Policy are enforced again inside the
native execution core immediately before filesystem operations. Ordinary
non-sensitive read-only operations may inspect files outside Trusted Write
Locations. Supported file mutations are resolved to their real path and must
stay inside a trusted folder unless you approved that change. Sensitive paths
remain an independent boundary.

Neither preset is a full operating-system sandbox. Once terminal execution is
enabled, commands can access resources with the permissions of the local OS
user. When Trusted Write Locations exist, RemoteArc requires terminal calls to
provide an in-scope working directory, but this does not prevent the shell
command from referencing another absolute path, credential, child process or
external service.

## Local Undo

Before supported `write_file` and `edit_block` operations, RemoteArc stores
the previous file state under `~/.remotearc/undo` on the device. Snapshots are
not uploaded to RemoteArc Cloud.

Undo verifies that the file still matches the state produced by the RemoteArc
edit before restoring it. If the file changed again afterward, automatic undo is
refused rather than overwriting newer work.

Local Undo does not cover external side effects such as deployments, package
publishes, network calls, or remote database mutations.

The dashboard retrieves undo metadata from the device only on demand. Undo
history and snapshot contents are not kept in the cloud. Each computer's
trusted folders and protected paths are saved with your account. A pending
approval keeps only what ties your decision to that one request, and is
removed soon after you decide.

## Work that keeps running

Tasks and goals outlive the MCP request or chat that creates them, so their authority is separated from ordinary request-time computer access. Deterministic automations use `automation:read` / `automation:write`; adaptive Agent Goals additionally require `agent:write`. Holding `computer:write` alone does not authorize a client to leave persistent or self-directed work behind.

At creation time a deterministic automation stores its explicit trigger and action plan. An Agent Goal instead stores the objective, success criteria, approved tool set, optional deterministic verification command, iteration/expiry limits, target device, and a snapshot of that device's permission policy. The planner may choose different next actions only inside that frozen tool/policy boundary. Each future device execution still passes through device ownership, revocation, allowed-tool and local path-policy checks.

Unattended automations do not enter a mid-run approval queue. A task whose computer is offline waits and resumes after it reconnects. If a deterministic long task loses track of a running process after the local agent restarts, it restarts that attempt by default; you can choose to fail instead for commands that must never be retried. Agent Goals do not blindly rerun the lost command: they record that the outcome is unknown, look at the current state again, and let the planner choose the next approved action. If the device security policy itself changes, execution stops and records the policy change instead of waiting for approval or inheriting a different trust boundary.

Condition watches use a secret URL, of which only a one-way hash is kept. Treat the URL like a password. A GitHub condition may merge a pull request only with an explicit permission for that account, installation and repository.

Task contracts, commands, trigger details, run status and short error and decision summaries are stored with your account. Agent Goals also keep factual working memory, short observations and completion evidence so they can continue. Observations can contain file contents and captured command output, and a pending source decision can contain the proposed edit until it is used. This is separate from the metadata-only operational audit, so it must not be described as zero task-content retention.

A goal is scoped to its account and, when created through MCP, to that AI client. When a step's outcome is unknown after an interruption, it inspects the current state instead of repeating the step. Cancelling or pausing stops further steps before cleanup. RemoteArc does not claim exactly-once effects on the computer across an interrupted network call.

Task events sent to an MCP client go only to HTTPS callbacks, are signed in the Standard Webhooks format, carry stable event IDs, are retried a limited number of times, and stop when the client's access is revoked.

Per-device task permissions are checked when creating and executing work;
disabling one cancels affected active tasks. Keeping awake requires both device
permission and task opt-in. Task-scoped helpers expire unless the task renews
them, and pause, cancel or completion releases them. The helper prevents idle
sleep on supported awake devices; it cannot power on a shut-down computer.

A background agent configured to start at login can keep reconnecting while the computer is awake. RemoteArc does not claim that a sleeping, powered-off or network-disconnected computer remains online.

## What leaves your computer

[What the Agent sends to the cloud](./docs/agent-data-flow.md) lists everything the Agent sends, when and where, with the source files that do it. In short: it sends the computer's name, platform, version, a hardware summary, free resources and a hashed machine identifier to stay online, and sends your files, screen or command output only as the answer to a call that asked for them.

## Reporting a vulnerability

Report it privately through [remotearc.app/support](https://remotearc.app/support) or to support@remotearc.app. Do not publish credentials, private machine data or working exploits in a public issue.
