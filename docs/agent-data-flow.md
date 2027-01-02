# What the Agent sends to the cloud

This page lists everything the RemoteArc Agent sends off your computer, when it
sends it and where it goes. It is written from the Agent's source in this
repository (`apps/agent` and `packages/execution-core`), and each section names
the files to read if you want to check it yourself. Paths below are relative to
`apps/agent/internal/` unless they say otherwise.

In short:

- The Agent connects outward to RemoteArc's cloud service and opens no inbound
  port.
- Without a request from you or your AI client, it sends only what identifies
  the computer and shows it is online: its name, platform, version, hardware
  summary, free resources and a hashed machine identifier.
- Your files, screen, command output and browser pages leave the computer only
  as the answer to a call that asked for them, under the permissions you set
  for that computer.
- There is no analytics, crash reporting or telemetry service in the Agent.

## Where it connects

| Destination                                                 | What for                                      | When                             |
| ----------------------------------------------------------- | --------------------------------------------- | -------------------------------- |
| `mcp.remotearc.app` (HTTPS and WebSocket)                   | Pairing, presence, tool calls, file transfers | While the Agent runs             |
| Realtime video service, through `stun.cloudflare.com`       | Live Desktop video                            | Only while you watch a live view |
| `remotearc.app` and GitHub `Remote-Arc/remote-arc` releases | Downloading an Agent update and its checksums | Only when an update is started   |

The address of the cloud service is in `packages/execution-core/config/config.go`.
Every request after pairing carries the computer's own credential as a Bearer
token (`agent/client.go`, `agent/transfers.go`). HTTP redirects are not
followed, and TLS certificate checks are never turned off. The Agent uses
`https://` and `wss://` with the default address; it also accepts a plain
`http://` address you configure yourself, for local development.

## Pairing

`agent/pair.go`. When you pair a computer, the Agent sends:

- the computer's hostname (as its name and as its hostname)
- its platform (`windows`, `darwin` or `linux`) and processor architecture

It then asks every few seconds whether you approved the pairing, sending only
the one-time pairing code and secret the service gave it. Once you approve, it
receives the computer's id and credential and saves them in
`~/.remotearc/config.json` (or under `$REMOTEARC_HOME`), readable only by your
user account. The cloud keeps only a one-way hash of the credential.

## Staying online

### Presence (`hello`)

`agent/agent.go`, `agent/system_facts.go`, `agent/capacity.go`. The Agent keeps
one WebSocket open to the service and sends a `hello` when it connects, every
30 seconds, and when its own state changes. It contains:

- **The computer:** its id, name, hostname, platform, architecture and Agent
  version.
- **The Agent's own state:** its process id, whether it runs in the background
  and under which service, whether work is paused, and when this connection
  started.
- **What it can do:** the names of the tools this computer offers, given its
  permissions, and why desktop control is unavailable if it is (for example,
  Wayland or WSL).
- **A system summary**, read once per start: operating system name and version,
  processor model, number of cores and boot time. It includes no serial
  numbers, user names or network details.
- **Free resources**, sampled at most every 50 seconds: processor use, total
  and available memory, each local disk's size and free space, battery state,
  and how many processes the Agent is running. The service uses these to choose
  a computer for work.
- **A machine hash** (next section).

A computer counts as online as soon as its connection opens, a moment before
its first `hello` says what it can do. A tool call that arrives in that gap
waits for the first `hello` — up to five seconds, woken by the `hello` itself,
not by polling — and is then checked against what the `hello` said (paused,
the tools it offers) exactly as a later call is. If no `hello` comes in time,
the call is refused unsent with a plain "just connected, try again in a few
seconds"; it is never answered as though the computer lacked the tool or ran
an old Agent. A connection that closes while a call waits ends the wait at
once, and the call is answered as for a computer that is offline.

### Machine hash

`machineid/`. The Agent reads the operating system's machine identifier
(`IOPlatformUUID` on macOS, `/etc/machine-id` on Linux, `MachineGuid` on
Windows) and sends only a SHA-256 hash of it, prefixed with a fixed RemoteArc
label. The raw identifier never leaves the computer. The service uses the hash
so that a free trial is given once per computer. Because the label is the same
for everyone, the same computer always gives the same hash: it identifies the
computer to RemoteArc without revealing the original identifier.

### Heartbeat

`agent/agent.go`. Every 15 minutes, and after you change its background
settings, the Agent also sends an HTTPS heartbeat with three values: whether
background running is on, whether this process is the background one, and the
name of the background service.

## Answers to tool calls

`agent/agent.go`, `packages/execution-core/execution/`. When your AI client or
Arc calls a tool on this computer, the call arrives on the WebSocket and the
Agent sends back one `result`. That answer is the only way your data leaves the
computer, and it holds what that call asked for:

- **Files and folders:** contents, listings and file details, within the
  folders and permissions you set.
- **Commands:** a command's output and exit status. The process list hides
  arguments that look like credentials (`--token=…`, `password=…`,
  `Bearer …`), and a secret passed to a command through RemoteArc's secret
  prompt is shown as `[secret]` in its output. Other output is sent as the
  command printed it.
- **Desktop control:** screenshots, with the windows of password managers and
  security prompts painted over, and nothing at all if the screen locks during
  the capture (`desktop/`).
- **Browser Runner:** page text and structure. Values of password, one-time
  code, card and CAPTCHA fields are never read, and the Agent does not read the
  browser's cookies or storage (`browserrunner/page.js`). A CAPTCHA may be sent
  as a small clipped image so you can solve it.
- **Coding-agent sessions:** `list_agent_sessions` sends session details only:
  which agent, its working folder, the session's last activity, and the
  repository's branch, commit and changed-file count. It sends no conversation
  text (`agent/agent_sessions.go`).
- **The Agent's log:** `agent_execution_log` sends the last lines of the
  Agent's local event log, which records tool names, durations and error kinds,
  never arguments or file contents (`journal/`). An error about a file is
  recorded without the file's name, and your home folder is written as `~`
  (`journal/reason.go`).

If a call fails, the error message is sent back as the operating system or
tool wrote it.

### Secrets

`packages/execution-core/secrets/`, `agent/agent_secrets.go`. When you type a
secret for a task, it is encrypted for this computer before it reaches the
cloud. The service only ever carries the encrypted value, and the plain value
exists only in this computer's memory. A secret you ask RemoteArc to remember
is stored encrypted to this computer's own key. Passwords in the Agent's vault
stay on the computer (Windows DPAPI, macOS Keychain or a file only you can
read) and are never returned to the AI (`vault/`).

## Agent Orchestration

`codingagent/`. When you start a coding agent such as Claude Code from
RemoteArc, the Agent streams that agent's output to the service so you can
follow it in the Dashboard: every line it prints, which includes its messages,
the tools it ran and anything those tools printed. When it ends, the Agent adds
the exit code and the last 4,000 bytes of its error output. This is sent as
written. The coding agent's own traffic to its AI provider is its own and does
not pass through RemoteArc.

## File transfers

`agent/transfers.go`, `packages/execution-core/execution/transfer.go`. When you
send a file to or from this computer, its bytes go over HTTPS in parts, with
its size and SHA-256 checksum. At the end the Agent reports whether the
transfer worked, any error, and the path it used on this computer.
Unfinished transfers resume when the Agent starts.

## Live views

`desktop/`, `desktopvideo/`, `browserrunner/`. While you watch this computer's
desktop or a Browser Runner window, the Agent sends:

- still frames, cursor position and control state over its WebSocket
- or video over WebRTC to RemoteArc's realtime video service, with only the
  connection set-up passing through the WebSocket

The desktop view masks the same protected windows as screenshots. Connecting
video asks `stun.cloudflare.com` for the computer's public address, as WebRTC
does. Nothing is sent when no one is watching.

## Approvals

`agent/approvals.go`. When a change needs your approval and you answer it in
the terminal, the Agent fetches pending approvals and sends your decision:
allow once, allow for 10 minutes, always allow this folder, or deny.

## Updates

`agent/update.go`. The Agent does not check for updates on its own. When you
start an update from the Dashboard, it downloads the new version from
`remotearc.app` or from this repository's GitHub releases, and checks it
against the checksums published there. These downloads carry no credential or
information about the computer.

## What stays on the computer

- The Agent's control endpoint listens on `127.0.0.1` only (`control/`).
- Setting up AI clients and MCP registration only edit local configuration
  (`claudesetup/`, `codexsetup/`, `mcpregistration/`, `onboarding/`).
- Local Undo history, the event log and the reasons the Agent stopped stay in
  local files until a tool call asks for them.
- Important files that a command deletes stay in `~/.remotearc/deleted` for 7 days
  (`packages/execution-core/kept`). Their content is never sent. The paths that the
  command named, with numbers and sizes, are sent when the owner opens the list in
  the Dashboard or an app; the service passes them on and stores nothing.
- The Browser Runner controls its browser over `127.0.0.1`.

## The desktop app

`apps/desktop/src-tauri`. The desktop app's system layer starts and stops this
computer's Agent and talks to it over `127.0.0.1`. It keeps your sign-in in the
operating system's credential store, and its window may call only RemoteArc's
own sign-in and API addresses (`capabilities/default.json`). Its screens load
and save your account's data through the same service as the Dashboard.

## Changing this page

This page describes the code in this repository. A change to the Agent that
sends something new, or sends it somewhere new, updates this page in the same
change.
