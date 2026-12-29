# RemoteArc

`remotelink` pairs your Windows, macOS or Linux computer with RemoteArc, so the AI you already use (ChatGPT, Claude, Codex, Grok Build or any MCP client) can work on it: read and edit files, run commands, use a browser, see the screen and use the mouse and keyboard, with your permission.

[Website](https://remotearc.app) · [User guide](https://remotearc.app/docs/start-here) · [Downloads](https://remotearc.app/downloads) · [GitHub](https://github.com/Remote-Arc/remote-arc)

The source of this package and of the native Agent it installs is public at
[Remote-Arc/remote-arc](https://github.com/Remote-Arc/remote-arc). Every release
is built there, and its npm provenance names the commit it was built from.

<!-- prettier-ignore-start -->

<!-- github-overview:start -->
**Agent infrastructure for real work across your apps and computers.**

Arc is your hosted AI agent. Connect brings the same authorized Apps and device execution to the AI client you already use. RemoteArc manages the context, permissions, persistent work, device placement and usage around model decisions so work can proceed from a request to an inspectable result.

## Two ways to work

| Product     | Start here                                                           | What it does                                                                                                                            |
| ----------- | -------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| **Arc**     | [Hosted workspace](https://agent.remotearc.app/dashboard/agent/chat) | Chat with a personal agent, use connected Apps/computers, reuse Skills, and create one-off Tasks or recurring routines.                 |
| **Connect** | [Connect your AI](https://remotearc.app/connect-ai)                  | Use authorized cloud accounts, paired devices and your browser from compatible ChatGPT, Claude, Codex, Grok Build or other MCP clients. |

Arc keeps a delegated responsibility together: its sources, instructions, conversation and run history, with fresh bounded judgment when scheduled and checks against actual results. Start with a daily work brief, project check-in, delivery verification or change follow-up. The [use-case catalog](https://remotearc.app/use-cases) also keeps Arc and Connect paths for all 15 concrete workflows.

**Free** has monthly AI call and data-transfer allowances and up to 2 computers. **Pro** and **Max** add computer use, more computers, Arc-hosted AI and Arc usage every month, 5 times as much on Max as on Pro, and either can be tried for 7 days. Existing subscriptions keep their purchased terms until changed. Users never supply a model API key. Current prices and allowances are on the [pricing page](https://remotearc.app/pricing); third-party App charges are separate. Preview environments use simulated data.
<!-- github-overview:end -->

<!-- prettier-ignore-end -->

## Quick start

```bash
npx remotearc@latest
```

The first run:

1. opens the RemoteArc pairing page in your browser;
2. asks you to sign in and approve this computer;
3. stores this computer's own credential in `~/.remotearc/config.json`;
4. connects, and turns on the background connection by default, so the computer
   stays online after you close the terminal. Turn it off in Dashboard → Devices
   or with `--no-background`; that choice is kept. `--foreground` never turns it on.

No public IP, VPN, port forwarding or copied token is needed: the computer
connects out to RemoteArc. Then [connect your AI client](#connect-your-ai-client).

To install the command instead of using `npx`:

```bash
npm install -g remotearc@latest
remotelink
```

This needs Node.js 20 or later. The launcher downloads the native Agent for your
platform and checks it against the SHA-256 manifest pinned to this npm release
before running it. To install without Node.js (the curl installer, Homebrew or a
download), see [Downloads](https://remotearc.app/downloads).

<!-- prettier-ignore-start -->

<!-- latest-release:start -->
## Latest release

**remotearc 0.9.9 — Desktop app: questions send when you answer the last one**

Published 2026-12-25

- When Arc or your coding agent asks you a few questions, each answer moves you on to the next one you haven't answered, and answering the last one sends them all. There is no step to check them first. Choosing several options, or writing your own answer, still needs Next or Send. If the answers can't be sent, they stay on the card with Send again.
- When your AI asks to run a command in a folder that is not one of this computer's trusted folders, you can read the whole command in Security on the Dashboard or in the desktop app, then allow it once or trust that folder. Parts that look like secrets stay hidden there, and a command that can't be shown in full can only be denied. In the desktop app, requests waiting for your approval and routines that need you now look as they do on the Dashboard, without the yellow edge.
- When an update runs on your computer but cannot connect to RemoteArc although the network is fine, the version before it comes back by itself after about three minutes, with your pairing and settings. A computer that is offline, asleep or behind a sign-in page keeps the update and connects with it later.
- On Windows, the Agent starts again by itself after an update when it is cut off. Before, that part could stay away until you signed in again.
- When your AI's command deletes documents, photos, videos or code, or anything in Desktop, Documents or Pictures, this computer now keeps those files for 7 days. Your AI can put them back when you ask. The files stay on your computer and are never uploaded.
- When an important file cannot be kept, because it is too large or on another disk, the Agent deletes nothing at first and tells your AI which file it is. A routine that runs by itself is only stopped when it would delete more files than the Agent can look through, and it then says so.

See the [full RemoteArc release history](https://remotearc.app/releases) or the [GitHub changelog](https://github.com/Remote-Arc/remote-arc/blob/master/CHANGELOG.md).
<!-- latest-release:end -->

<!-- prettier-ignore-end -->

## Connect your AI client

Add RemoteArc as a connector or MCP server in your AI client:

```text
https://mcp.remotearc.app/mcp
```

Sign-in uses OAuth, and you choose which computers and tools it may use in the
[Dashboard](https://agent.remotearc.app). AI clients remember a connector's tool
list: after a RemoteArc update adds tools, refresh or reconnect the connector.

## What your AI can do on this computer

Reading is always on: list folders, read files and see running processes. While
pairing you choose whether it may also change files and run commands, both on
unless you turn them off. Change it later in Dashboard → Devices:

| Access              | What it adds                                                                                                                                                          |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Read only**       | Reading only.                                                                                                                                                         |
| **Edit files**      | Writing and editing files in your trusted folders, with Local Undo.                                                                                                   |
| **Full access**     | Terminal commands, including background commands such as builds and dev servers.                                                                                      |
| **Browser Runner**  | Task browser windows (Chrome, Edge or Chromium) kept out of your way, with saved sign-ins filled only from this computer's protected vault. CAPTCHAs are left to you. |
| **Computer use**    | Screenshots, mouse and keyboard on Windows, macOS and Linux (X11). Pro and Max.                                                                                       |
| **Coding sessions** | Claude Code, Codex and Gemini CLI conversations run from Agent Orchestration in the Dashboard.                                                                        |

The Dashboard keeps these settings, and the Agent enforces them again before
each call. `--safe` adds a local read-only cap that the Dashboard cannot lift.

### Computer use

With the computer's **Computer use** switch on, your AI can see the screen and
use the mouse and keyboard:

- **You and the AI share the computer.** Keep working while it works: its
  clicks borrow the pointer for a moment and put it back, and a click is
  refused when a different window is now where it meant to click. A locked
  screen or a running screen saver is refused.
- **Live Desktop** in the Dashboard and the phone app shows the screen live,
  with RemoteArc's pointer in orange and yours in blue. **Pause AI** there
  stops it at its next step until you resume it.
- **Password managers and system sign-in prompts** (Keychain Access,
  Passwords, 1Password, the Windows credential prompt and others) are masked in
  screenshots and never receive input.
- **macOS:** turn on Screen Recording and Accessibility for the Agent in System
  Settings → Privacy & Security. The first call asks macOS to list it there.
  Text is pasted and your clipboard put back, so Chinese, emoji and line breaks
  type correctly with any input method.
- **Linux:** needs an X11 (Xorg) session; Wayland is refused.
- Routines and Arc runs cannot use computer use, because nobody is there to take
  over.

## Your files stay protected

- **Trusted folders.** Writes and edits stay inside the folders you trust for
  this computer. A write anywhere else asks you first: allow once, allow the
  same file for a while, trust its folder, or deny, in the Dashboard or this
  terminal.
- **Sensitive paths.** Credential folders and `.env` files are hidden from file
  tools by default. You can add exceptions, or turn this off after a warning.
- **Local Undo.** Before a supported write or edit, the previous version is kept
  in `~/.remotearc/undo` on this computer, never uploaded. You can undo from the
  Dashboard for 7 days (up to 200 MB in all; files over 20 MB are not kept).
  Undo cannot reverse side effects elsewhere, such as a deploy or an email.
- **Safety Guard.** Before a command runs, the Agent works out where each
  delete would land and refuses drive roots, your home and personal folders,
  system and credential folders and the Undo store, as well as disk formatting,
  fork bombs and shutdown. It is a guard, not a sandbox: terminal commands can
  reach anything your user account can.

## Commands

```text
remotelink                  Pair or reconnect, and keep this terminal showing activity
remotelink --safe           Add a local read-only cap
remotelink --foreground     Stay in this terminal; do not install background recovery
remotelink --background     Turn on background recovery and stay attached
remotelink --no-background  Turn off background recovery; keep the current Agent
remotelink --status         Show the running Agent and background recovery
remotelink --stop           Turn off recovery and stop the Agent
remotelink --logs           Print the last 100 operations
remotelink --reset          Stop the Agent and remove this computer's pairing
remotelink --force-update   Replace the running Agent even if it is busy or not older
remotelink vault --help     Save sign-ins for Browser Runner
remotelink --version        Show the version
remotelink --help           Show every option
```

The package also installs the commands `remote-link` and `remote-arc`.

### Updating

From Agent 0.7.1 on, update from Dashboard → Devices with **Update now**; it
waits until no work is running. Or run `npx remotearc@latest`: an older, idle
Agent is replaced and keeps its pairing, permissions and pause state. If it is
busy, the terminal asks first; `--force-update` replaces it anyway.

### Background connection

The background connection is a user service on macOS (launchd) and Linux (systemd),
and a hidden login supervisor on Windows. It starts the Agent again after it
ends or the computer restarts. On Linux it keeps running after you log out
only while systemd linger is on; the Agent turns linger on when it may, and
otherwise tells you to run `sudo loginctl enable-linger <user>`. A sleeping or
switched-off computer is offline.

## Security

- Each computer has its own credential, which you can revoke in the Dashboard.
  Raw device credentials are not stored in RemoteArc's database.
- The computer connects out to RemoteArc; nothing listens for incoming
  connections.
- AI clients sign in with OAuth 2.1 and PKCE. Each one is listed separately and
  can be revoked without touching your computers or other clients.
- File policies are checked again on this computer immediately before each
  operation, on the real path.

Remote access can change files and run commands. Turn on only what you want
your AI to use, and use Full access only on computers you control.

## Product and package name

**RemoteArc** is the product. `remotelink` is this npm package and its command.
The Agent is RemoteArc's own native program, with its own execution core for
files, processes, Undo and the Safety Guard; MCP is only how AI clients reach it.

## Support

- Website: https://remotearc.app
- Support: https://remotearc.app/support
- GitHub: https://github.com/Remote-Arc/remote-arc

## License

**Remote Arc Proprietary Source License — commercial exploitation requires
written permission from Remote Arc.**

You may use the official software under its applicable terms. Selling,
redistributing, sublicensing, white-labeling, modifying it, or offering a
competing service requires written authorization. The full terms are in the
[LICENSE](https://github.com/Remote-Arc/remote-arc/blob/master/LICENSE),
which is included in this npm package and synchronized with the GitHub repository.

Historical revisions previously released under MIT retain the MIT terms that
applied to those revisions. Third-party components retain their own licenses.
