# Background recovery and the attached terminal

User requirement (2026-10-05): enabling background recovery must retain the
current terminal, operation history and logs. Process recovery is separate from
the Agent's existing Relay reconnect/backoff and ping watchdog.

## Defects found in 0.4.3

- The CLI returns after observing an installed service, without verifying a live
  process. Dashboard enable also exits the foreground process after replying.
- Windows Run registration starts once at login; it does not supervise crashes.
- macOS reloads a healthy launchd job with bootout/bootstrap on each CLI launch.
  Reload can race or terminate the connection handling a Dashboard request.
- macOS PID/state expressions contain literal escaped backslashes rather than
  regex word boundaries. Plist existence is mistaken for enabled recovery.
- A running background connection and an autostart switch describe different
  things; a false switch may coexist with a live process.

## Default on (2026-11-23)

Background recovery is on by default. A normal launch of the Go Agent whose
configuration has never recorded a choice turns it on and installs the user
service, whatever starts it: npx, a native binary or a desktop client without a
terminal. A choice made in Dashboard or with `--no-background` is saved and
kept; `--foreground` and the background worker never change it. When no service
can be installed (for example in a container), the choice stays unrecorded and
the Agent says the computer goes offline when it exits.

The pairing page has no switch for it. It shows the background connection's
state, read only after the Agent's hello (the Relay lists a device as online
when its socket opens, before the hello, and a poll in that gap used to turn
the default off). Finishing setup turns it on for an Agent that did not turn it
on itself; when that fails, setup still finishes and the next step says the
computer goes offline when the terminal closes. It is turned off in Devices.

## Implementation contract

1. Normal `npx remotearc` stays attached. Enable/disable does not terminate a
   foreground Agent. When another updated Agent owns execution, the terminal
   follows the local event journal and still offers approvals.
2. One local execution lease per paired installation prevents foreground and
   background runtimes from splitting process handles. The daemon waits while
   another owner is healthy, then acquires the lease after graceful release or
   a bounded stale interval following a kill. Compromised owners fail closed.
3. macOS/Linux use user services to supervise a waiting/active daemon. Enable is
   idempotent and never unloads a healthy job. On Linux, Enable also turns on
   systemd linger, without which logind stops the user service at the last
   logout. A refused `enable-linger` does not fail Enable; Status reports
   `linger: false` with the `sudo loginctl enable-linger <user>` command. Windows login starts a hidden
   supervisor, which restarts its child after unexpected termination with bounded
   backoff; a second supervisor cannot duplicate the first.
4. Configuration, live supervisor and Relay presence are displayed separately.
   Enable succeeds only after a live supervisor is observed. Failed installation
   reports its OS error and preserves the foreground connection.
5. Turning recovery off removes future startup/recovery but preserves current
   execution. Explicit Stop additionally stops the background worker. Service
   disable occurs before a worker exits so the supervisor does not resurrect an
   intentionally stopped worker.
6. Updated Agents publish verified local recovery state in hello metadata, and
   refresh it periodically and after a setting change. Old clients retain their
   compatibility path; the new semantics require the updated CLI.

7. A Mac's user service is a LaunchAgent, which macOS starts only once its
   user signs in, and FileVault (which turns off automatic sign-in) leaves a
   restarted Mac at its login window. `sudo remotelink login-window install`,
   run from the user's account (each account that shares the Mac runs it for
   itself, or sets it up from Live Desktop's Restart card, where the Agent
   runs the same command with the password the owner enters there and turns
   recovery on), therefore also installs a LaunchDaemon,
   `app.remotearc.agent.before-login.<uid>`, that launchd starts at boot as
   that account (never root). It runs `remotelink before-login`
   (`internal/beforelogin`): while the account has no window server session
   it runs the ordinary `--agent` worker, which takes the execution lease as
   any worker does and returns at once while recovery is off, so this service
   follows the same switch. When the account signs in, it stops that worker
   a few seconds later (so the answer to a sign-in from Live Desktop goes
   out), and the LaunchAgent's worker, waiting on the lease, takes over. It
   writes its own log, `~/.remotearc/logs/before-login.log`, as the account.
   It runs from the login window helper's copy of the app, and while it runs
   its worker it keeps that copy at the account's installed Agent version,
   restarting itself after an update (`docs/live-computer.md`).
   `login-window uninstall` removes it for the account that runs it, and
   `--all` for every account. Live Desktop's side of this is in
   `docs/live-computer.md` ("The login window after a restart").

This does not provide power-on, wake-from-sleep, persistence of in-memory process
handles across an Agent crash, or restoration after logout without OS support.
Existing durable task recovery remains responsible for task-level continuation.
All concurrent local Agent instances must be updated to participate in the lease.

## Validation and delivery

Use mocked OS commands to cover macOS repeat enable/bootstrap failure/PID
parsing and Windows supervisor confirmation. Use real child processes and local
leases to cover exclusion, graceful handoff, killed-owner recovery, journal
observation and supervisor restart/disable. Run these on CI's native OS matrix,
alongside repository CI, automation integration and standalone bundle smoke.
Real macOS launchctl acceptance remains pending unless it is observed directly.
Deliver as a Draft PR; no package publication or production deployment here.

Local Windows acceptance passed: native hidden Start-Process returns while its child remains live; the PID query requires the configured Node executable followed by the actual bundle and role arguments and excludes Node eval processes that only mention them. The Agent child uses native file descriptors for logs rather than PowerShell redirection, whose launcher had waited until the child exited. Copied standalone CLI acceptance runs outside the package tree with an isolated home, stays attached, executes a real tool and lets a second terminal follow its journal without another execution socket.

macOS launchd and Linux systemd enable/disable/PID and path quoting are mocked here. CI runs native child/lease/bundle tests on all three OSes; these do not install user services. Real launchctl/service installation and actual login recovery remain separate acceptance items.

The killed-owner test launches Node directly with the tsx import hook and verifies the lease holder's PID. Running the tsx CLI wrapper and killing it left its Unix child holding the lease and stdout pipe, stalling the first Linux/macOS CI attempt. Test jobs have explicit timeouts; this is a test-harness fix, separate from production supervision.
