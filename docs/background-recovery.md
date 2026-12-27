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

## Background commands outlive their Agent

A background command (`start_process` with `background`) of the service's Agent
has a small process of its own, its watcher: the Agent's program started with
`--watch-command` (`packages/execution-core/execution/process_watcher.go`). The
watcher starts the command, holds its output in memory (2 MB a stream, as the
Agent does), keeps its time limit and stops it. The Agent mirrors that over a
socket in `~/.remotearc/agent/run`, a folder for this account alone.

| What happens                                                                      | Background commands                                                                                     |
| --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| Another release takes over: an update, or a way back to a release that finds them | go on; the next Agent lists them under the same id, with all output                                     |
| The Agent ends without a word: a crash, or somebody kills it                      | go on, and the next Agent takes them over                                                               |
| Pause, `--stop`, a removed computer, a sign-out or shutdown, Ctrl+C               | stop, as before                                                                                         |
| The command is just starting when its Agent ends or is replaced                   | is stopped as well: its caller is not told that it runs, and may start it again                         |
| The way back is to a release before `execution.WatchersSince`                     | stop, because that release would not know of them                                                       |
| The computer is paused, or paired anew, when the next Agent starts                | what was left is stopped                                                                                |
| No Agent comes for 24 hours                                                       | the watcher stops the command                                                                           |
| Somebody ends the watcher                                                         | the command ends with it, and its result is `PROCESS_OUTCOME_UNKNOWN`                                   |
| No watcher can be started, for example without a user systemd                     | the command is the Agent's own process, as before, and an update waits for it; the Agent's log says why |

Only `stopreason.Replaced` leaves commands running (`agent/commands.go`), so a new
way to end an Agent stops them unless it says otherwise.

What stays the same:

- Taking one AI's access away and the end of a plan do not stop a command that
  already runs. Nothing new starts, and what runs can be stopped as ever. Pausing
  all AI does stop them, one by one, those that were taken over too
  (`apps/relay/src/pause/pause-stops.ts`).
- The Agent checks a command (the delete guard, the owner's approval, the plan's
  number of background tasks) before there is a watcher. A watcher gets one
  command, once, on its standard input. Whoever connects to its socket can read the
  output and stop the command, and cannot start another.
- Commands that were taken over count from before the first connection, so neither
  the plan's number nor the computer's own limit starts from zero.
- A one-time secret goes to the watcher on its standard input, never to the disk or
  an argument, and the watcher takes it out of the output, because the next Agent
  does not know it.
- Important files that the command deletes after the change of Agents are kept too
  (`Core.resumeDeletes`).

How a watcher stays when its Agent's service ends: on Linux it is in a systemd
scope of its own (`remotearc-command-<id>.scope`), since systemd stops everything in
a service's control group. On macOS it has its own session, since launchd stops the
service's process group. On Windows it starts outside the job of whatever started the
Agent, and `retireRunning` waits for the old worker's process to end before it stops
the supervisor's tree; the watcher and its command are in a job that ends with the
watcher.

The status on the local control channel says how many of `managedProcesses` go on
through an update (`processes_that_stay`). The Agent, `npx` and the desktop app wait
only for the others. `POST /stop?for=update` is the stop that leaves them; an Agent
from before it sees a plain `/stop`. `update_prune.go` keeps a release while a
watcher runs from it.

`TestACommandGoesOnThroughAnUpdate` (`apps/agent/internal/cli/commands_real_test.go`)
checks this with the real programs and services on each system in the public CI.

## An update that cannot connect goes back

A release is on trial on a computer until the Relay has answered it there once
(`apps/agent/internal/trial`, recorded in `~/.remotearc/agent/release-trials.json`).
Until then the background worker makes a check at most once a minute, after a
connection that failed for a reason that may be the release's own: refused with
a 4xx answer (a revoked pairing is something else), a handshake that failed, or
no answer at all. The check asks `GET /health` over the same network. When the
service is there, the check counts; after three such checks the release before
returns. These do not count:

- the computer is offline, or a hotel's or company's page answers;
- the service answers 429 or 5xx, or closes the connection to restart;
- it answers 402: the account has more computers than its plan allows;
- time asleep: checks are counted, never minutes.

A worker that ends as soon as it starts never gets to a check. Its fifth such
start in a row makes one before anything else. When the release before cannot
return, the worker then carries on as usual.

The way back (`apps/agent/internal/cli/go_back.go`) needs no download: the
newest older release that has worked here is still in
`~/.remotearc/agent/bin` (`update_prune.go` keeps it), and its program must first
say its version. The new release does all of it, because an old one cannot know
how: on Linux it points the systemd unit at the old program and exits; on macOS
and Windows it starts itself detached with `--go-back`, which ends the worker
and its service, waits on Windows until the supervisor's lease is free, and
installs the old release's service. When that fails, the new release's service
and configuration are put back.

`config.json` is kept as the old release left it (`config-before-update.json`,
readable by the user alone) from the new release's first start until it has
connected, and returns with the old release. Only a pause, the mode or the
computer's name changed since then stay as they are now. The pause of the AI in
Live Desktop is a file of its own that a release before 0.9.9 does not know:
going back to one resumes the AI on the desktop, which the log says
(`docs/live-computer.md`).

It happens once. The release that gave way is not started again by the desktop
app or a plain `npx remotearc`; `--force-update` or a new update from the
Dashboard tries it again. The older Agent names it in its hello
(`updateWentBack`). A foreground Agent never goes back by itself.

A company network may let web pages through and stop the Agent's connection. The
new release gives way there too, and the one before it cannot connect either. So
that one is measured by the same three checks until it has connected
(`trial/return.go`): when it fails them, the new release is cleared, is not named
in the hello, and may be installed again once the older one has connected. A
release that only started and ended is never cleared: no network explains that. An
Agent older than 0.9.9 does neither: it names no release.

`TestARealUpdateThatCannotConnectGoesBack` runs the real programs, from the
published 0.9.1, against launchd, systemd and the Windows login entry in public
CI, with three minutes offline first. `pnpm ci:local` runs it on Linux with a
stand-in for systemd.

This does not provide power-on, wake-from-sleep, persistence of in-memory process
handles across an Agent crash, or restoration after logout without OS support.
Existing durable task recovery remains responsible for task-level continuation.
All concurrent local Agent instances must be updated to participate in the lease.

## How long a silence may last

The Agent asks the Relay for a sign of life every 15 seconds and gives the
connection up after 75 seconds without one (`apps/agent/internal/agent/path_memory.go`).
**Do not shorten the 75 seconds before calls can outlive a connection**
(`docs/business/dropped-connection-handover.zh.md`, begun in #1347).
Giving up ends the commands that a call is waiting for, and their results are
lost. A foreground command may run for 120 seconds, so that is not only work that
had timed out anyway. Background commands go on.

Measured on 2026-12-23 with the real Agent on Linux: every packet to and from the
Relay was dropped for a while, four times for each length, beginning 1, 5, 10 and
14 seconds after an answer. How often the Agent gave up a connection that would
have come back:

| Given up after | 20 s outage | 30 s outage | 40 s outage |
| -------------- | ----------- | ----------- | ----------- |
| 45 s           | 0 of 4      | 1 of 4      | 3 of 4      |
| 60 s           | 0 of 4      | 1 of 4      | 3 of 4      |
| 75 s           | 0 of 4      | 0 of 4      | 0 of 4      |

The silence is longer than the outage. The last answer can be one ping old when
the network goes, and once it is back TCP sends again what was lost only after a
wait that has doubled each time. With a command of 100 seconds under way and an
outage of 40, both shorter limits stopped it without a result; with 75 it ended
and answered.

`TestAnOutageThatPassesKeepsTheConnection` holds this.

**Not every computer waits 75 seconds.** From 0.9.8, one whose connection has
ended without an answer is watched more closely (`closeRhythm`): it asks every 10
seconds and gives up after 30, until one connection has held for an hour. So on
such a computer an outage of 30 to 75 seconds, and often a shorter one, also ends
the commands that a call is waiting for. That is the price of being back sooner
on a path that keeps dying. It is tried again after ever longer waits
(`TestWaitsBetweenConnections`).

**A path that dies again and again is left after eight seconds**
(`dying_path.go`, from 0.9.9). A VPN, a proxy or a security program can let every
new connection work for some seconds and then drop everything without a word.
After two such connections in a row, each of which had answers for a few seconds
and died within two minutes, the Agent asks every 2 seconds and connects again
after 8 without an answer. After ten more it asks every 4 seconds, waits for 12,
and lets at least half a minute pass from one connection to the next: 120 an hour
at most. A connection that lives for two minutes ends this.

It needs a Relay that can hand calls over to the next connection
(`CALL_HANDOVER_ENABLED`), because giving a connection up otherwise ends its
calls. Switched off there, it ends here with the next word from the Relay. Time
in which the computer slept is no silence, and a connection that is cut while
all is well does not count. While a large result goes out, answers may take 30
seconds, as they come late behind it on a slow line. `docs/scalability-operations.md`
says how to see how many computers do this.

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
