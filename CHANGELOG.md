# Changelog

All notable changes to Remote Arc are documented here.

## 0.9.3 - 2026-12-16

### Agent: Live Desktop keeps up with your mouse on a Mac

- On a Mac, the pointer now follows your mouse in Live Desktop, and a click lands where and when you make it. Before, each move took the Agent up to a quarter of a second to send, so the pointer fell seconds behind and clicks made meanwhile could be dropped. Moving to the top of the screen shows the menu bar, or a full screen window's title bar and buttons, as it does at the computer.
- Dragging (a window, a selection), double-clicking and shortcuts such as Command-W now work from Live Desktop on a Mac.
- Typing from Live Desktop on a Mac keeps up with you: each character took about 0.4 seconds, and now appears as you type. While an input method such as Chinese Pinyin is the Mac's input source, what you type is still pasted, so it is never taken into the input method, and a quick burst goes in together instead of piling up.
- On every computer, when the computer is slower than your mouse, the pointer goes straight to where your mouse is instead of replaying the way there, and a quick mouse no longer crowds out your clicks and keys.

### Desktop app and Agent: changes show at once, with far fewer checks

- On Windows and Mac, the desktop app's Overview shows a new approval or secret request, and one answered on the phone or in the Dashboard, as soon as it happens. RemoteArc tells the Agent on the computer, and the app reloads then, where before it checked every 15 seconds. A system notice for something waiting on the computer comes as soon as it is asked too, where before it could take up to a minute.
- With that, the app checks by itself only to catch what RemoteArc does not announce, such as a change to the computer's settings from the Dashboard: once a minute while its window is in front, every 5 minutes behind other windows, and every 15 minutes for notices while it is minimized. An approval that runs out leaves the Overview when it ends.
- This needs the Agent from this release. With an older Agent, or while the Agent is reconnecting, the app checks as often as before.

### Desktop app: Arc works as it does on the Dashboard

- On Windows and Mac, the model button under Arc's message box lists every model Arc offers, grouped by maker with its logo: Auto, OpenAI, Anthropic, Google and open models. A model that needs a paid plan is marked Pro / Max and cannot be chosen. A GPT or Claude model offers Effort: Default, Low, Medium or High, and the button shows the one chosen, such as "Claude Opus 5.5 · High". An opened conversation continues on its own model and effort.
- "+" adds photos and files, up to three a message, and names an App, Agent or Skill for Arc to use; you can also paste or drop files, or type @ and a name. They show on your message once it is sent.
- While Arc works, Stop run ends the run. When Arc asks before acting for you, a card shows the exact action, with Allow once and Don't allow. A run that failed, was stopped or may not have finished says so in the Dashboard's words, and a reply's thought process opens with a click.
- A bar above the message box shows only when there is something to do: start your free trial, right in the app, or keep working as a trial ends, top up Credits or choose a plan, which open checkout in your browser.
- Try again on a failed or stopped run sends the same request again, with its files, place and named Apps, Agents and Skills. After a run that may not have finished, Edit and send again puts the request back in the message box to check first. When Credits run out, the run says where to continue, and its error code folds under Error details.
- "+" also adds a place: type a place or address, or, on Windows, use this computer's location. Voice input says how to start the system's dictation: the Windows logo key + H on Windows, the Microphone key on a Mac. Files or a place can go without text, with the Dashboard's request.
- A picture on a message shows its preview, and every file its size. Click one to save it to Downloads: on a Mac the file says when it is saved; Windows lists it with its other downloads. A conversation stays at its newest message while its pictures load.
- The sidebar writes the name as one word, RemoteArc.

### Desktop app: a sidebar that collapses to its icons

- On Windows and Mac, the sidebar starts collapsed to one icon per section, giving the page more room; hover an icon to see its name. The panel button beside the logo opens it, and the app remembers your choice. What waits for you on this computer shows as a count on its icon, open or collapsed, as in the Dashboard's sidebar.

### Desktop app: RemoteArc's loading animation

- On Windows and Mac, while Arc's model and @ menus and the Devices settings load, the RemoteArc arc draws itself from one end to the other, as in the Dashboard, instead of "Loading…" text. Screen readers still say what is loading, and when the system is set to reduce motion it shows the whole mark, still.

### Phone app: the Dashboard, already signed in

- Plan and usage now opens the Dashboard already signed in, with no second sign-in. On iPhone in the United States App Store, Manage on remotearc.app goes straight to plan management. Everywhere else, Open on remotearc.app opens the Dashboard's home. An account with a passkey is still asked for it there. If the link cannot be made, the same page opens and you sign in as usual.

### Phone app: Arc's model and effort in the message box

- Arc's model is a button in the message box, beside "+", as on the Dashboard and in the desktop app. It shows the model's logo and name, and the effort when one is chosen, such as "Claude Opus 5.5 · High". "+" now adds photos, files, a place, and Apps, Agents or Skills.
- The model list starts with Effort. For a GPT or Claude model, choose Default, Low, Medium or High right there, and Done closes the list; other models say they choose their own. Higher effort thinks longer and uses more Credits. A model that needs a paid plan is marked Pro / Max. A conversation reopens on the model and effort its last message used, and Try again sends it with the effort the message box has now.
- Claude and ChatGPT are no longer choices beside Arc in the message box, where they looked like Arc's own models. Under your conversations, Ask from another app opens a new chat in the Claude or ChatGPT app, or its setup guide when RemoteArc is not connected there. What you type in Arc's message box stays for Arc. To use a Claude or GPT model in Arc, choose it in the message box.
- Arc's four suggested questions take two rows on a phone in English as in Chinese, and one row on an iPad, with shorter names: Check computers, What can you do?, Connected apps and Check disk space.

### Phone app: Arc's models by maker, and a trial bar

- Arc's model list groups the models by maker, as the Dashboard and the desktop app do: Auto, then OpenAI, Anthropic, Google and open models, each with its maker's logo.
- A bar above Arc's message box shows only when there is something to know or do: before your trial, what it is, with Start free trial right in the app (no card needed); as a trial ends, the days left; when Credits run low, how many are left. The app sells nothing: in the United States App Store, the iPhone app also offers See plans, which opens the website.

### Phone app: voice commands in Live Desktop

- In Live Desktop, the microphone beside Pause AI lets you say what to do on that computer, such as "Minimize Safari", and watch the AI do it. Type a command, in the … menu, types one instead. It shows while the picture is live, the computer is unlocked and the AI is not paused.
- What you said shows for two seconds with Edit, Cancel and Send now, then goes without another tap. Say or type a new command to replace the one running, or stop it any time. A command keeps going only while Live Desktop stays open on that computer. It uses Arc Credits for what it does and asks before sending, buying, deleting or posting.

### Phone app: Live Desktop opens in full screen

- A computer's Live Desktop button now opens its screen straight in full screen, turned to fit the phone, with the controls floating over it on dark frosted glass. × closes it. Until the picture comes, a card in its place says why, with RemoteArc's loading animation while it connects, and Unlock computer or Try again where they help.
- The controls are one row of plain white icons, none louder than the others: the microphone for a voice command (Unlock computer instead at its lock screen), Pause AI, and a … menu with Type a command, which screen to follow, Data saver, Lock, Restart and Shut down, and how the picture stays private. A step an AI asks you to do shows over the picture with its two answers.
- The status is a small dot and the delay ("● 32 ms") in the bottom left corner, which stays when the controls hide, instead of a glass banner across the top of the picture.

### Phone app: a more native iPhone app

- On iPhone, every icon is now Apple's own SF Symbol, drawn at the same size and weight as the system's. Switches, segmented choices, sending a message and allowing or refusing a request tap back with the system's haptics.
- Cards, lists, tiles, chips and tags share one look on every page: the same corners, spacing and text sizes, and every button, chip and link is at least 44 points tall to tap. Choices open as iOS action sheets, and renaming uses the system's own text prompt.
- Lists read like the iPhone's own Settings: iOS's greys, groups without outlines, 17-point row titles and headings in sentence case. Colour now means something, such as a computer's state or a problem, instead of tinting every badge, time and banner.
- Loading shows RemoteArc's mark drawing its own arcs, instead of a spinner, and the mark is drawn sharp at every size. The Computers tab no longer repeats its counts above the filter, and Arc, the Overview and a computer's update card drop explanations nobody needed.

### Phone app: a calmer Live Desktop page

- Opening Live Desktop on a Mac that is waking from its screen saver shows a loading ring, then the picture. Before, it said for a moment that the computer was locked. It says so only once that is certain.

### Phone app: Live Desktop's computer controls and password card

- On Live Desktop's page, Lock computer, Restart computer and Shut down computer sit above the picture, on the right, as in the Dashboard and in full screen. Before, they sat in the "Use mouse and keyboard" card under the picture, which now holds only that switch and Pause AI.
- In full screen with the phone held sideways, the password card for Restart, Shut down, Unlock and Sign in no longer opens the keyboard by itself, so the whole card shows first; tap the field to type. When the keyboard leaves too little room, the card scrolls instead of losing its top and its buttons, and a drag on the card or a tap beside it lowers the keyboard.

### Phone app: frosted glass on every page's header

- On iPhone and iPad, the header of every page you open from a tab (a computer, Live Desktop, an agent, an Arc conversation, Settings and the rest) is now frosted glass, like the tab pages' header and tab bar: the page scrolls under it and shows through, blurred. Before, it was a solid bar. Android keeps its solid bars.
- On iOS 26 and later, the Agents tab's past sessions and new agent buttons sit together in one glass button, like the back and menu buttons on the pages you open, and the tab pages' header is as tall as theirs.

### Phone app: tab pages open at the top

- On iPhone and iPad, Overview sometimes opened scrolled down, with its first card half under the header. The tab pages now always open at the top.

### Phone app: a notice it cannot open says what to do

- Tapping a notice from a newer RemoteArc that this version cannot open now says to update the app, with Open the Dashboard to answer it now, where before the tap opened nothing. RemoteArc also sends a phone whose app is too old for a notice, such as a password request, one that says to update RemoteArc or answer in the Dashboard.

## 0.9.2 - 2026-12-15

### Agent: smooth, sharp Live Desktop video on Mac, Windows and Linux

- While you watch a Mac in Live Desktop as video, the picture now streams at the display's own resolution (up to 2560 pixels wide) and up to 60 frames a second, where before it was a screenshot taken one or two times a second at 1280 pixels wide. With data saver on, it streams at 1280 pixels wide and 30 frames a second. Protected windows, such as password managers, are still painted over before any frame leaves the Mac.
- While the video streams, the pointers on Live Desktop move about ten times a second instead of about four. Reading the pointer, the displays and the time since you last used the Mac no longer starts a separate program each time, which also makes every Live Desktop frame and computer-use step on a Mac quicker.
- If macOS stops the stream by itself, as when the display is unplugged or Screen Recording is turned off, Live Desktop goes back to still pictures at once and tries the video again a little later, instead of showing the last frame as if the screen had stopped.
- While you watch a Windows computer in Live Desktop as video, the picture now streams at the display's own resolution (up to 2560 pixels wide) and up to 60 frames a second, where before it was a screenshot taken one or two times a second at 1280 pixels wide. With data saver on, it streams at 1280 pixels wide and 30 frames a second. The graphics card scales and converts each picture, and encodes it where it has a video encoder (NVIDIA, Intel or AMD), which takes far less of the processor; protected windows, such as password managers, are still painted over before any frame leaves the computer. A display turned to portrait keeps the screenshots for now.
- If Windows stops the capture while it streams, as when the display changes size, Live Desktop goes back to still pictures at once and tries the video again a little later, instead of showing the last frame as if the screen had stopped.
- While you watch a Linux computer (an X11 session) in Live Desktop, the picture now streams as video at the display's own resolution (up to 2560 pixels wide) and up to 60 frames a second, where before Linux had no video, only a series of still pictures. With data saver on, it streams at 1280 pixels wide and 30 frames a second. Only the part of the screen that changed is read and converted, so a still screen costs almost nothing. The Agent encodes the video itself, so there is nothing to install: a page you scroll at 2560×1440 streams at about 60 frames a second with about one processor core, and a picture that stops changing sharpens within a moment. Protected windows, such as password managers, are still painted over before any frame leaves the computer.
- If the display can no longer be read while it streams, as when the X server goes away, Live Desktop goes back to still pictures at once and tries the video again a little later, instead of showing the last frame as if the screen had stopped.

### Agent: Live Desktop on a locked Mac

- When a Mac's screen is locked, Live Desktop shows its lock screen, as pictures or video, and you can unlock it from Live Desktop in the Dashboard or the phone app. Your password is encrypted in the browser or on the phone to a key the Agent makes for that one unlock, typed on the lock screen one key at a time, and not kept.
- Your AI can lock the Mac's screen, and unlock it once you enter the password on its request in the Dashboard or the phone app. The AI never sees the password, and each password you enter is good for one try, so it cannot guess. You can remember the password on that Mac: each later unlock then needs one Allow, and a remembered password is used only to unlock that Mac's screen. The desktop app does not show these requests, since the screen is locked.
- Live Desktop in the Dashboard can lock the Mac too: its bar shows Lock computer while the screen is unlocked and Unlock computer while it is locked. The Mac locks as Control-Command-Q would lock it.
- When someone else is signed in at the Mac's screen, or it is at its login window, Live Desktop says which and shows nothing of it, where before the computer could show as unavailable.
- On a Mac several people share, when someone else is signed in at its screen, Unlock computer in Live Desktop opens your own screen beside theirs. You enter your password once: the Mac opens your account's own session through its Screen Sharing, the Agent unlocks it with the same password if it shows its lock screen, and Live Desktop shows it and takes your mouse and keyboard there. The person at the Mac keeps their screen, and nothing of theirs is shown. Lock computer locks your screen there and closes it; it then opens again only with your password. Screen Sharing must be on (System Settings > General > Sharing). Your AI cannot open it, and its desktop tools stay off while someone else is at the screen.
- Live Desktop and computer use stay on after you come back to your Mac's screen in a way macOS does not record everywhere, such as through Screen Sharing. Before, the Agent could decide you were not the user at the screen, and Live Desktop disappeared from the Dashboard until you signed in again.
- The phone app shows the lock screen, says why a locked computer shows nothing, and offers Lock computer and Unlock computer as the Dashboard does. The password is encrypted on the phone and the field is emptied as it is sent.
- Live Desktop can restart or shut down the Mac, from the Dashboard or the phone app, once you enter its login password. A Mac with FileVault on restarts past the FileVault screen to its login window. Once you have run `sudo remotelink login-window install` from your account, with background recovery on, your Agent starts at the login window, so the Mac is back in Remote Arc about a minute after it restarts, Live Desktop shows the login window, and you sign in from there with your password, sealed for that one sign-in as an unlock is. Your usual Agent takes over once you are signed in, and your AI never sees the password. Each person who shares the Mac can run the same command from their own account: after a restart, each one's Agent comes back in their own Remote Arc account, and each signs in only as themselves. Without that, or on a Mac without FileVault that does not sign you in by itself, Restart is still offered, and says first that the Mac stays offline after it restarts until someone signs in at it, and offers to set the Mac up to come back: you enter your password once, encrypted as for a restart, and the Agent runs that command for you and turns on background recovery. A shut-down Mac stays off until someone turns it on at the computer. Either starts a minute after you confirm. Your account on the Mac must be an administrator. The password is encrypted to a key the Agent makes for that one action, checked once, and given only to macOS; it is never on a command line or kept. No AI can restart or shut down the Mac this way.
- Live Desktop can restart or shut down a Windows PC or a Linux computer too. On Linux it takes your login password, sealed and checked once with sudo as on a Mac; your account must be in the sudo, wheel or admin group. Windows cannot check a Microsoft account's password, so there you only confirm, and anyone using the PC sees a notice first. Restart is offered where the Agent starts when you sign in: on Windows, its sign-in start; on Linux, its enabled service. Unless the computer also signs you in by itself (on Linux, or lingering is on), Restart says first that it stays offline after it restarts until someone signs in at it.

### Agent: connects on a busy Mac

- On a Mac, the Agent no longer waits to connect while it checks whether macOS can encode Live Desktop's video. The check runs in the background from the start. When macOS is slow to answer, the computer connects and can be stopped as usual, Live Desktop sends pictures, and video is offered from the next connection once the check passes.

### Agent: remembers a secret your AI asked for

- When you choose to remember a secret your AI asked for, the Agent keeps a key of its own on the computer, and the value is encrypted to it, so only that computer can open it. The next time your AI asks for it there, one Allow on the Dashboard, the phone or the desktop app uses it. On another computer, you enter it once and can remember it there too.

### Agent: reports background commands as they start and end

- When a command running in the background starts or ends, the Agent says so within a few seconds instead of at its next regular check-in. The next background command can then start soon after the last one ends. Older Agents keep working as before.

### Agent: tells the Dashboard when browser tasks change

- When a browser task starts, ends, needs you or moves to another site, the Agent tells the Dashboard at once. Its lists of browser tasks update right away, and the Dashboard asks the computer about them far less often. Older Agents keep working as before.

### Background process history

- The paired Agent keeps a bounded local history of hashed process handles, timestamps and states. It can explain why output is missing after expiry or a restart. Commands, input and output stay out of this history.

### Desktop app: secret requests and notices

- Waiting for you lists an AI's secret requests for this computer above the file approvals. Type the value and send it, encrypted in the window to this computer's key, or Allow a value remembered here. The menu counts them with the approvals.
- A system notification says when an approval or a secret request arrives while the window is in the background.

### Desktop app: says when a new version is out

- On a Mac or Windows PC, the desktop app checks for a newer version when it opens and twice a day. Once the new installer is ready, a banner names the version with Download update and Not now, and Settings keeps a Download update row under the version until you install it.
- Each request the desktop app sends to RemoteArc names the app, its version and the system, such as `RemoteArc-Desktop/0.9.2 (macos)`.

### Desktop app: reloads only what you can see

- The desktop app reloads this computer's state only while its window can be seen: every 15 seconds while it has focus, once a minute behind other windows, and not at all while it is minimized or hidden. Coming back shows fresh data at once. Running processes and recent activity load only while the Activity page is open.
- Arc in the desktop app and the phone app keeps checking for a reply after one check fails, instead of stopping until the conversation is opened again.

### Phone app: frosted glass

- On iPhone, the tab bar and each tab's header are frosted glass, with the page scrolling beneath them. In Live Desktop's full screen the controls float over the picture on the same glass, and fade a few seconds after you last touch them; a tap on the picture while you only watch brings them back. Android keeps solid bars, because its blur cannot see the video.

### Phone app: says who did each thing in Activity

- Activity on the phone names who acted on each row, as the Dashboard does: your AI app, Arc, a routine, an Agent Orchestration agent or a shared file link. An app without a name reads as Unknown app instead of leaving the row without one.

### Phone app: notices open where something waits for you

- A tap on a notice that a routine waits for your decision opens Tasks and routines; that Arc waits for your OK opens the conversation; that a project's coordinator asks you to choose opens the project; and that a browser task needs a step opens that task in the Dashboard.

### Phone app: questions to start with in the Arc tab

- The Arc tab shows the same four questions as a new Arc chat in the Dashboard: check my computers, what Arc can do for me, which apps are connected, and free disk space. A tap sends the question to Arc in a new conversation.

### Phone app: approve what Arc does after reading outside content

- When Arc has read mail, a web page, a file or App data and wants to send, change, delete, run a command, schedule or hand off work, the conversation shows a card with exactly what will run, with Allow once and Don't allow. A step you did not allow says so.

### Phone app: Delete account says what went wrong

- When Delete account cannot load, it says so and asks you to pull down to try again, instead of showing an empty page. When a request to delete or cancel does not go through, only that error shows.

### Security

- Security improvements.

## 0.9.1 - 2026-12-07

### Agent: the npm package is now remotearc

- Start the newest Agent with `npx remotearc@latest`, or install it with `npm install -g remotearc`. Each release is also published as `remotelink`, so saved commands keep working. The Homebrew formula, the native installer and the `remotelink` command they install are unchanged.

### Agent: Live Desktop video on Windows and the phone

- On Windows, Live Desktop's picture plays as H.264 video encoded by Windows itself (Media Foundation), as it already does on a Mac, with nothing else to install. A computer whose Windows cannot encode keeps sending pictures.
- The phone app plays Live Desktop as video, as the Dashboard does, and goes back to pictures when the video cannot connect or stalls.

### Security

- Security improvements.

## 0.9.0 - 2026-12-06

### Agent: Live Desktop

- Live Desktop, a remote desktop built into Remote Arc: watch a computer's screen as it happens from the Dashboard or the phone app, with Remote Arc's pointer and your own in different colours and a ripple where the AI clicks. Protected windows stay masked, a locked screen is never shown, and capture stops when nobody watches or a view goes unused.
- With the owner's "Use from Live Desktop" switch on, the owner can use the computer's mouse and keyboard from the view and pause or resume the AI. The person always wins. Typing goes straight to the computer, including input methods such as pinyin and a phone's keyboard, and touch screens get a row of Esc, Tab, Enter, Backspace and arrow keys.
- Live Desktop sends only the parts of the screen that changed and paces frames to the computer and the connection. Data saver sends a smaller picture, on its own when the connection is slow, or always or never as chosen in Settings.
- On a Mac, the picture can play as H.264 video encoded by macOS itself, with nothing else to install. Where video is not offered or fails, Live Desktop goes back to pictures.
- Every kind of AI (a conversation, Arc, a routine or an Agent Orchestration agent) uses the desktop with its own consent and one at a time, viewers see which kind is working, and an AI on the desktop can ask the owner for help.
- A computer that cannot offer desktop control says why (Wayland, WSL, no display and others).
- The Agent reports each disk's free space, a laptop's battery, the operating system, the processor and when the computer started, for a computer's details on the Dashboard, the desktop app and the phone app.

### Desktop and phone apps

- Remote Arc for Mac and for Windows include this Agent, so Live Desktop works once the app is installed and desktop control is turned on for the computer.
- The desktop app's Overview shows About this computer (processor, system, time on, battery and each disk), its Settings gain Devices, and every switch is the product's square blue one.
- On a computer paired with another account, the desktop app says how to manage it (sign in with that account) or use it from your own (ask the owner to share it), and offers to switch account.
- The phone app opens Live Desktop from each computer, and its Settings lists desktop control for each computer with Live Desktop's data saver and first screen.
- The phone app's Arc conversations show the model's thought process, folded under a step or above an answer, and open it with a tap.

## 0.8.2 - 2026-12-03

### Agent: resumable file transfers and coding sessions

- Large uploads and transfers between paired computers can resume after the Agent restarts. Transfers upload parts in parallel and support files up to 50 GiB, subject to access and usage limits.
- Agent Orchestration supports Antigravity and lets Claude Code keep a live session in an additional signed-in account. Claude Code also honors the computer's protected-path rules when running in an orchestrated workspace.
- Browser Runner snapshots now include controls that handle clicks through scripts. On macOS, the Computer Use notice fits its message.
- The Windows Agent looks for the Codex CLI included with the Codex desktop app and reports when Codex refuses to start its sandbox.

## 0.8.1 - 2026-11-25

### Agent: a signed Remote Arc.app on the Mac

- On a Mac, the Agent's background service runs as Remote Arc.app, signed with Remote Arc's Developer ID and notarized by Apple. System Settings (Screen Recording, Accessibility, Login Items) shows it as Remote Arc with its icon instead of `remotelink`, and permissions given to one release carry over to the next.
- Agents installed with Homebrew, npm or the curl installer fetch the signed Remote Arc.app of their own version on a Mac and run their background service and updates from it. The app is used only when its archive matches the checksum published on GitHub, its signature is Remote Arc's and it reports the same version; otherwise the Agent runs as before.
- The Agent records why it stopped (the operating system, a Dashboard stop, pause or update, a local stop, or another process taking over), so a computer that went offline can be explained without the system log.

### Desktop app

- Remote Arc for Mac: the desktop app, now for macOS, signed and notarized. `Remote-Arc-macos-universal.dmg` is attached to this release and runs on Apple silicon and Intel Macs. The Agent inside it is the signed Remote Arc.app.

### Cloud service

- Agent Orchestration (Beta): choose the model and reasoning effort for Claude Code, Codex and Gemini CLI. Before an agent starts, each computer and folder is checked (Git repository and branch, agent installed, version, signed in), with what to fix.
- Website downloads are counted per day and download, with nothing stored about the visitor.

### Website

- `/downloads` offers the Mac app first on macOS, with the curl installer for the Agent alone.

## 0.8.0 - 2026-11-23

### Agent: computer use on Windows, macOS and Linux

- Computer use: with the owner's per-computer switch on, an AI client can see the screen and use the mouse and keyboard through `desktop_snapshot` and `desktop_act`, on Windows, on Linux in an X11 session, and on macOS. The person always wins: moving the mouse or typing stops the AI, a locked screen or screen saver is refused, and an "AI is using this computer" notice stays on screen and out of screenshots. Password managers and system sign-in prompts are protected.
- On a Mac, computer use needs Screen Recording and Accessibility for the Agent; the first call asks macOS to show both in System Settings. Text is pasted and the clipboard put back, so Chinese, emoji, line breaks and tabs type correctly with any keyboard layout or input method.
- Agent Orchestration: the Agent runs Claude Code, Codex and Gemini CLI conversations for the Dashboard, in a worktree of their own or in a trusted folder itself, answers their permission questions as you decide, continues sessions already on the computer, and stops a session after two idle hours or when the Agent stops.
- Background commands report separately from foreground ones, and the Agent keeps to the plan's limit on background commands running at once, refusing more with `BACKGROUND_TASK_LIMIT` before anything starts.
- An Agent started by the desktop app prints its pairing code for the app to approve with its own sign-in, instead of opening a browser.
- The background connection is on by default for every way of starting the Agent (npx, the native binary and the desktop apps), so a computer stays online after its terminal closes. Turning it off in Dashboard → Devices or with `--no-background` is kept; `--foreground` never turns it on. Before, a Mac paired from the browser could finish setup with it off.

### Desktop app

- Remote Arc for Windows: an app for this computer with the Agent inside. Sign in once and it sets the computer up by itself; it shows the computer's state, load, approvals and work, changes its access and trusted folders, and opens Claude or ChatGPT, or their setup guide when Remote Arc is not connected there yet. Its installer, `Remote-Arc-Setup-windows-x64.exe`, is attached to this release. It is not code-signed yet, so Windows SmartScreen asks you to confirm the first run.

### Cloud service

- `desktop_snapshot` and `desktop_act` are offered to MCP clients for computers whose owner turned computer use on, with screenshots returned as images. Routines, Arc runs and file links cannot use them, because nobody is there to take over. Computer use is a Pro and Max feature.
- Plans set how many background commands run at once across an account's computers; Free runs one.
- Agent Orchestration in the Dashboard: agents side by side, with their replies, tool calls, approvals, usage and pull requests.
- Gmail and Google Drive Apps use their own Google sign-in, separate from Remote Arc's Google login.

### Website, Dashboard and billing

- Computer use and Agent Orchestration product pages, guides and plan lines; the home page answers what Remote Arc adds to ChatGPT and Claude, and has a new layout.
- New routine offers two ways to make a routine.
- Install commands recommend the curl installer first, and the first pairing steps are smoother.
- The pairing page shows the background connection's state instead of a switch, has clearer permission cards and one guide button per AI client, and fits phones better. The theme switch has sun and moon icons.
- Trial emails follow the card-backed Pro trial.

## 0.7.3 - 2026-11-16

### Agent: calls run on a wrong clock, and clearer path errors

- A computer whose clock is wrong no longer refuses every call with `DEVICE_CALL_EXPIRED`. The Agent reads call deadlines against the Relay's time, so a clock that is minutes or hours off (for example a wrong time zone with automatic time turned off) still runs calls; a call past its deadline is still refused.
- A file tool that fails because the path does not exist, access is denied or the path is the wrong kind now starts its error with `PATH_NOT_FOUND`, `FILE_PERMISSION_DENIED` or `PATH_TYPE_MISMATCH`, the same on macOS, Linux and Windows. The system's own message, path included, follows the code.
- `start_process` with a working folder that does not exist, or that is a file, fails with `PATH_NOT_FOUND` or `PATH_TYPE_MISMATCH` naming that folder. Before, Windows reported "The directory name is invalid." and macOS and Linux reported the shell itself as missing.
- `list_processes` that runs past its 15-second limit fails with `PROCESS_LIST_TIMEOUT` and returns promptly, instead of an empty "Could not list processes" after waiting longer. On Windows it suggests `details=false`, which is faster.

### Cloud service

- Missing, denied or wrong-kind paths from the Agent are reported to the AI client with those fixed codes, including from Agents before 0.7.3, instead of an unrecognised tool error.
- Fixed messages from Browser Runner and the Remote Arc Browser extension, such as a page that changed since it was read, a tab that is no longer shared or a browser that did not start, are reported with their codes instead of an unrecognised tool error, including from released Agents and extensions.

### Website, Dashboard and billing

- Free: after the 10,000 monthly calls, the slow lane keeps reads, process status, stopping processes and Undo available, and pauses file changes, commands and App actions until the reset. Routines stop before changing anything on a Free account past its allowance.
- A 7-day trial of Pro or Max, monthly or yearly, with 300 Arc Credits, starts at checkout with a saved payment method and becomes the chosen plan unless it is cancelled in Billing settings. A reminder email is sent two days before the first charge. (Since retired: no reminder email is sent before the first charge.)
- Pro to Max takes effect at once, with Pro's unused time credited, after you confirm the amount. Downgrades and yearly to monthly take effect at the end of the paid period.
- Slack and webhook notifications for routines: decisions waiting, automatic repairs, failed runs and notify steps. Plans without notifications show what they do and one way to Pro.
- Pricing names the hosted model families that are live, says "data transfer" instead of "file transfer", and shows Free's write limit under its calls.
- Dark mode primary buttons are plain white; checkboxes and switches are redrawn. The paused-computers card, the empty devices page and the paused-MCP resume button have real buttons.

## 0.7.2 - 2026-11-14

### Source and releases

- Remote Arc's client source is public at `github.com/Remote-Arc/remote-arc`, and releases are built and published from it, so npm provenance and GitHub Releases point at public commits. The cloud service is developed in a separate private repository.

### Agent

- A write, edit or Undo that cannot start before its call expires, for example behind a file lock held by antivirus or a sync client, is refused with `DEVICE_BUSY` and nothing changed, instead of timing out and possibly running later. A retrying AI client no longer writes twice or writes stale content.
- Writes no longer read every Undo record first, so they stay fast on computers with a long Undo history.

### Website, Dashboard and billing

- A page opened before a release reloads once instead of going blank when it needs a file the release removed, for example on "Update payment method".
- When a subscription renewal charge fails, the plan stays active for 7 days while Stripe retries, and a later successful charge keeps the original renewal date.

## 0.7.1 - 2026-11-13

### Downloads and the Homebrew tap move to Remote-Arc

- Homebrew now taps `remote-arc/remote-arc` from `github.com/Remote-Arc/remote-arc`, and the formulas, the npm launcher's fallback and the install page download from Remote-Arc's GitHub Releases. Remote Arc's own download mirror is still tried first.
- If you installed with Homebrew before, re-tap once: `brew untap yaohuangguan/remote-arc`, then `brew tap remote-arc/remote-arc https://github.com/Remote-Arc/remote-arc` and `brew install remote-arc/remote-arc/remotelink`.

### Agent and installers

- After a first install, the installer starts the Agent, and the Windows executable shows the Remote Arc logo.
- Background Agents on Linux, macOS and Windows can be updated from the Dashboard with "Update now", and the update card shows its progress inline. The Agent checks the release against GitHub Releases itself and refuses while work is running. Agents from 0.7.1 on can take later releases this way; older Agents keep the copy-command upgrade.
- After an update, the Agent removes older release files once the new background service is running, and keeps the previous stable release so going back one version needs no download.
- An Agent left waiting for pairing with nobody at the computer slows down and stops polling instead of polling forever.
- An upgrade handoff that was cancelled is reported as cancelled instead of failed.

### Safety Guard

- The owner of a computer can allow shutdown and restart for it, in File boundaries & recovery on the Dashboard. It is off by default; disk erasure, raw disk writes and deleting system folders stay blocked either way.
- `systemctl poweroff` and `reboot`, `loginctl`, `init 0` and `6`, `Stop-Computer` and `Restart-Computer` now count as shutdown and restart commands. Commands such as `systemctl restart nginx` are not affected.
- Ordinary deletes the delete guard refused now run: contents of `/root` and `/srv`, an app's own folder under Program Files, and paths built from `$(pwd)` or `$PWD` when the working directory is known. The folders themselves, credentials folders such as `/root/.ssh`, and Program Files' shared parts stay protected.

### MCP

- New `fleet_run` tool runs one command, file read or directory listing on several computers at once (up to 25) and returns each computer's result. Targets are always named, or `all_devices` is set explicitly; computers that cannot take the call are reported as skipped with the reason.

### Website, Dashboard and email

- Free accounts see what happens after their 10,000 monthly calls before they reach it, and each pricing card shows the plan's full terms.
- Lifecycle emails were redesigned: the welcome email follows setup progress, and a reminder follows a day later if setup is unfinished.
- Overview shows size-matched loading placeholders.
- Manage individual skills shows each switch with a plain name and help text instead of the MCP tool name.
- A plan paid with Link from a US bank account is now granted. Before, the payment went through but the plan was not applied; refunds and disputes of such payments now also revoke what they granted.

## 0.7.0 - 2026-11-09

### Free, Pro and Max plans with computer limits

- Offer Free, Pro and Max plans, with Connect Unlimited now sold as Pro. Each plan publishes how many computers it covers; computers beyond the current plan's limit are paused, never unpaired, and the owner chooses in the Dashboard which ones stay active. Paused computers return on their own when the account subscribes again. Existing Connect-only subscribers can switch to the current Pro offer.
- When a Free account uses its monthly Connect calls, it gets a one-time 7-day trial of unlimited Connect calls, then a slow lane of 2 calls a minute until the monthly reset, instead of a hard stop. Accounts that have subscribed before do not get the trial. MCP answers an exhausted quota with an upgrade link. (Since retired: the card-backed Pro or Max trial replaced this automatic trial, and Free past its allowance keeps only the read-only slow lane.)
- Offer Pro at US$149/year with monthly Arc Credits, and resume or replace an unfinished checkout instead of failing.

### Agent: pushed approvals, own download mirror and Linux recovery

- The Relay signals the Agent when a write approval is created, so a terminal sees it immediately instead of polling every 8 seconds; it still checks every 5 minutes as a fallback.
- Installers and upgrades download native Agent files from Remote Arc's own mirror, checked against the release's `go-binaries.json` and `SHA256SUMS`, so a GitHub download outage no longer blocks installs.
- Linux background recovery keeps running after the user logs out and starts at boot (systemd linger), also for installs made by older Agents. The Agent establishes its wake signal before advertising a session.

### Dashboard, website and reliability

- The Dashboard follows a live change feed instead of 5-second polling, and browser tasks appear in pending approvals.
- Build Agent Playbook into the Skill catalog, and send welcome, trial and plan confirmation emails.
- Production releases no longer lock the database while migrating, production is probed every minute, and a regression suite checks the live site after every release.

## 0.6.6 - 2026-11-03

### Mac connection recovery and clearer execution health

- Reconnect the Go Agent after suspension or long peer-signal gaps before reading buffered calls. Reject expired Relay dispatch deadlines before starting an operation, while retaining pairing and legacy compatibility.
- Request macOS system sleep protection on AC power during explicitly authorized task keep-awake leases. Preserve bounded expiry, renewal and release; allow the display to sleep. A ten-minute closed-lid test passed on the tested Intel Mac; this does not enable an idle always-on mode or guarantee every Mac power state.
- Package the post-0.6.5 native fixes in a new release: the complete Go runtime, browser cold-start and authorization handoff reliability, Windows file-replacement retries and owner-scoped one-time secret handoff.
- Show expired device signals and unconfirmed execution responses, and provide an owner-only connection recovery check. Never automatically replay an uncertain operation.

### Apps Beta and website

- Add Google Apps Beta requests while keeping basic Google sign-in separate. Google Apps call contents are kept for seven days; Google Apps verification is still separate from Beta access.
- Add a compact monthly request estimate on the homepage, clearer support replies and unsubscribe pages, and a retryable task-page error fallback.

## 0.6.5 - 2026-10-28

### Dashboard browser authentication and reliable process admission

- Add per-device, exact-website Dashboard approval and revocation for OTP sign-in/registration and supported CAPTCHA controls. Snapshots report effective authorization; missing approval and outdated clients return actionable errors.
- Make legacy shared-tab fill and current action tools use the same OTP policy. Approved Runner verification providers expose visible controls and optional cropped challenge images; response tokens stay private, unsupported challenges retain human handoff and final submissions remain separately authorized.
- Record authentication permission changes without recording code values, and remove authentication codes from resumable URLs.
- Raise the default running-command limit from 32 to 64, configurable from 1 to 256 with REMOTEARC_MAX_ACTIVE_PROCESSES. Completed jobs no longer occupy running slots; retain at most 128 finished records for up to 30 minutes in both Go and TypeScript runtimes.
- Publish Remote Arc Browser 0.4.1 with Dashboard OTP enforcement and corrected legacy tool behavior.
- Promote the qualified Agent changes to the stable 0.6.5 npm/native release.

### Device tools, browser handoff and local media

- Add read-only Codex and Claude Code session/worktree discovery, filtered process details, credential redaction and bounded Git metadata. Last activity is metadata, not proof that another agent is still running.
- Expose scoped Skill search/read and a generated bilingual directory of 43 Remote MCP tools. Skills are instructions; executors, downloads and account permissions remain separate requirements.
- Hand off delayed browser verification, retain unverified final-submit records, support explicit waits for page/upload/network and user-completion conditions, and report missing fields/uploads after restart without storing their values.
- Provide an owner-only, view-only browser stream while the Dashboard is watching, with bounded memory-only frames, heartbeat expiry and cancellable viewport capture. Remote input is not included.
- Let managed process status wait locally for output or completion, up to 40 seconds. Preserve existing tools and policy grants during upgrades.
- Add OpenFilm/HyperFrames video, map and Whisper guidance with size-aware download permission rules. Windows synthetic video/map/subtitle outputs were verified; Qwen/ACE and the other systems' media paths are not yet verified.
- The earlier 0.6.5-rc.1 prerelease qualified the tool-capability changes; this release updates stable downloads, npm latest and Homebrew formulas to 0.6.5.

### Video uploads and clearer setup on Windows and WSL

- Browser Runner can attach video (mp4, mov, m4v, webm, up to 2 GB), audio (mp3, wav, m4a, up to 512 MB) and more document/image types (csv, xlsx, pptx, gif, webp). Rejections now return `UNSUPPORTED_UPLOAD_TYPE` or `UPLOAD_SIZE_LIMIT`.
- Automatic Codex setup works with Codex 0.163+, which rejected the empty connector-list cursor. When Codex cannot list its ChatGPT connectors, the message now says why and how to continue: `npx remotelink setup install --global --agent codex --skip-connector-check`.
- In WSL, a missing Claude Code or Codex now explains that Windows apps are configured by running `npx remotelink@latest` in Windows PowerShell.
- When an old global install makes `npx remotelink` run an older version than the running Agent, the message leads with `npx remotelink@latest` and labels `--force-update` as an explicit rollback.
- A manually dispatched stable publish now marks its GitHub release as Latest.
- On Windows, command output written in the console code page (for example GBK on Chinese Windows) is decoded instead of returned as mojibake.
- `start_process` now tells the AI which shell runs the command (`/bin/sh` or `cmd.exe`), how to use PowerShell, and when to raise the 5-second timeout or run in the background.
- A connection that predates a newer permission (for example Apps access) now explains that the person should reconnect Remote Arc in the AI app's connector settings.
- The Video Creator skill explains how to hand over or upload the finished video.

### Correct systemd service log paths

- Render literal systemd output paths so Linux and WSL user services can append Agent logs without non-absolute-path warnings. Preserve paths containing spaces, percent signs, quotes and Unicode. WSL lifetime and reconnect acceptance remain separate from this log-path correction.

## 0.6.3 - 2026-10-23

### Connected browsers, Slack conversations and responsive setup

- Keep Browser Runner task windows out of sight by default on desktop computers. Show or hide the same window without reopening the page or losing entered values, and return it out of sight when the user has finished a sign-in or other handoff. Computers without a display continue to use a windowless browser.
- Fix Slack account confirmation, clickable association links and member lookup. Linked users use their own Arc account, device access and allowance; failed verification now returns an explanation instead of silently dropping the conversation.
- Arc in Slack confirms each message at once and can show that it is working; these status updates never hold up a reply.
- Align homepage actions, security information and Arc links on phones. Use balanced columns on wider iPads and a shared content column on smaller tablets; retain the same alignment in English and Chinese.
- Replace the old stop/start upgrade instructions with one versioned command that hands over an older idle Agent, asks before interrupting active work, and preserves the device's recovery setting.
- Rewrite Connect setup into four concrete steps and clarify when to use the default Runner, the browser extension or the advanced existing-Chrome connection.
- Serialize browser extension submit reservations across tabs. Space-key actions and legacy click calls now use the same submission checks as ordinary clicks.
- Publish 0.6.3 native binaries for six targets, npm and Homebrew packages, with stable-only website downloads and refreshed browser extension packaging.

### Remote Arc Browser extension 0.4.0

- The extension can now work on its own in the user's browser, on sites the user allowed. `shared_tab_open` opens a tab there (in the background, in a "Remote Arc" tab group), signed in as the user is, and `shared_tab_act` clicks, fills (including rich text boxes such as comment fields), selects, checks, presses keys, scrolls, navigates, goes back, reloads, waits for text or a URL, fills a whole form in one call and closes tabs it opened. Each action waits for what it started instead of a fixed delay, and `snapshot=true` returns the page as the action left it.
- Sites are allowed one at a time through Chrome's own permission prompt: from the popup ("Allow AI on this site"), or from a page with one Allow button that opens when the AI asks for a site it may not use yet (`SITE_NOT_ALLOWED`). The popup lists allowed sites and removes them. A tab keeps access while it moves between allowed sites and is paused on any other. The extension still has no `<all_urls>`, `tabs`, `debugger`, cookie or password permission.
- Orders, payments, posts, comments, messages and submissions are final submits: they need `effect=submit` and an `idempotency_key`, a key is sent once (`SUBMIT_KEY_USED`), and the same form and button is refused under a new key (`SUBMIT_ALREADY_RECORDED`) until the earlier one is settled with `action=confirm`. English and Chinese button wording is recognised.
- Passwords, card numbers and file pickers are never filled; one-time codes can be, unless the user turns that off in the popup.
- Sharing a single tab works as before (read-only until Click & fill is enabled for it); a shared tab that moves to an allowed site keeps access.
- The popup and the new approval page use the dark Remote Arc website design.
- Already paired extensions need no new pairing: the Relay allows the new tools wherever the browser allows click & fill. An extension older than 0.4.0 answers `EXTENSION_UPDATE_REQUIRED` with a download link.
- The website's browser page, MCP reference, use cases and the browser skill describe the new behaviour, and CI runs the extension in a real Chromium against local test sites.

## 0.6.2 - 2026-10-23

### Browser Runner, native client setup and device upgrades

- Add Browser Runner (beta) to the native Go Agent: task-scoped Chrome, Edge or Chromium sessions, declared site boundaries, durable submit receipts and restart recovery. Enable it separately for each device in Dashboard.
- Let Browser Runner connect to the user's running Chrome with `browser=your_chrome`, reusing existing sign-ins in a task-owned window. Chrome 144+ requires remote debugging and approval for each new connection; tasks share a connection that disconnects five minutes after the last task detaches. Closing a task preserves the user's Chrome profile.
- Replace fixed action delays with page, network and DOM settling. Batch ordinary fields with `action=fill_form`, request the resulting page with `snapshot=true`, and wait for uploaded-file parsing. Older Agents receive compatible sequential field entry and snapshots through the Relay.
- Separate repeatable sign-in steps, intermediate form pages and final submissions. Intermediate steps settle from the next page's evidence; final submit, pay, book, post and send actions retain one-time dispatch and confirmation. A click that sent nothing can be retried with the same key until something leaves the page.
- Hand off only open CAPTCHA challenges, resume when they close, and report visible checkboxes as non-blocking attention notes. CAPTCHA response values remain secret and cannot be filled or read by the agent.
- Preserve browser profiles and saved sign-ins across conversations. Restarted pages report the labels of missing fields, choices and uploads without retaining their values; relabelled controls stay unverified until checked.
- Support filling one-time sign-in codes through authorized connected sources without recording their values. Each device can disable this with `browserRunnerOneTimeCodes=false`. Passwords and payment details are never typed from the conversation; CAPTCHAs still require the user.
- Add local saved sign-ins with `remotelink vault add` and `action=fill_secret`, constrained to the saved site and credential part. Use Windows DPAPI, macOS Keychain or a user-restricted credential file as appropriate. Completed browser sign-ins can be saved automatically and disabled with `browserRunnerSaveLogins=false`.
- Attempt Codex and Claude Code MCP setup independently in the background during normal startup. Preserve existing registrations, disabled entries, pairing and permissions; missing clients, uncertain inventories and setup failures never block the Agent.
- Discover official Windows npm client binaries in local and global prefixes, including nested native packages, without evaluating command wrappers. Add project-scoped setup inspection, read-only MCP, coding-session metadata discovery and repair commands; session discovery does not resume another agent.
- Replace an older idle Agent when a newer release starts, preserving pairing, permissions, pause state and recovery ownership. Active or uninstrumented Agents require terminal confirmation or explicit `--force-update`; unattended updates leave them running.
- Use `browser_runner_*` and `shared_tab_*` consistently while keeping cached legacy shared-tab tool calls working during upgrades. Existing AI clients should refresh their connector's tool list after updating.
- Add bounded CPU and available-memory telemetry and resource-aware Fleet placement, respecting device ownership, tool permissions, trusted directories, explicit OS requirements and Windows/WSL shared hardware. Active work is not silently migrated.
- Publish fresh 0.6.2 npm, six native binaries, SHA256 manifests and Homebrew formulas. The website's default Agent downloads and version badge use the latest stable release rather than the development package's RC version.
- Keep the shared Chrome connection alive until a task tab's closure is confirmed, then release it when idle. This avoids reporting a lost connection while Chrome is still finishing a close.

## 0.6.1 - 2026-10-11

### Native pause, resume and recovery fixes

- Pause a device from Dashboard without exposing its filesystem, terminal or process tools. The native Go runtime retains only an authenticated, supervised wake connection; an explicit owner-authorized request resumes execution.
- Preserve the paused state across worker restarts and foreground/background execution-lease handoffs, without allocating an execution core while paused.
- Disconnect Completely disables background supervision and login recovery, closes execution and wake connections, and requires a local restart before the device can reconnect. A paused device can also be fully disconnected.
- Restore capability-gated remote Stop Agent for supported foreground and background runtimes, and verify that the device actually disconnects before reporting success.
- Use a hidden, per-user Windows Script Host launcher for Windows login recovery and migrate owned legacy startup entries while preserving pairing. This remains user-login recovery rather than a privileged Windows service.
- Wait for an abandoned TS/Go execution lease to expire before Windows Go recovery; never take over a live execution owner.
- Migrate idle legacy macOS launchd Node/TS jobs to the native Go service, while preserving pairing and refusing takeover of an active foreign owner.
- Publish six native binaries, checksum manifests, npm and Homebrew artifacts under version 0.6.1. Keep existing 0.6.0 and RC release assets unchanged.

## 0.6.0 - 2026-10-09

### Native Go Agent and Execution Core by default

- Make the complete Go Agent the default for `npx remotelink`. Put the Go runtime in `apps/agent` and its independent filesystem/process/policy/Undo module in `packages/execution-core`; keep `apps/agent-ts` and `packages/execution-core-ts` as explicit `--ts` compatibility implementations.
- Keep device configuration and Undo snapshots in the existing local `~/.remotearc` location and preserve current operation contracts, guards and runtime fallback.
- Restore the Go terminal's colored status messages, readable connection and approval prompts, and approval expiry in the computer's local date and timezone. Keep journal files as plain text.
- Preserve Undo ordering during rapid edits and clock rollback in both engines, and retain recovery evidence when an atomic replacement may have succeeded before a synchronization error.
- Make file and Undo durability explicit, retaining the TS atomic default and Go durable default. Pairing, configuration and Go recovery checkpoints remain durable independently of workspace benchmark settings.
- Reduce Windows path-policy overhead with fresh native metadata handles while preserving junction, protected-path and alternate-stream checks without a path cache.
- Keep connection timestamps stable within a WebSocket session, record new session sequences, and normalize Go binary-file results in Relay file resources.
- Add reproducible Core and full-Agent benchmarks, two-hour Mac/Windows residency results, and Linux/macOS/Windows compatibility, race, recovery, process, journal and distribution verification.
- Publish six standalone `remotelink` binaries in one GitHub release, a primary Homebrew `remotelink` formula and the existing `remotelink-go` compatibility formula. Native installations need no Node.js. Keep `--go` as a compatibility alias and preserve one execution owner across both runtimes.
- Update the website download page, installation guide, GitHub/npm documentation and system architecture together. Pin embedded contract line endings and verify stable Homebrew checksums before merging.
- Keep TS recovery explicitly on `--ts`, including launchd, systemd, Windows supervision and child restart, so recovery cannot accidentally switch runtimes.

## 0.5.0 - 2026-10-08

### Complete native Go device runtime

- Add an opt-in complete Go device agent with native pairing, Relay connection, filesystem and process tools, Local Undo, task checkpoints, local MCP, execution logs and background recovery.
- Select Go with `npx remotelink@latest --go`; retain the TS default and explicit `--ts` fallback during the transition. Both runtimes share device identity and a single execution lease.
- Publish verified native binaries for Windows, macOS and Linux on amd64 and arm64, plus a Homebrew formula for installation without Node.
- Cover the Go runtime with three-platform race and integration tests, bidirectional TS/Go Undo and task compatibility, real MCP negotiation, native crash recovery and process cleanup.

## 0.4.8 - 2026-10-08

### Device-local execution logs in Dashboard

- Add a live Device execution log to Dashboard → Activity & details, read on demand from the paired computer's local Remote Arc operation log.
- Show recent tool calls, completion/failure state, reconnect and recovery events without turning the hosted audit store into a file-content or stdout archive.
- Keep logs local when a device is offline and surface a clear update requirement for older remotelink Agents that do not support on-demand log reads.

## 0.4.7 - 2026-10-07

### Pairing repair and clearer onboarding

- Make Forget device complete the full revocation lifecycle: live Relay sockets are disconnected immediately, and interactive CLI startup validates saved pairing before viewer/background attach so revoked local identities automatically stop old background owners, clear credentials and return to fresh pairing.
- Improve first-run onboarding readability with larger permission, workspace, recovery and connector copy, and render the ChatGPT/OpenAI mark correctly for dark and light themes.
- Keep the 0.4.6 controlled background handoff and runtime-version visibility improvements.

## 0.4.6 - 2026-10-07

### Safe Agent handoff and runtime visibility

- Fix in-place upgrades from lease-owning older background Agents: a known older worker now performs a controlled stop, lease release, bundle replacement and verified restart instead of leaving the new CLI as a passive viewer.
- Surface running Agent and installed recovery-bundle versions in Dashboard and flag devices that are behind the current CLI release.
- Restore the shipped product boundary to controlled remote-computer access plus deterministic durable Tasks; autonomous ordinary-Chat reasoning remains experimental and is no longer advertised as production capability.
- Hide experimental Agent Goal/source-decision tools from MCP.
- Keep core device discovery and computer tool calls working while the service is being updated.

## 0.4.5 - 2026-10-06

### Safer background upgrades

- Add safe in-place handoff from a known older background Agent to the current CLI release, preserving pairing/configuration while preventing dual executors. Unknown legacy processes continue to fail closed.
- Position Remote Arc explicitly as a persistent, permissioned agent runtime for computers the user already owns.
- Refresh the private ChatGPT Plugin release so ChatGPT re-discovers the full production MCP tool surface, including durable tasks and Agent Goals.
- Align the ChatGPT app submission metadata with all 31 production MCP tools, including binary file resources and persistent task controls.
- Add a runtime-surface contract check so Relay tool registration, app submission metadata, and the runtime positioning cannot silently drift apart.

## 0.4.4 - 2026-10-05

### Durable tasks and adaptive execution

- Unify goal creation around objective, explicit decision executor, finite plan budget and independent triggers; retain command automation as an explicit code entry.
- Add a versioned Dashboard contract and opt-in MCP goal contract while preserving legacy IDs and API defaults.
- Scheduled tasks start on time again, and resumed goals keep their queued events.
- Simplify device management, default to dark, fix monochrome client marks, move the tutorial to Connect AI and update platform/safety/task documentation.
- Show a recoverable unavailable state for malformed or failed responses instead of crashing.

- Retain the attached terminal and operation history when enabling recovery.
- Use a single execution lease; additional terminals observe logs and the daemon takes over after an owner ends.
- Add a hidden Windows login supervisor with bounded Agent restart backoff; require a live supervisor before reporting successful enable.
- Make macOS enable idempotent and fix launchd PID/state parsing.
- Separate verified recovery, supervisor status and execution/Relay presence in Dashboard. Disabling recovery preserves execution; stopping the background Agent is explicit.
- Write pairing configuration atomically, serialize setting changes, safely discard results for disconnected sockets, and reject local permission-profile changes while another Agent owns execution.
- Add native lifecycle and bundled attached-terminal regression checks.

## 0.4.3 - 2026-10-05

### Reliable background connections

- Fixed background-agent packaging so the copied standalone agent bundle includes its WebSocket runtime and no longer crash-loops on macOS.
- Windows background connection now uses the current user's Startup registry entry instead of Task Scheduler, avoiding administrator-only `Register-ScheduledTask` failures.
- Background agents now advertise whether the live socket is the background process, plus PID, version, and connection time for Dashboard observability.
- Dashboard distinguishes configured-vs-running background state and can repair or stop the live background agent.
- Disabling background mode can stop the background process immediately rather than only removing login autostart.
- Release CI now executes the copied standalone background bundle in addition to the installed npm package.

## 0.4.2 - 2026-10-05

### Publish artifact reliability

- Fixed the published ESM bundle so the `ws` runtime dependency remains external instead of being incorrectly bundled with CommonJS dynamic requires.
- Added a release smoke test that packs the npm artifact, installs it into a clean temporary project, and executes `remotelink --version` before publication.
- Carries the current 0.4 security model and evergreen npm/GitHub product documentation.

## 0.4.1 - 2026-10-05

### Broken ESM publish, superseded

- **Broken release:** the published CLI could install but failed at startup with `Dynamic require of "events" is not supported` because `ws` was incorrectly bundled into the ESM artifact.
- Superseded by 0.4.2.

## 0.4.0 - 2026-10-05

### Trusted Write Locations and Approval Broker

### Security and permissions

- Reframed persistent filesystem mutation scope as **Trusted Write Locations** rather than treating workspace roots as the AI's entire visible filesystem.
- Ordinary non-sensitive read-only file access can operate outside Trusted Write Locations.
- Added the **Approval Broker** for out-of-scope `write_file` and `edit_block` requests.
- Added approval decisions for **Allow once**, **Allow 10 min**, **Trust this folder**, and **Deny**.
- Added Dashboard approval handling and interactive terminal approval support.
- Bound approvals to user, device, OAuth client, OAuth grant, tool, target path, request, and arguments hash.
- One-shot approvals are consumed after successful execution.
- Sensitive Path Protection is enforced for remote MCP and can no longer be globally disabled through remote policy.
- Narrow sensitive-path exceptions remain available for explicitly required files or directories.
- OAuth authorizations are tracked and revoked per grant instead of collapsing all sessions for one client.
- Added request/client/grant attribution to security audit events.
- Narrowed Safety Guard matching to reduce false positives from commands that merely contain destructive keywords.

### Reliability and compatibility

- Stored security attribution, enforced sensitive-path protection and approval state.
- Added regression coverage for approval flows, scoped mutation, OAuth consent, grant revocation, automation behavior, and native execution across Linux, macOS, and Windows.
- Kept terminal execution as a separate high-risk capability; Trusted Write Locations are not described as an operating-system sandbox.
- Added compatibility handling so older agents that still report the legacy Workspace Scope error can trigger the new Approval Broker flow.

### Browser and product surface

- Updated Dashboard, documentation, pricing, use-case copy, and security messaging to reflect Trusted Write Locations and boundary approvals.
- Browser extension permissions remain separately controlled per tab and per device capability.
