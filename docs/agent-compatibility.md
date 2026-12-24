# Cloud and device Agent compatibility

Updated 2026-12-13. The Worker is released through the Production Release
workflow, and Agents update when each user upgrades. A new cloud therefore serves
old Agents for as long as those Agents stay installed.

## The rule

The cloud never infers a feature from a version number. Each Agent reports the
capabilities and tools it supports when it connects. The Relay gates on those
reports and filters tools by what the device advertises.

A change that needs new Agent behaviour must:

1. Add a new capability string instead of changing the meaning of an existing one.
2. Gate the cloud path on it, with a message that tells the user what to update.
3. Add a row to the table below.

`scripts/device-capability-contract-test.mjs` fails CI when the Relay gates on a
capability that the Go Agent does not report, or when a capability is missing
from this table.

## Capability matrix

"First release" is the first stable `remotelink` release containing the
capability.

| Capability                   | First release                | With an older Agent                                                                                                                                                                                                                                                                                                                     |
| ---------------------------- | ---------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `device_policy_v1`           | 0.3.9                        | The dashboard reports that policy enforcement is unavailable on this device                                                                                                                                                                                                                                                             |
| `undo_history_v1`            | 0.3.9                        | Local Undo history is unavailable in the dashboard                                                                                                                                                                                                                                                                                      |
| `background_agent_v1`        | 0.4.0                        | The background option is unavailable unless the device was previously seen in the background                                                                                                                                                                                                                                            |
| `background_recovery_v2`     | 0.4.4                        | Background recovery controls are unavailable                                                                                                                                                                                                                                                                                            |
| `device_stop_v1`             | 0.6.1                        | Stopping the Agent from the dashboard is unavailable                                                                                                                                                                                                                                                                                    |
| `device_pause_v1`            | 0.6.1                        | Pausing the Agent from the dashboard is unavailable                                                                                                                                                                                                                                                                                     |
| `browser_runner_v1`          | 0.6.2                        | Reported only; the task browser depends on the device advertising its tools                                                                                                                                                                                                                                                             |
| `runner_view_v1`             | 0.6.5                        | Live view returns 409 with "Update Agent to enable live view"                                                                                                                                                                                                                                                                           |
| `browser_auth_policy_v1`     | 0.6.5                        | Filling sign-in fields is refused with `BROWSER_AUTH_UPDATE_REQUIRED`                                                                                                                                                                                                                                                                   |
| `runner_video_v1`            | 0.6.5                        | Live video is unavailable                                                                                                                                                                                                                                                                                                               |
| `one_time_secret_v1`         | Unreleased (after 0.6.5)     | `request_secret` fails with `SECRET_UNSUPPORTED` and asks the user to update the Agent; it also needs terminal mode                                                                                                                                                                                                                     |
| `agent_update_v1`            | Unreleased (after 0.7.0)     | Background Agents only. "Update now" is not offered; the dashboard explains why and shows the command                                                                                                                                                                                                                                   |
| `power_commands_v1`          | Unreleased (after 0.7.0)     | The shutdown and restart switch is shown but disabled; the Agent keeps refusing shutdown and restart commands                                                                                                                                                                                                                           |
| `deleted_files_v1`           | Unreleased (after 0.9.8)     | The deleted files a computer keeps are not offered; an AI's undo by number is refused by the Agent                                                                                                                                                                                                                                      |
| `desktop_control_v1`         | 0.8.0                        | Reported only; `desktop_snapshot` and `desktop_act` depend on the device advertising them (Windows, macOS or a Linux X11 session, in terminal mode)                                                                                                                                                                                     |
| `agent_session_v1`           | 0.8.0                        | Agent Orchestration runs each Claude Code turn as its own process and reads its output from a file; approvals start the next turn                                                                                                                                                                                                       |
| `agent_session_account_v1`   | 0.8.2                        | A Claude Code run in an extra signed-in account (docs/agent-accounts-adr.md) runs each turn as its own process pointed at that account; runs in the default account keep the open session                                                                                                                                               |
| `desktop_view_v1`            | 0.9.0                        | Live Desktop is not offered: the desktop icon on the computer's card is hidden and the Relay asks the user to update the Agent                                                                                                                                                                                                          |
| `private_file_v1`            | 0.9.1                        | File-based coding-agent turns omit the desktop connection on earlier Agents.                                                                                                                                                                                                                                                            |
| `desktop_input_v1`           | 0.9.0                        | Live Desktop shows the screen only: no mouse and keyboard from the viewer, and Pause AI asks the user to update the Agent                                                                                                                                                                                                               |
| `desktop_video_v1`           | 0.9.0 (Mac), 0.9.1 (Windows) | Live Desktop stays on JPEG frames: the Relay offers that computer's viewers no video. A current Agent reports it only where the system H.264 encoder works. Before 0.9.2 the video is at most 1280 pixels wide, whatever the plan (`docs/live-computer.md`)                                                                             |
| `file_transfer_v1`           | 0.8.2                        | Reported only; `create_upload_url` and `copy_file_between_devices` need the device to advertise `receive_file` or `send_file`, and refuse an older Agent with `DEVICE_VERSION_UNSUPPORTED`                                                                                                                                              |
| `remembered_secret_v1`       | 0.9.2                        | Reported only; an Agent without a long-term key returns no `vault_key` from `secret_prepare`, so remembering is not offered there and each request asks for the value                                                                                                                                                                   |
| `device_probe_v1`            | 0.9.2                        | After 75 seconds of silence the Relay waits up to two seconds for a new hello or ping on the same connection. If none arrives, it returns `DEVICE_UNRESPONSIVE` without sending the call.                                                                                                                                               |
| `call_handover_v1`           | Unreleased (after 0.9.8)     | Calls end with their connection: the result of one under way is reported as unknown, and nothing is sent again. With it, and a `run` in its hello, the Relay asks a computer that connects again what became of the calls that still wait (`apps/relay/src/devices/call-handover.ts`). An Agent without it gets no new field or message |
| `runner_state_v1`            | 0.9.2                        | The Agent does not say when its browser tasks change. The Relay announces the tasks an AI starts or closes; open Dashboards keep checking that computer's reminders every 2 minutes and its task list every 10 seconds, instead of every 10 minutes                                                                                     |
| `desktop_unlock_v1`          | 0.9.2                        | Live Desktop offers no Lock or Unlock computer, and the Relay refuses the owner's lock and unlock with `DESKTOP_UNLOCK_UNSUPPORTED`. An AI's `desktop_act` lock and unlock are refused by that Agent. A current Agent reports it only where it can lock the screen and type on its lock screen (a Mac)                                  |
| `desktop_restart_v1`         | 0.9.2                        | Live Desktop offers no Restart computer, and the Relay refuses it with `DESKTOP_POWER_UNSUPPORTED`. A current Agent reports it where the computer comes back by itself after it restarts (`docs/live-computer.md`)                                                                                                                      |
| `desktop_restart_offline_v1` | 0.9.2                        | Live Desktop offers no Restart computer, and the Relay refuses it with `DESKTOP_POWER_UNSUPPORTED`. A current Agent reports it in place of `desktop_restart_v1` where the computer can restart but then stays offline until someone signs in at it; Live Desktop says so before the owner confirms                                      |
| `desktop_restart_setup_v1`   | 0.9.2                        | Live Desktop does not offer to set up a Mac that stays offline after a restart, and the Relay refuses it with `DESKTOP_POWER_UNSUPPORTED`. A current Agent reports it beside `desktop_restart_offline_v1` on a Mac whose Agent runs from the Remote Arc app                                                                             |
| `desktop_own_session_v1`     | 0.9.2                        | Live Desktop offers nothing while another account is at a Mac's screen. A current Agent reports it beside `desktop_unlock_v1` where it runs as the owner's account on a Mac; Unlock computer then opens the owner's own screen beside the other person's through Screen Sharing                                                         |
| `desktop_shutdown_v1`        | 0.9.2                        | Live Desktop offers no Shut down computer, and the Relay refuses it with `DESKTOP_POWER_UNSUPPORTED`. A current Agent reports it on a Mac or Linux computer whose user is an administrator, and on Windows                                                                                                                              |
| `desktop_power_confirm_v1`   | 0.9.2                        | Live Desktop asks for the login password to restart or shut down. A current Agent reports it on Windows, which cannot check a Microsoft account's password, and the owner only confirms; the Relay then takes `{"confirm": true}` and nothing sealed                                                                                    |
| `desktop_actions_v2`         | Unreleased (after 0.9.3)     | An AI's `desktop_act` has no `open`, `quit`, `wait_for` or `actions` there (that Agent refuses them as an unknown action), and Arc's guide and voice commands leave them out and use the keyboard instead. A current Agent reports it on Windows, macOS and Linux X11, where it can list, start and quit apps                           |
| `desktop_stream_limits_v1`   | 0.9.7                        | Live Desktop streams the screen up to 2560 pixels wide and 60 frames a second, or 1280 and 30 with data saver, and nothing in between: that Agent ignores the limits in a watch. A current Agent reports it beside `desktop_video_v1`                                                                                                   |
| `approved_cwd_v1`            | Unreleased (after 0.9.8)     | Nobody is asked about a command whose folder is outside the trusted folders: it is refused as before. The Relay sends an allowed command only over a connection that reports this, since only such an Agent checks that its folder still resolves to the one allowed.                                                                   |
| `go_agent_v1`                | 0.6.0                        | Reported only; identifies the Go runtime                                                                                                                                                                                                                                                                                                |
| `native_core_v1`             | 0.3.9                        | Reported only; identifies the native Execution Core                                                                                                                                                                                                                                                                                     |

The Chrome Companion reports its own capabilities, such as
`browser_auth_policy_v1` and `one_time_secret_v1` (extension 0.4.4). Starting
with 0.4.6 it also reports `device_probe_v1`. As with the Go Agent, the Relay
sends a probe only when the client advertises this capability.

When a computer connects again while calls still wait on an earlier connection,
those calls end with `DEVICE_CONNECTION_LOST`, their result unknown, in two
cases:

- The same Agent made both connections: the same process id and host name, and a
  higher connection count (`same-agent.ts`). It had ended the earlier one, so the
  calls end at once. Every Go Agent reports the three. This was checked with the
  published Linux programs of each stable release from 0.6.0 to 0.9.1. The
  TypeScript Agents before them do not count their connections.
- The Relay probes the earlier connection, and it does not answer within two
  seconds.

Any other calls keep waiting until their own deadline: another Agent of the same
computer without `device_probe_v1`, or one that leaves out one of the three.

## Tools

A tool that needs a newer Agent is not advertised by an older one, so it does not
reach that device. `device_tools` shows what a specific device supports. For
example, `list_agent_sessions` needs Agent 0.6.4 or newer.

## Checking a real device

Compare three things: the `master` commit, the Worker version from the Production
Release run, and the Agent version the device reports. A feature works only when
all three include it. Admin device views show the live Agent versions.
