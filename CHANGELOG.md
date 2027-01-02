# Changelog

All notable changes to Remote Arc are documented here.

## Unreleased

### Phone app and Dashboard: reading back in a chat stays where you put it

- Scroll up a little in a conversation while a reply is still coming in, and it no longer jumps back to the newest message. It follows again once you are back at the end, send a message, or tap the arrow.

### Dashboard and phone app: an offline computer on an old Agent says so

- A computer that is offline and last connected on an Agent older than 0.9.9 now says its Agent is out of date, names that version, and shows the command to run on it to update. A computer on 0.9.9 or newer, one whose version is not known, and one somebody shared with you say nothing new.

### Phone app: Muse and OpenCode show their own logos

- On the home screen, in AI connections and in Permissions, a Muse or OpenCode connection now shows that product's logo instead of a generic plug.

### Phone app: team cards and the merge button keep their words whole

- On a lead's team card, what an agent is doing now shows up to four lines instead of stopping after two, ending with an ellipsis when it is longer. On an agent's changes, the merge button stays on one line, with a long branch name cut short instead of folding the button onto two lines.

### Phone app: signing out forgets an unfinished install

- If you sign out while an AI is still being installed on a computer, that half-done step is forgotten, so signing in with another account does not show the previous account's install still going.

### Phone app: an offline computer's words leave when it comes back

- A screen that says a computer is offline now notices when it comes back and updates by itself, so there is no need to leave the page or pull to refresh.
- Live Desktop waits for an offline computer too: the picture comes by itself once the computer is back, without Try again.

### Phone app: the … menu stays put while Live Desktop connects

- While Live Desktop is connecting, the … menu at the top is already where it will be once the picture arrives, with the divider and a faded Hide controls beside it, so it no longer jumps sideways when the picture comes. Where the picture will not come by itself, only the round … menu shows, as before.

### Phone app and desktop app: shortcuts of your own in Arc

- The buttons of a new Arc chat are your own list now, the same one as on the Dashboard. Make a shortcut, edit it, put them in order, or remove one. A press sends its words, or puts them in the message box first if you choose that.

### Phone app and desktop app: choose when Arc asks you first

- Settings has a choice of when Arc asks before it acts: every time, when needed, or Automatic, which no longer asks about commands that only look or about edits to ordinary files in your trusted folders. You stay on when needed until you change it. The choice is one for your account, so it is the same on the Dashboard.

### Agents and your lead: how full the conversation is

- Under the message box, a small bar shows how much of its AI's memory for the conversation is used, on the Dashboard and in the phone app. Press it to see what fills it and how soon Claude Code compresses it by itself, or to compress it now where the AI can. Claude Code and Codex show it from this version of the Agent on.

### Desktop app: the same words as the Dashboard and the phone

- In Chinese, Settings and its messages now call your RemoteArc account 账号 and say 再试一次 to try again, as the Dashboard and the phone app do.

### Desktop app: buttons that ask first work again

- Stop the Agent, Pause all AI, stopping a process, Undo, emptying the deleted files RemoteArc keeps, removing a trusted folder and moving a computer to Full access did nothing when you pressed them. Each now asks you first in the app's own window, and does it once you agree. Undo names the file it changes.

### Desktop app: your routines and skills, in the app

- Routines is in the app's menu, under Arc: the same page as on the Dashboard, with nothing to open in your browser. Links to a routine in Arc's answers open there too.
- Skills is below it: what you have installed, the library and importing one. Try in chat opens the app's own Arc with that skill chosen.

### Agent: commands in your conversations with agents

- Type / in a conversation with an agent or your lead to see the commands its AI has, such as /compact and /review, and RemoteArc's own /usage and /model, which use none of your plan. Codex runs its /compact and /review from this version of the Agent on.

### Agent: sign in for a browser task from wherever you are

- When a browser task stops at a website's sign-in page, you can now answer on a sign-in card in the phone app, the desktop app or the Dashboard, instead of going to the computer. It shows the site's address, whose task it is and on which computer, and asks for the account and password, or for the code the site sent. Your computer types them into that site's own sign-in form and the task goes on; your AI never sees them.
- Choose Remember to keep the password on that computer. Each later sign-in asks you first, and you can always allow a site, which you can undo on the Security page.
- For a site that needs a passkey, a Google or Apple account or a check that you're human, the card says so and shows how to go on: on that computer, or in your own Chrome.

### Desktop app: a notice when a browser task waits for you to sign in

- The sign-in card is at the top of what waits for you, and a notice says once that a task is waiting.

### Phone app: a new look for the pages where you give a password or key

- The box to fill comes first, with what it is for above it and who asks, on which computer and until when below it. The sign-in card for a browser task looks the same.

### Agent: sign in through a pop-up window

- Browser tasks can now sign in on sites that open a pop-up window for it: the task works in the window and returns to the page when it closes. The window keeps to the sites the task named.

### Phone app: commands in your conversations with agents

- Type / in a conversation with an agent or your lead to see the commands it can run, and /usage for how much of the plan is left.

### Phone app: choose a computer's version

- On a computer's page, Switch version updates it to the newer LTS or the latest release, this once. Pages that say a computer needs an update open that page.

### Phone app: a Claude Code cloud session, where you choose a computer

- When you start an agent with Claude, the list of computers ends with your Claude Code cloud sessions.

### Desktop app: a Mac's screen permissions count again

- On a Mac, the screen and control permissions you gave the Agent also count when the desktop app starts it, so Live Desktop works right after you install or update the app. If you gave them, or access to folders such as Documents, to the app instead, macOS asks you once more.

### Phone app: find a lead or an agent

- Search the Agents list on your phone, and see all your leads grouped by folder.

### Desktop app: RemoteArc in Codex, Claude Code and OpenCode

- If Codex, Claude Code or OpenCode is on this computer without RemoteArc, the page of this computer says so, with the account it is signed in to where it tells. Press Add, allow it once in the browser that opens, and the next session there has RemoteArc.

### Agent: when a Mac waits for you

- When a file in a folder such as Documents takes too long on a Mac, your AI now says that macOS may be waiting for your permission, and asks you to look at the Mac's screen.

### Phone app: a new first page

- Before you sign in, the first page shows what RemoteArc does. Continue with Apple, Google or email from there, and that one opens at once.

### Phone app: a clearer start

- Before your first computer, Overview is one short page: send its download link from there, and the computer appears by itself once it is signed in. You can ask Arc right away, without a computer.
- Pages with nothing on them yet say what they are for and what to do next, and a page that cannot load says whether it is your connection or us.

### Phone app: your leads and agents on one page

- Agents lists your leads, projects, groups and agents, and says first which of them wait for you. The lead you spoke with last opens at once, and one tap shows its team.
- You can start a new agent without choosing a folder first: it works in a RemoteArc folder of its own. Any other folder is still one tap away.
- The message box shows which AI and model your lead runs on. Choose another model there and the lead keeps it, from its next turn on.
- Send your lead or an agent a photo without writing a word. In the conversation you see the photo itself, and a tap opens it.
- Choose which AI leads a new conversation. More AIs than Claude Code, Codex and Antigravity can be there; the app lists what your account offers.
- On a computer without an AI, the app shows which you can add and installs and signs one in from your phone. You can also go to another of your computers from there, without installing anything, and an install goes on meanwhile.
- A photo or file you send while your lead works waits in the conversation, goes out when it finishes its step, and can be taken back until then.
- Pin, rename, archive or delete any lead or agent from its menu.
- You see how much of each AI's plan is used, of its 5 hours and of its week.
- Settings > Agents > Import a session brings in a Claude Code or Codex session from your computer, or a Claude Code cloud session, and you carry on with it on your phone. Nothing comes in by itself.

### Phone app: Arc's friends

- Friends, in the menu, are Arc's helpers. Each is good at one thing and has a face of its own. Add one with a tap, or change its name, face and how it works.
- In a chat with Arc, type @ to call a friend. Each one answers under its own name and face.

### Phone app: Arc remembers by itself

- Arc remembers what the names you use mean, what you are working on and how you like things done. A line under its answer says what it remembered, updated or forgot, and Undo takes it back.

### Phone app: what Arc remembers

- Memory, in Settings, shows everything Arc remembers about you. Add, change or remove something there, forget everything, or turn memory off.

### Phone app: settings in two steps

- Settings shows its groups on one short page. Open a group to change what is in it.

### Phone app: Arc in your colour

- Choose Arc's colour, and on Pro and Max its skin. It looks the same on the web and on every phone you sign in on.

### Phone app: Arc without a computer

- With no computer linked, Arc's empty page offers what it can do from the phone alone.
- When Arc reads web pages for you, each site it visited is one line with how many pages it read, and the sites are under its answer to open. When it asks before opening a page, it names the whole address.

### Phone app: a computer's AI connections, by product

- On a computer's page, several connections of one AI are one line that says how many there are and how many are off. Press it to turn each one on or off.

### Phone app: one Browser switch

- The Browser switch of a computer is now over both browsers AI can use there: its own, and your Chrome with the RemoteArc extension. Off turns both off, on gives back what was on, and the line under it says how each stands.

### Phone app: allow a command outside your trusted folders

- When your AI asks to run a command in a folder that is not one of the computer's trusted folders, you can read the whole command on your phone too, then allow it once or trust that folder.

### Phone app: tables in Arc's answers keep their numbers whole

- In a table in Arc's answer, a short cell with a price, date or number, such as "3 seats", stays on one line, and longer text wraps between words.
- A soft shade at the table's edge shows when there is more of it to the side.

### Phone app: who did it

- Activity names who did each thing: your AI app, a coding agent such as Codex, or you. RemoteArc's own checks of a computer are one line, which opens to all of them.

### Phone app: questions send when you answer the last one

- When Arc or your coding agent asks you a few questions, each answer moves you on to the next one you haven't answered, and answering the last one sends them all. There is no step to check them first. Choosing several options, or writing your own answer, still needs Next or Send. If the answers can't be sent, they stay on the card with Send again.

## 2.0.0 - 2026-12-30

### Agent: one AI leads the rest

- On the Agents page you can talk to one agent, the lead, and it runs the others. It opens more Claude Code, Codex and Antigravity agents, tells each one what to do, and brings the results back to you.
- The lead shows you its plan before it starts, which you can turn off, and merges the way you tell it to. When the plan of one AI runs out, another AI you have signed in to takes over the work.
- You see how much of each AI's plan is used, of its 5 hours and of its week.
- With many leads, you can put them in a column on the left, grouped by folder, and find one with Ctrl K (⌘K on a Mac).
- Claude Code needs this version of the Agent to lead. Codex can lead with 0.9.9 too.
- Besides Claude Code, Codex and Antigravity, your agents can be Grok Build, OpenCode and Muse Code. They run on your own computer. OpenCode works without an account; the others use yours.
- Agents run commands, so the computer they work on needs full access. Where it has less, one press in Agents turns it on.

### Agent: carry on with sessions you already have

- Bring in a Claude Code or Codex session that you started on your computer, and carry on with it as an agent or as a lead. Nothing comes in by itself.
- Connect a Claude Code cloud session and carry on with it here. You see what it says while it works, and answer its questions on the same page. It needs RemoteArc's plugin in your Claude account, and a computer signed in to that account to send your messages.

### Agent: see when a computer won't come back after a restart

- If RemoteArc is turned off in a Mac's Login Items, or in Windows' startup apps, the Dashboard and the apps now say that the computer is connected but won't come back after a restart. One button opens the right settings on that computer.
- Turning off "Stay connected in the background" on a newer Mac no longer says that it failed when it worked.

### Agent: it says RemoteArc

- The Agent calls itself RemoteArc in its messages, in the terminal and its log, in what it tells your AI, and in Windows' Task Manager. The app's file on a Mac, its folders and the background service keep their names, so nothing has to be set up again.

### Agent: browser tasks

- Browser tasks go on sooner after opening a tab, menu or option on a page where something keeps moving, and after moving to a new page.
- Security improvements.

### Agent: write to Claude Code and Codex while they work

- A message you send to a Claude Code or Codex agent at work reaches it as soon as the step it is on is over, without stopping it. With a Claude Code from before July 2026, or a Codex from before June 2026, it still waits until the agent has finished.

### Agent: the first words sooner

- When Claude Code or Codex begins to reply, its first words are on your screen a moment sooner.
- While you look at an agent's conversation on the web, you see its reply grow as it is written, instead of a sentence at a time.

### Agent: see what your agents are thinking

- While Claude Code or Codex works, you see a short summary of what it is thinking.
- In longer work they can keep a list of their steps again, and you see how far they are.

### Agent: long work keeps what you told your agents

- When Claude Code or Codex shortens a long conversation to fit, your agent gets its rules and notes back at once, before it goes on.
- A command that runs quietly for hours, or a question that waits for your answer, no longer ends with its agent being closed after two hours.
- When the RemoteArc Agent stops without warning, the Claude Code, Codex and Antigravity agents it had started stop with it. They no longer work on with nobody to see it.

### Desktop app: settings in two steps

- Settings lists its groups, as on the phone. Open one to change what is in it: on a wide window it opens beside the list, on a small one in its place.
- Under Computers you can see whether this computer starts RemoteArc again after a restart, and open the system's own setting for it when it does not.

### Desktop app: Arc's whole page, as on the Dashboard

- Arc in the desktop app is now the same page as on the Dashboard: your chats beside it, and what waits for you on the new chat page. It also fits a small window. Plans, more usage and other Dashboard pages open in your browser.

### Desktop app: Arc's friends

- In a chat with Arc, type @ to call one of Arc's friends. Each one answers under its own name and picture.

### Desktop app: Arc remembers by itself

- Arc remembers what the names you use mean, what you are working on and how you like things done. A line under its answer says what it remembered, updated or forgot, and Undo takes it back.
- Memory, in Settings, shows everything Arc remembers about you. Add, change or remove something there, forget everything, or turn memory off.

### Desktop app: one Browser switch

- The Browser switch of a computer is now over both browsers AI can use there: its own, and your Chrome with the RemoteArc extension. Off turns both off, on gives back what was on, and the line under it says how each stands.

### Desktop app: choose a folder for Arc from the chat

- Until you choose a folder Arc can work in on this computer, a line above the message box says so and lets you choose one, or hide it. When Arc stops because it has no folder, the chat offers to choose one, and Arc carries on in the same chat.

### Desktop app: the Windows installer says RemoteArc, and says when it cannot use a folder

- The Windows installer, its shortcuts, Installed apps and the app's window and tray now say RemoteArc, with our own icon and pictures. Updating replaces the old shortcuts and keeps your sign-in and settings.
- If Windows doesn't let you install into the folder you chose, the installer tells you on that page and offers the default folder, instead of stopping at the first file.

### Desktop app and Agent: called RemoteArc on your computer

- Finder, the Dock, the menu bar and System Settings on a Mac, and Task Manager on Windows, now say RemoteArc for the app and the Agent, as the Agent does in a terminal and in its log.

### Desktop app: update in one click

- When a new version is out, press Update now: the app downloads it, checks it and reopens on its own, while what runs on your computer keeps running. If you are in the middle of something, it waits for you to reopen it, and you can still download the installer yourself.

### Desktop app: who did it

- Activity names who did each thing: your AI app, a coding agent such as Codex, or you. RemoteArc's own checks of a computer are one line, which opens to all of them.

### Desktop app: a file Arc sends from your computer

- Ask Arc for a file on one of your computers and it comes in the chat. The card says how far it has come and how long it is kept, and you can download it, or send it again once it is no longer kept.

### Agent: pausing a computer leaves Live Desktop to you

- While a computer is paused, AI can do nothing on it, and you can still watch it, use its mouse and keyboard, and lock or unlock it in Live Desktop. Restarting and shutting it down from there wait until you resume it.

### Agent: the log keeps to what the documents say

- When something goes wrong with a file, the Agent's log says what went wrong and leaves out the file's name and your home folder.

### Agent: room for one more Claude Code agent

- When a computer already keeps as many Claude Code agents open as it can, starting one more closes the one that has been idle the longest. Write to that agent again and it goes on with its conversation.

### Agent: sooner news from Codex and Antigravity

- RemoteArc hears at once when Codex or Antigravity finishes on your computer, instead of asking the computer every minute.

### Desktop app: long answers from Arc

- A long answer from Arc starts with what you need to decide and what to do next; the rest is folded under a title you can open. Anything over budget, sold out, not booked or not checked always stays above the fold.

### Desktop app: long web addresses stay inside Arc's question

- When Arc asks before opening a web page, a long address wraps inside the card at every window size, so the whole address and the buttons stay in view.

### Desktop app: Desktop control says who may use the screen

- Desktop control is one switch that says what AI and you may do now. Open it to set the two apart: AI off, asking first or always, and you watching or in control. With AI off, you still have Live Desktop.
- Choosing an access level that would let AI see the screen asks you first, and once you have set Desktop control yourself, a level no longer changes it.

### Agent: your pause of the AI on a busy computer

- On a computer whose disk is slow or busy, the Agent now saves your pause of the AI, or your resume, as soon as the disk takes it.

### Agent: checks that come up just after a submit

- On a slow computer, a CAPTCHA, code or password request that appears just after your AI submits a form is no longer missed.

### Agent: the proxy in Windows' settings

- On Windows, the Agent now uses the proxy that is entered in Windows' settings, as your browser does. When that proxy does not lead to RemoteArc, the Agent connects without it.

### Desktop app: the command card shows letters from another alphabet

- When a command your AI asks to run has a word that mixes in letters from another alphabet, the card underlines that word, shades those letters and says so. For a web address it also shows the address as it is really written. The command runs as it is when you allow it.

### Desktop app: what your routines found today

- The overview shows what your routines that tell you when they're done found today, one line each with the time, and opens the routine on the Dashboard.

### Desktop app: connect an App from the chat

- When Arc needs an App that you have not connected, its chat shows one card with a button to connect it. Arc then goes on with what you asked.
- When the sign-in of a connected App such as Gmail has ended, the same card says why and has a button to sign in again.

### Desktop app: a way to your agents

- Agents in the side menu opens the page of your coding agents in your browser.

### Desktop app: Arc reads PowerPoint files

- You can attach a PowerPoint file (.pptx) to a message to Arc. It reads each slide with its tables, chart numbers and notes, and says what it could not read, such as a picture.
- When you attach an older or another kind of Office file, such as .doc or .odt, Arc tells you what to save it as.

### Desktop app: a computer that was never connected

- The first time you open the app on a computer that has never been connected, it says "Not connected yet" and shows only how to sign in and connect it, in one column. The Agent's log and the other cards appear once it is connected.

## 0.9.9 - 2026-12-25

### Desktop app: questions send when you answer the last one

- When Arc or your coding agent asks you a few questions, each answer moves you on to the next one you haven't answered, and answering the last one sends them all. There is no step to check them first. Choosing several options, or writing your own answer, still needs Next or Send. If the answers can't be sent, they stay on the card with Send again.

### Agent: allow a command outside your trusted folders

- When your AI asks to run a command in a folder that is not one of this computer's trusted folders, you can read the whole command in Security on the Dashboard or in the desktop app, then allow it once or trust that folder. Parts that look like secrets stay hidden there, and a command that can't be shown in full can only be denied. In the desktop app, requests waiting for your approval and routines that need you now look as they do on the Dashboard, without the yellow edge.

### Agent: an update that cannot connect goes back by itself

- When an update runs on your computer but cannot connect to RemoteArc although the network is fine, the version before it comes back by itself after about three minutes, with your pairing and settings. A computer that is offline, asleep or behind a sign-in page keeps the update and connects with it later.
- On Windows, the Agent starts again by itself after an update when it is cut off. Before, that part could stay away until you signed in again.

### Agent: important files that your AI deletes can be put back

- When your AI's command deletes documents, photos, videos or code, or anything in Desktop, Documents or Pictures, this computer now keeps those files for 7 days. Your AI can put them back when you ask. The files stay on your computer and are never uploaded.
- When an important file cannot be kept, because it is too large or on another disk, the Agent deletes nothing at first and tells your AI which file it is. A routine that runs by itself is only stopped when it would delete more files than the Agent can look through, and it then says so.
- When there are so many files that keeping them would take longer than your AI's command may, nothing is deleted, and your AI is told how much time to allow.
- What a program can make again, such as build output and downloaded packages, is not kept. At most 5 GB are kept, and less on a nearly full disk.
- With `--safe`, nothing can be put back or removed from the Dashboard either.

### Agent: your files go to the Desktop you see

- The Agent now looks for Desktop, Documents, Downloads, Pictures, Music and Videos where the computer really keeps them, for example in OneDrive or on another disk. On Linux it also finds them under a name in your language, such as Schreibtisch.
- When your AI saves a file to one of these folders and the computer keeps it somewhere else, the Agent tells your AI the real place first. Before, a second Desktop folder could appear that you never look at, with your file in it.

### Agent: a busy screen no longer holds up your AI

- When the desktop app checked on this computer while its screen was slow to respond, for example while you typed a long text into it from Live Desktop, everything your AI asked of the computer waited. It now goes on.
- When the connection was lost while the computer was slow to take your mouse or keyboard input from Live Desktop, the computer stayed offline until it had taken it. It now reconnects at once, and lets go of the keys and buttons you held as soon as it can.
- Pause AI in Live Desktop and in the desktop app's menu now counts at once. Before, an app or a window that your AI was just opening or closing could still open or close after you pressed it.
- On Windows and Linux, when you dragged something from Live Desktop while the mouse at the computer moved, the mouse button could stay pressed after you let go. It now comes up.
- On Windows, an app that stopped responding could hold up the picture and your mouse and keyboard in Live Desktop while your AI looked at that app or brought it to the front. They now go on.

### Agent: a pause lasts until you resume

- When you pause the AI in Live Desktop or from the desktop app's menu, it stays off your screen, mouse and keyboard until you resume it, also after this computer or the Agent restarts. Before, a restart resumed it.

### Desktop app: tables in Arc's answers keep their numbers whole

- In a table in Arc's answer, a short cell with a price, date, number or percentage stays on one line, and longer text wraps between words. A long web address breaks at its column's edge, and a table wider than the window scrolls sideways in its own box.

### Desktop app: its menu says what the pause stops

- The menu beside the clock now says "Pause AI on this screen". It always stopped only the AI's use of the screen, mouse and keyboard, not its commands and file work.

### Desktop app: updating it does not cut off Live Desktop

- After you update the desktop app, it now waits to start its new Agent until nobody has watched this computer in Live Desktop for a minute. Before, the picture stopped in the middle of what you were doing. This works from the next update on.

### Agent: a lost connection comes back sooner

- The Agent now checks its connection every 15 seconds instead of 30. On Windows it notices sooner that the connection is gone, and connects again.
- When a computer loses its connection while your AI is working on it, the Agent now starts to reconnect right away. Before, it could first wait a few seconds for that work to stop.
- An answer that comes too late for anyone to use is no longer sent, so the answers behind it arrive sooner.
- When the service is busy and asks a computer to wait a moment, the Agent waits that long and then reconnects by itself.
- A computer whose connection drops again and again no longer takes on more work at once than usual.

### Agent: a slow connection stays while a large file goes out

- When your AI reads a large file from a computer with a slow internet connection, the computer no longer goes offline halfway through. Other things your AI asks of it meanwhile still arrive.
- When a result is too large to arrive in time, your AI is told that the work is done and to ask for a smaller part. Before, it only heard that the computer did not answer, and could do the same again.

### Agent: one slow command no longer holds up the others

- While a computer took long to start one command, for example because antivirus was looking at the program, no other command could start or report back. They now go on.
- When a command reaches its time limit and does not stop in time, your AI now still sees what it printed, and can ask later how it ended.

### Desktop app: put back files that your AI deleted

- Activity now lists the important files that your AI's commands deleted on this computer, together with its edits. You can put them back one by one, or delete all of them for good to free the space. If your account has a passkey, you do that last step in the Dashboard.
- On Access and files you choose what is kept: documents, photos and videos, code, and everything in the folders you add.

### Agent: writing to a file keeps its Windows line endings

- When your AI rewrites a file whose lines all end the Windows way (CRLF), or adds to it, the file now keeps those line endings. Before, a rewrite changed every line to the other kind (LF), so Git could show the whole file as changed after a one-line edit, and an addition left both kinds in the file.
- Scripts that start with `#!` are still written exactly as your AI sends them, because they don't start on a Mac or on Linux with Windows line endings.

### Agent: Windows paths written other ways

- On Windows, the Agent now reads paths the way Git Bash (/c/Users/…) and WSL (/mnt/c/…) write them, folders such as %APPDATA% and PowerShell's $env:APPDATA, and a path in quotes. Before, your AI was told the file was not there.

### Agent: folder names on Windows

- Your AI can delete a folder that is really called something like `backup~2`. Before, that name was taken for a shortened one, and the command was refused.
- Security improvements.

### Desktop app: your AIs go by the names you gave them

- When you named an AI's connection, such as "Work Claude", its requests for your approval, their notifications and the Activity page now use that name, so you can tell two connections of the same app apart. An AI you did not name keeps the app's own name.

### Desktop app: Arc's answer appears as it is written

- You can now read Arc's answer while it is being written, as on the web. Before, it appeared only when all of it was there. With Gemini and the open models it still does.

### Desktop app: Arc's answers can show charts and diagrams

- When numbers or an explanation are easier to see than to read, Arc puts a chart or a diagram in its answer by itself. Ask it for a picture and it draws one, which you can save to Downloads.
- Under each message there is now a button to copy it, and under your own one, when it is text only, one to edit it and send it again.

### Desktop app: Arc usage in percent

- Arc now shows how much of your month you have used, and when it resets, instead of a number of Credits: in a ring beside Send, in Settings, and above the message box when it runs low. Point at the ring to see extra usage you bought on a line of its own.
- The model menu shows about how much of your month one answer takes on each model, so you can see which ones cost more before you choose.

### Desktop app: free Arc usage in any chat

- On the Free plan, your free Arc usage now works in any chat until it is used up, not only in the first one. Arc tells you when it is almost used up.

### Desktop app: requests answer to your click as on the Dashboard

- When a request has just appeared or moved, its Allow button starts to work after a moment, as on the Dashboard. Deny works at once.

### Desktop app: a teammate's results appear by themselves in Arc's chat

- When Arc hands work to a teammate, their results now appear in the open chat as soon as they finish. Before, you had to open the chat again to see them. How much of your month is left is brought up to date then too.

### Desktop app: the Agent's log on This computer

- This computer now shows the Agent's own log, in the colours of its command-line window: each call your AI makes on this computer, how long it took and what went wrong. Expand shows it over the whole page, and Copy puts the lines on the clipboard. The log is read on this computer only and never sent anywhere. On Windows and on a Mac.

### Desktop app: find your time zone in the list

- The long lists in Arc's settings can now be searched, and time zones are named as places, such as "America, New York".

### Desktop app: it says which system it is for

- With the sidebar open, the app now says Windows or Mac under the RemoteArc name.

### Desktop app: where to find Live Desktop and Agent Orchestration

- This computer now says that Live Desktop and Agent Orchestration are in the Dashboard on the web, with a link that opens it.

## 0.9.8 - 2026-12-23

### Desktop app: closing it no longer takes your computer offline

- On a Mac or Linux computer where the Agent could not be set up to run in the background, it stopped a while after you quit the desktop app, in the middle of what your AI was doing. It now goes on working.
- When the Agent the app starts closes again at once, the app starts it again after a few seconds. Before, it stayed on Connecting for two minutes and then said that setup did not finish.
- When you start the Agent right after it closed unexpectedly, it now says to wait 15 seconds and try again. Before, it spoke of a retired TypeScript agent.

### Desktop app: the Windows app catches up

- The Windows desktop app goes from 0.9.6 straight to 0.9.8. It also brings everything that 0.9.7 lists for the desktop app.

### Desktop app: an update also updates the Agent

- When you open the desktop app after an update, it now brings the Agent on this computer up to the same version by itself. The computer shows Connecting for a few seconds and keeps its permissions. If your AI is running something at that moment, the app leaves the Agent alone until you next open it. Before, the older Agent went on until you updated it in the Dashboard.
- On Windows, an update of the app now also replaces the Agent's file while the Agent is running. Before, the installer left the old one in place.

### Desktop app: see what stops when you pause all AI

- Pause all AI in Settings now lists what will stop before you confirm. Then it shows for each computer whether everything there has stopped.
- If your account has a passkey, changing a setting so that AI may do more now takes that passkey, so the app sends you to the Dashboard for it: letting AI in again after a pause, letting it shut down or restart the computer, and turning file protection off or making an exception.

### Desktop app: it says when this computer does not answer

- When RemoteArc on this computer is connected but does not answer, the Activity page now says so after a few seconds and offers Try again. Before, the running processes and the undo history were just missing.
- The app then waits half a minute before it asks again by itself, instead of asking at once. A computer that answers is still asked as often as before.

### Desktop app: Activity says what happened

- The Activity page now says what happened in plain words, as the Dashboard does. Before, some events and tools showed as internal codes instead.
- When your AI asks you to approve something or to give it a password or key, the row has a grey mark instead of a red cross, because nothing failed. Real failures are still red.
- Below each row it says only who acted, such as the AI's name, and no longer the tool's name.

### Agent: a call always gets an answer

- On Windows, clicking in the Agent's window can select text, which stops the window until you press Esc. The Agent then answered no AI at all, though the computer looked online. It now goes on working, and the window catches up afterwards. The same goes for a log file that cannot be written for a while.
- When something on the computer does not finish in time, your AI is now told whether it was started and may still finish, or was never started and can be sent again. It no longer waits for nothing, and calls that hang don't use up the room for others or keep the computer from connecting again.

### Agent: large results arrive on a slow connection

- When your AI reads a large file from a computer whose upload is slow, the computer no longer drops its connection on the way.

### Agent: browser tasks start on a busy computer

- On a busy computer, a browser task could fail to start because the browser was slow to answer the Agent. The Agent now keeps asking, for up to half a minute, before it gives up. If a window that you should see still does not come on screen, the task goes on, and your AI is told that you can't see it yet.

### Agent: browser tasks go on as soon as the page is ready

- After every click that opened a page or sent a form, a browser task waited three and a half seconds. It now goes on once the page has loaded and stopped changing, often after about a second. A slow page still gets its time.
- Before each step, the Agent now looks whether the page asks for something only you can do, such as a CAPTCHA, a password or a code. If it does, the step is not done and you are asked, also when the page asks a little late.

### Agent: a button that changed is read again before it is pressed

- In a browser task, a page can turn one button into another in the same place, such as "Continue" into "Pay $50.00". The Agent now notices that the button says something else than when the AI read the page, presses nothing and has the AI read the page again. Countdowns and counts, such as "Resend in 12s" or "Cart (3)", don't stop it.

### Agent: links in charts and icons work in browser tasks

- When the browser task's window is minimized, or something covers the element, an AI can now also click links and buttons drawn in charts and icons. Before, the click failed with an error.
- An AI can now see where a link in a chart or icon goes before it clicks.

### Agent: your AI can edit files with Windows line endings

- An AI could not change more than one line of a file with Windows (CRLF) line endings: the edit found nothing and wrote nothing. Edits now work on such files, and the lines your AI adds get the file's own line endings, so a file no longer ends up with two kinds.
- When an edit does not match, the AI is told at which line its text stops matching, or that only spaces or tabs differ, so it can try again correctly.

### Agent: a wrong path is put right in one try

- When your AI asks for a file or folder that isn't there, the Agent now also tells it the nearest folder that is, and up to five names in it that look like the one it asked for. It names only what the computer's rules let your AI see.
- On Windows, when OneDrive has moved your Desktop or Documents, the Agent tells your AI where they are now.

### Agent: your AI knows when a Mac may be waiting for you

- When a command on a Mac reaches its time limit without printing anything, your AI is now told that a macOS permission window may be waiting on the screen, so it can ask you to look. Before, it only saw that the command timed out.

### Agent: Safety Guard stops fewer everyday cleanups

- Everyday cleanups, such as deleting build folders one after another or keeping only the newest files, are stopped by mistake less often.

### Security

- Security improvements.

## 0.9.7 - 2026-12-22

### Agent: slow computers stay connected

- On a slow Windows computer, or a Linux without a working systemd, checking the computer before each report could take close to a minute, and the connection was dropped and made again every two minutes or so. Commands an AI was running at that moment were lost. The Agent now stays connected while it checks.
- On Windows the Agent no longer starts PowerShell in the background every 30 seconds to look at its own service and the computer's load, which used processor time and battery.
- When a network or a proxy goes silent without closing the connection, the Agent now watches the next ones more closely: it notices after 30 seconds instead of 75 and connects again. Once a connection has held for an hour, it goes back to normal. Computers on a steady network see no change.
- When what a computer last reported about its background service is more than two minutes old, the Dashboard says when it was checked.

### Agent: file names keep their capital letters on Windows

- On a Windows computer, files and folders an AI creates or changes now keep the capital letters in their names. Before, `MyComponent.tsx` became `mycomponent.tsx`.

### Agent: Live Desktop in 1080p

- Live Desktop can now send your screen in 1080p. Before, the Agent could only send it in 720p or in up to 2K.

### Agent: shortcuts no longer leave Command held on a Mac

- On a Mac, after an AI pressed a shortcut such as Command-V or Command-A, or pasted text, Command could stay held: the next Return in Chrome's address bar opened a new tab, and Return in the developer console did nothing. The Agent now presses and lets go of Command, Shift, Option and Control as a keyboard does, so every key and click after a shortcut is plain.

### Desktop app: choose what AI can do when it connects your computer

- After you sign in and the desktop app connects your computer, it now asks what AI can do there: edit files, run terminal commands, and in which folder, as pairing in the Dashboard does. Before, the computer stayed read-only until you changed it in Access and files.
- Nothing changes until you press Continue. If you skip it or close the window, AI can only read files, and you can choose later on This computer.
- A computer that is already connected keeps its settings. If it is still read-only, This computer offers the choice.

### Phone and desktop apps: Arc's chat feels like a chat app

- Your message shows and the message box empties the moment you send. If it doesn't go through, it is marked and put back in the box.
- On the phone, a conversation opens at its newest message, follows Arc's reply as it is written, and keeps the newest message above the keyboard. The keyboard goes down when you send, so the reply has the screen.
- When you scroll up to read, the reply no longer pulls you back, and an arrow takes you to the newest message.
- In a long conversation, older messages load as you scroll to the top, and what you were reading stays where it was. Before, the apps showed only the newest 100 messages.
- Pictures keep their size while they load, so the chat doesn't jump.
- When Arc can't take a message, for example because it is paused or your Credits are used up, a card says why in plain words and your message stays in the box.

### Phone and desktop apps: handle the routines that need you

- Both apps now list the routines that need you first, the same ones the Dashboard shows, and say why in plain words.
- You can run a failed one again, restore one you turned off or that reached its end date, mark one as handled, or delete it with its runs. If a step may already have run, you choose whether to start over or skip it.
- Finished routines are listed too, so you can restore or delete them.

### Phone and desktop apps: access levels say what they allow

- The three access levels are now called Read only, Edit files and Full access, instead of Safe, Developer and Full. What each one allows has not changed.
- When more is switched on than a level includes, such as the terminal, the apps now say so beside its name.

### Desktop app: Arc's answers are formatted

- Arc's answers in the desktop app now show bold text, lists, code, tables and links as they do on the Dashboard and the phone, instead of the asterisks, dashes and backticks they are written with. Links and pictures open in your browser.

### Desktop app: opens on a Mac without asking for your password

- Opening the desktop app on a Mac no longer asks for your Mac's login password to use the Keychain. If the app can't read a sign-in an earlier or test version saved, you sign in once more instead, and after that it opens without asking.

### Desktop app: open the sign-in page again

- If you close the sign-in page in your browser before you finish, the app can now open it again. Before, its button stayed greyed out until you quit the app.

### Phone app: choose the Live Desktop picture

- Live Desktop has a Quality menu in place of the Data saver switch: Automatic, the best in your plan, or 720p to use less data.
- When nobody uses the view for 5 minutes, the picture drops to 720p, and it comes back as soon as you touch or type. Settings can make that 15 minutes.

### Phone app: a notification opens one Live Desktop

- Tap a notification about a step your AI needs, and Live Desktop opens once, with mouse and keyboard on. Before, each tap opened another one on top.
- When Live Desktop can't connect, it tries again by itself before it says why.

## 0.9.6 - 2026-12-20

### Agent: Live Desktop shows you your whole screen

- Live Desktop now shows you everything on your computer, including password managers and system password prompts, such as an install asking for an administrator password, and your mouse and keyboard reach them. You can type your password or cancel a prompt without going to the computer.
- An AI still never sees or touches any of these. It is told what is hidden so it can tell you, and when it runs into a password prompt RemoteArc notifies you on your phone.

### Agent: keeps running when the disk is full

- When your computer's disk fills up, the Agent now waits and tries again on its own instead of stopping and restarting every few seconds. It keeps a small reserve it can release so it can carry on, and starts working normally once you free some space.
- The Agent's service logs (`agent.log` and `agent-error.log`) no longer grow without end: each starts over after 10 MB, keeping one older copy.

### Agent: Live Desktop at a Mac's login window

- At a Mac's login window, Live Desktop no longer tries to start video, which could leave the view waiting. It shows the login window as pictures, and once you sign in, the view switches to video by itself. Signed in, Live Desktop works exactly as before.

### Agent: a Mac's login window keeps up with Agent updates

- On a Mac set up to show its login window in Live Desktop, the part that shows the login window now updates by itself to your Agent's version the next time the login window is on screen. Before, it stayed at the version it was set up with, so after a restart Live Desktop could say another person was signed in when nobody was, and offer no Sign in button.

### Phone and desktop apps: Arc's chat feels like a chat app

- Your message shows and the message box empties the moment you send. If it doesn't go through, it is marked and put back in the box.
- On the phone, a conversation opens at its newest message, follows Arc's reply as it is written, and keeps the newest message above the keyboard. The keyboard goes down when you send, so the reply has the screen.
- When you scroll up to read, the reply no longer pulls you back, and an arrow takes you to the newest message.
- In a long conversation, older messages load as you scroll to the top, and what you were reading stays where it was. Before, the apps showed only the newest 100 messages.
- Pictures keep their size while they load, so the chat doesn't jump.

### Desktop app: Arc says when your Credits run low

- When your Credits are low or used up, or your trial needs a step from you, a thin line on top of Arc's message box says so, with a button that opens the right page in your browser. Your message stays in the box, and nothing is charged until you confirm it there.

### Phone and desktop apps: handle the routines that need you

- Both apps now list the routines that need you first, the same ones the Dashboard shows, and say why in plain words.
- You can run a failed one again, restore one you turned off or that reached its end date, mark one as handled, or delete it with its runs. If a step may already have run, you choose whether to start over or skip it.
- Finished routines are listed too, so you can restore or delete them.

### Desktop app: Arc's answers are formatted

- Arc's answers in the desktop app now show bold text, lists, code, tables and links as they do on the Dashboard and the phone, instead of the asterisks, dashes and backticks they are written with. Links and pictures open in your browser.

### Desktop app: changes made elsewhere show at once

- When an approval, a computer, a routine or an AI connection changes on the Dashboard, the phone or another computer, the desktop app now shows it as soon as it happens, instead of at its next check a minute later. While the app cannot get these updates, it checks as often as before.

### Phone app: notifications that say what waits, and Review to allow

- On Pro and Max, a notification says which computer is waiting and what for. Settings has a new Lock screen details switch: off, this phone's notifications only say that something needs you, Deny still answers from the lock screen, and Review to allow opens the request in the app before you approve.

### Phone app: new computer and sign-in alerts

- Overview tells you when a new computer joins your account or someone signs in from a new device. Tap It was me, or remove the computer.

### Phone app: password prompts and browser steps

- Live Desktop shows password prompts on your computer, so you can type the password or cancel from your phone. Your AI never sees them.
- When an AI in your browser needs you to do a step on a page or wants to upload a file, it waits on Overview for you.

## 0.9.5 - 2026-12-19

### Agent: Live Desktop shows your clicks sooner, and motion smoothly

- In Live Desktop, what you change on the computer with a click, a key or the scroll wheel now shows as soon as the picture arrives, instead of up to about a second later. The delay was longest after the screen had been still, and grew the more you used it. This is the same in the Dashboard, the phone app and the desktop app.
- Animations, scrolling and video on the computer now play more evenly in Live Desktop.

### Agent: opening a website by voice finishes sooner

- A voice command or Arc that opens a website, such as “Open YouTube”, is done as soon as the browser has the address and is in front, instead of waiting for the page to load. Saying it again while that site is already the tab in front no longer takes several seconds. When more steps follow in the same go, such as typing into the page, it still waits for the new tab first.

### Phone app: a passkey for this iPhone

- Once your account uses passkeys, Settings offers Add a passkey for this iPhone, and iOS creates it with Face ID. Signing in on the phone then uses Face ID instead of a QR code meant for another device.

### Phone app: voice commands say when nothing was heard

- When a Live Desktop voice command hears nothing, or speech recognition fails, the phone app now says what to fix and offers Type instead.

## 0.9.4 - 2026-12-18

### Agent: an AI opens and quits apps in one step

- An AI using your computer's desktop, such as a voice command in Live Desktop or Arc, can now open an installed app by its name, or a website in your default browser, without clicking through the Dock, Start or a launcher. It can quit an app the way the app's own Quit does, so the app can still ask to save. This works on Windows, Mac and Linux.
- It can also do several steps at once, such as opening an app, waiting for its window and typing into it. It stops as soon as you use the computer, at the computer or from Live Desktop, when you pause it, or when the screen is not what it expected, and looks again. It never types into a window another app brought up meanwhile.
- It never opens a password manager or Remote Arc itself, and never quits those or the system's own apps, such as Finder or File Explorer.

### Desktop app: Arc's questions one at a time

- When Arc asks you questions, the desktop app now shows one at a time, with the questions' headers in a row and a review of your answers before you send them, as the Dashboard and the phone app do.

### Desktop app: Arc's suggestions, typeface and Credits

- After each reply, Arc can suggest what you might send next: press Tab to use it. Each suggestion uses a few Arc Credits, and Settings can turn suggestions off.
- In Settings, choose a sans serif or serif typeface for Arc and how wide the conversation is. The choice is saved to your account, so the Dashboard and the phone app match.
- A ring beside Arc's Send button shows how many Credits you have left.

### Agent: Claude Code's suggested next message

- After each reply, Claude Code running in Agent Orchestration can suggest what you might send next. The Dashboard and the phone app offer it above the message box, and it is sent only if you choose it. This needs the Agent from this release; Claude Code's questions with choices work with earlier Agents too.

### Agent and desktop app: LTS releases, and update reminders for them only

- Releases are now Latest, LTS or Archived, as the website's releases page shows. An LTS release has run for a while without serious problems.
- The Dashboard, the phone app and the desktop app now remind you to update a computer, or the desktop app itself, only when a new LTS release is out. To be reminded of every release, turn on Every new release in Settings > Devices.
- A computer on an archived release, which is no longer supported, is always reminded to update.

### Phone app: Arc's questions, suggestions and Credits

- When Arc asks you questions with choices, the phone app shows one at a time, with a review of your answers before you send them. Pick a choice, write your own, or let Arc decide.
- After each reply, Arc can suggest what you might send next: tap Use suggestion to put it in the message box. Settings can turn suggestions off and choose Arc's typeface.
- A ring beside Arc's Send button shows how many Credits you have left.

### Phone app: Claude Code's questions in Agent Orchestration

- Claude Code's questions with choices show as a card you answer one at a time, and Claude Code carries on in the same reply.

### Phone app: the Dashboard with Face ID

- Opening remotearc.app from the phone app asks for Face ID, Touch ID or your passcode and signs you in, with no passkey step.

### Phone app: voice commands go as soon as you stop

- In Live Desktop, a voice command is sent the moment you stop speaking. Words the phone was unsure of still wait for Send.

## 0.9.3 - 2026-12-16

### Agent: Live Desktop keeps up with your mouse on a Mac

- On a Mac, the pointer in Live Desktop now follows your mouse, and clicks land where and when you make them. Moving to the top of the screen shows the menu bar, as it does at the computer.
- Dragging, double-clicking and shortcuts such as Command-W now work from Live Desktop on a Mac.
- Typing from Live Desktop on a Mac now keeps up with you, and goes in as typed even while an input method such as Chinese Pinyin is on.
- On every computer, a fast mouse no longer makes the pointer lag behind or crowd out your clicks and keys.

### Desktop app and Agent: approvals and requests show at once

- On Windows and Mac, the desktop app's Overview shows a new approval or secret request, or one answered on the phone or in the Dashboard, as soon as it happens. System notices for something waiting on the computer also arrive at once. This needs the Agent from this release.

### Desktop app: Arc works as it does on the Dashboard

- On Windows and Mac, Arc's model menu lists every model Arc offers, grouped by maker. GPT and Claude models offer an effort setting (Default, Low, Medium or High), and a model that needs a paid plan is marked Pro / Max.
- "+" adds photos and files, up to three a message, and names an App, Agent or Skill for Arc to use. You can also paste or drop files, or type @ and a name.
- Stop run ends a run. When Arc asks before acting for you, it shows the exact action, with Allow once and Don't allow.
- You can start a free trial right in the app. Topping up Credits or choosing a plan opens checkout in your browser.
- Try again sends a failed or stopped run again with its files. After a run that may not have finished, Edit and send again lets you check the request first.
- "+" also adds a place; on Windows, it can use this computer's location.
- Click a picture or file on a message to save it to Downloads.

### Phone app: the Dashboard, already signed in

- Plan and usage now opens the Dashboard already signed in, with no second sign-in.

### Phone app: Arc's model and effort in the message box

- Arc's model is a button in the message box, as on the Dashboard. For GPT and Claude models, choose an effort there: Default, Low, Medium or High. Higher effort thinks longer and uses more Credits.
- Claude and ChatGPT no longer sit beside Arc as if they were its models: Ask from another app opens a new chat in the Claude or ChatGPT app.

### Phone app: start a free trial in Arc

- Arc shows when you can start a free trial, right in the app with no card needed, how many trial days are left, and when Credits run low.

### Phone app: voice commands in Live Desktop

- In Live Desktop, tap the microphone and say what to do on that computer, such as "Minimize Safari", and watch the AI do it. You can also type a command.
- A command runs only while Live Desktop stays open on that computer. It uses Arc Credits and asks before sending, buying, deleting or posting.

### Phone app: Live Desktop opens in full screen

- Live Desktop now opens straight in full screen, turned to fit the phone, with its controls over the picture.

### Phone app: Live Desktop on a waking Mac

- Opening Live Desktop on a Mac that is waking from its screen saver no longer says for a moment that the computer is locked.

### Phone app: Live Desktop's password card

- In full screen with the phone held sideways, the password card for Restart, Shut down, Unlock and Sign in now fits: the keyboard opens only when you tap the field, and the card scrolls when space is short.

### Phone app: tab pages open at the top

- On iPhone and iPad, tab pages now always open at the top, instead of sometimes opening scrolled down.

### Phone app: a notice it cannot open says what to do

- A notice that this version of the app cannot open now says to update, with the option to answer it in the Dashboard instead.

## 0.9.2 - 2026-12-15

### Agent: smooth, sharp Live Desktop video on Mac, Windows and Linux

- Live Desktop now streams video on Mac, Windows and Linux (X11) at the display's own resolution, up to 2560 pixels wide and 60 frames a second, instead of one or two screenshots a second. With data saver on, it streams at 1280 pixels wide and 30 frames a second. Linux has video for the first time, with nothing to install.
- On Windows, the graphics card does most of the work where it can, so video takes far less of the processor. A display turned to portrait keeps the screenshots for now.
- Protected windows, such as password managers, are still painted over before any frame leaves the computer.
- Pointers in Live Desktop move more smoothly, and Live Desktop and computer use are quicker on a Mac.
- If the video stops, as when a display is unplugged or Screen Recording is turned off, Live Desktop goes back to still pictures at once and tries video again a little later, instead of freezing on the last frame.

### Agent: Live Desktop on a locked Mac

- When a Mac's screen is locked, Live Desktop shows its lock screen, and you can unlock it from the Dashboard or the phone app. Your password is encrypted for that one unlock and not kept. Live Desktop can also lock the Mac.
- Your AI can lock the Mac, and unlock it once you enter the password on its request. The AI never sees the password, and each password you enter is good for one try. You can remember the password on that Mac, so each later unlock needs one Allow.
- When someone else is signed in at the Mac, or it is at its login window, Live Desktop says so and shows nothing of it.
- On a Mac several people share, Unlock computer can open your own session beside the other person's, through macOS Screen Sharing, without showing anything of theirs. Screen Sharing must be on, and your AI cannot open it.
- Live Desktop and computer use no longer disappear after you come back to your Mac through Screen Sharing.
- Live Desktop can restart or shut down a Mac from the Dashboard or the phone app once you enter its login password. Your account on the Mac must be an administrator. No AI can restart or shut down the Mac this way.
- After you run `sudo remotelink login-window install` with background recovery on, a restarted Mac is back in Remote Arc about a minute later, even with FileVault on, and you sign in at its login window from Live Desktop. Restart offers to set this up for you, and otherwise says first that the Mac stays offline until someone signs in at it. On a shared Mac, each person can run it from their own account.
- Live Desktop can also restart or shut down a Windows PC or a Linux computer. On Linux it takes your login password, and your account must be in the sudo, wheel or admin group. On Windows you only confirm, and anyone using the PC sees a notice first.

### Agent: connects on a busy Mac

- On a busy Mac, the Agent no longer waits to connect while it checks whether Live Desktop video is available.

### Agent: remembers a secret your AI asked for

- You can remember a secret your AI asked for on a computer. It is encrypted so only that computer can open it, and the next request there needs one Allow on the Dashboard, the phone or the desktop app.

### Agent: reports background commands as they start and end

- The Dashboard learns within seconds when a background command starts or ends, so the next one can start sooner.

### Agent: tells the Dashboard when browser tasks change

- The Dashboard's browser task lists update as soon as a task starts, ends, needs you or moves to another site.

### Background process history

- The Agent keeps a limited local history of background processes, so it can explain why output is missing after it expired or after a restart. Commands, input and output are not kept.

### Desktop app: secret requests and notices

- Waiting for you lists an AI's secret requests for this computer. Type the value, encrypted in the window to this computer, or Allow a value remembered here.
- A system notification says when an approval or a secret request arrives while the window is in the background.

### Desktop app: says when a new version is out

- On a Mac or Windows PC, the desktop app tells you when a new version is ready, with Download update in a banner and in Settings.

### Desktop app: Arc keeps waiting for a reply

- Arc in the desktop app and the phone app no longer stops waiting for a reply after one failed check.

### Phone app: says who did each thing in Activity

- Activity on the phone shows who did each thing, as the Dashboard does: your AI app, Arc, a routine, an Agent Orchestration agent or a shared file link.

### Phone app: notices open where something waits for you

- Tapping a notice opens what waits for you: a routine's decision in Tasks and routines, Arc's conversation, a project's choice, or a browser task in the Dashboard.

### Phone app: approve what Arc does after reading outside content

- When Arc has read mail, a web page, a file or App data and then wants to send, change, delete, run a command, schedule or hand off work, it asks first with Allow once and Don't allow.

### Phone app: Delete account says what went wrong

- Delete account now says when it cannot load or when a request fails, instead of showing an empty page.

### Security

- Security improvements.

## 0.9.1 - 2026-12-07

### Agent: the npm package is now remotearc

- Start the newest Agent with `npx remotearc@latest`, or install it with `npm install -g remotearc`. Saved `remotelink` commands, the Homebrew formula and the native installer keep working.

### Agent: Live Desktop video on Windows and the phone

- On Windows, Live Desktop plays as video with nothing to install, as on a Mac. A computer that cannot encode video keeps sending pictures.
- The phone app plays Live Desktop as video, and goes back to pictures when the video cannot connect or stalls.

### Security

- Security improvements.

## 0.9.0 - 2026-12-06

### Agent: Live Desktop

- Live Desktop, a remote desktop built into Remote Arc: watch a computer's screen live from the Dashboard or the phone app, and see where the AI clicks. Protected windows stay masked, a locked screen is never shown, and capture stops when nobody watches.
- With the owner's "Use from Live Desktop" switch on, the owner can use the computer's mouse and keyboard from the view and pause or resume the AI. The person always wins. Typing works with input methods such as Pinyin and with a phone's keyboard.
- Data saver sends a smaller picture, on its own when the connection is slow, or always or never as chosen in Settings.
- On a Mac, Live Desktop can play as video with nothing to install, and goes back to pictures where video is not available.
- Every kind of AI (a conversation, Arc, a routine or an Agent Orchestration agent) needs its own consent to use the desktop, one at a time. Viewers see which kind is working, and an AI on the desktop can ask the owner for help.
- A computer that cannot offer desktop control says why (Wayland, WSL, no display and others).
- A computer's details on the Dashboard, the desktop app and the phone app show each disk's free space, the battery, the operating system, the processor and when it started.

### Desktop and phone apps

- Remote Arc for Mac and for Windows include this Agent, so Live Desktop works once the app is installed and desktop control is turned on for the computer.
- The desktop app's Overview shows About this computer, and its Settings gain Devices.
- On a computer paired with another account, the desktop app says how to manage it or use it from your own account, and offers to switch account.
- The phone app opens Live Desktop from each computer, and its Settings set desktop control, data saver and the first screen for each computer.
- The phone app's Arc conversations can show the model's thought process.

## 0.8.2 - 2026-12-03

### Agent: resumable file transfers and coding sessions

- Large uploads and transfers between paired computers resume after the Agent restarts, and support files up to 50 GiB, subject to access and usage limits.
- Agent Orchestration supports Antigravity and lets Claude Code keep a live session in an additional signed-in account. Claude Code follows the computer's protected-path rules in an orchestrated workspace.
- Browser Runner snapshots now include controls that handle clicks through scripts.
- On Windows, the Agent finds the Codex CLI that comes with the Codex desktop app, and says when Codex refuses to start its sandbox.

## 0.8.1 - 2026-11-25

### Agent: a signed Remote Arc.app on the Mac

- On a Mac, the Agent runs as Remote Arc.app, signed and notarized by Apple. System Settings shows it as Remote Arc, and permissions such as Screen Recording carry over from one release to the next.
- Agents installed with Homebrew, npm or the curl installer also run as the signed app on a Mac, once its checksum and signature check out.
- The Agent records why it stopped, such as the system, a Dashboard stop or an update, so a computer that went offline can be explained.

### Desktop app

- Remote Arc for Mac: the desktop app for Apple silicon and Intel Macs, signed and notarized, with the signed Agent inside.

### Cloud service

- Agent Orchestration (Beta): choose the model and reasoning effort for Claude Code, Codex and Gemini CLI. Before an agent starts, each computer and folder is checked, with what to fix.

## 0.8.0 - 2026-11-23

### Agent: computer use on Windows, macOS and Linux

- Computer use: with the owner's switch on for a computer, an AI can see the screen and use the mouse and keyboard on Windows, macOS and Linux (X11). The person always wins: moving the mouse or typing stops the AI, a locked screen is refused, and an "AI is using this computer" notice stays on screen. Password managers and system sign-in prompts are protected.
- On a Mac, computer use needs Screen Recording and Accessibility, which the first use asks for. Typing works with any keyboard layout or input method, including Chinese and emoji.
- Agent Orchestration: the Agent runs Claude Code, Codex and Gemini CLI for the Dashboard, in a worktree of their own or a trusted folder, answers their permission questions as you decide, continues sessions already on the computer, and stops a session after two idle hours.
- The Agent keeps to your plan's limit on background commands running at once.
- An Agent started by the desktop app pairs through the app's sign-in instead of opening a browser.
- The background connection is on by default for every way of starting the Agent, so a computer stays online after its terminal closes. You can turn it off in Dashboard → Devices or with `--no-background`.

### Desktop app

- Remote Arc for Windows: an app with the Agent inside. Sign in once and it sets the computer up; it shows the computer's state, approvals and work, changes its access and trusted folders, and opens Claude or ChatGPT. The installer is not code-signed yet, so Windows SmartScreen asks you to confirm the first run.

### Cloud service

- Computer use (`desktop_snapshot` and `desktop_act`) is offered to AI clients for computers whose owner turned it on. Routines, Arc runs and file links cannot use it, because nobody is there to take over. Computer use is a Pro and Max feature.
- Plans set how many background commands run at once across an account's computers; Free runs one.
- Agent Orchestration in the Dashboard: agents side by side, with their replies, tool calls, approvals, usage and pull requests.
- Gmail and Google Drive Apps use their own Google sign-in, separate from signing in to Remote Arc with Google.

### Website, Dashboard and billing

- New routine offers two ways to make a routine.

## 0.7.3 - 2026-11-16

### Agent: calls run on a wrong clock, and clearer path errors

- A computer whose clock is wrong, for example from a wrong time zone, no longer refuses every call. A call past its deadline is still refused.
- File tools and `start_process` now say clearly when a path or working folder does not exist, cannot be accessed or is the wrong kind, the same on macOS, Linux and Windows.
- `list_processes` that runs too long now fails promptly with a clear error, instead of returning an empty list after waiting longer.

### Cloud service

- AI clients get clear errors for missing paths and for Browser Runner and browser extension problems, also from older Agents and extensions, instead of an unrecognised tool error.

### Website, Dashboard and billing

- Free: after the monthly calls, reads, process status, stopping processes and Undo stay available, while file changes, commands and App actions pause until the reset. Routines stop before changing anything on a Free account past its allowance.
- A 7-day trial of Pro or Max, monthly or yearly, with 300 Arc Credits, starts at checkout with a saved payment method and becomes the chosen plan unless it is cancelled in Billing settings.
- Pro to Max takes effect at once, with Pro's unused time credited, after you confirm the amount. Downgrades and yearly to monthly take effect at the end of the paid period.
- Slack and webhook notifications for routines: decisions waiting, automatic repairs, failed runs and notify steps.

## 0.7.2 - 2026-11-14

### Source and releases

- Remote Arc's client source is public at `github.com/Remote-Arc/remote-arc`, and releases are built from it.

### Agent

- A write, edit or Undo that cannot start in time, for example behind a file lock from antivirus or a sync client, is refused with nothing changed, instead of possibly running later. A retrying AI client no longer writes twice or writes stale content.
- Writes stay fast on computers with a long Undo history.

### Website, Dashboard and billing

- A page opened before a release no longer goes blank when it needs a file the release removed; it reloads once.
- When a subscription renewal charge fails, the plan stays active for 7 days while the charge is retried, and a later successful charge keeps the original renewal date.

## 0.7.1 - 2026-11-13

### Downloads and the Homebrew tap move to Remote-Arc

- Homebrew now taps `remote-arc/remote-arc` from `github.com/Remote-Arc/remote-arc`, and downloads come from Remote-Arc's GitHub Releases.
- If you installed with Homebrew before, re-tap once: `brew untap yaohuangguan/remote-arc`, then `brew tap remote-arc/remote-arc https://github.com/Remote-Arc/remote-arc` and `brew install remote-arc/remote-arc/remotelink`.

### Agent and installers

- After a first install, the installer starts the Agent.
- Background Agents on Linux, macOS and Windows can be updated from the Dashboard with "Update now", which is refused while work is running. Agents from 0.7.1 on can update this way; older Agents keep the copy-command upgrade.
- Updates remove older release files and keep the previous release, so going back one version needs no download.

### Safety Guard

- The owner of a computer can allow shutdown and restart for it, in File boundaries & recovery on the Dashboard. It is off by default; disk erasure, raw disk writes and deleting system folders stay blocked either way.
- Commands such as `systemctl poweroff`, `reboot`, `Stop-Computer` and `Restart-Computer` now count as shutdown and restart. Commands such as `systemctl restart nginx` are not affected.
- Ordinary deletes that were refused now run, such as the contents of `/root` and `/srv`, an app's own folder under Program Files, and paths built from `$PWD`. The folders themselves, credentials folders such as `/root/.ssh` and Program Files' shared parts stay protected.

### MCP

- New `fleet_run` tool runs one command, file read or directory listing on up to 25 computers at once and returns each computer's result. Computers that cannot take the call are reported as skipped, with the reason.

### Website, Dashboard and email

- A plan paid with Link from a US bank account is now applied.

## 0.7.0 - 2026-11-09

### Free, Pro and Max plans with computer limits

- Free, Pro and Max plans, each covering a set number of computers. Computers beyond the plan's limit are paused, never unpaired, and you choose in the Dashboard which stay active. Paused computers return when the account subscribes again.
- A Free account that uses its monthly calls gets a slow lane until the monthly reset instead of a hard stop. (Since changed: Free past its allowance keeps only a read-only slow lane.)
- Pro at US$149/year with monthly Arc Credits. An unfinished checkout can be resumed.

### Agent: pushed approvals, own download mirror and Linux recovery

- A terminal shows a new write approval at once.
- Installs and upgrades no longer fail when GitHub downloads are down.
- On Linux, background recovery keeps the Agent running after you log out and starts it at boot, also for installs made by older Agents.

### Dashboard, website and reliability

- The Dashboard updates live, and browser tasks appear in pending approvals.
- Agent Playbook is in the Skill catalog.

## 0.6.6 - 2026-11-03

### Mac connection recovery and clearer execution health

- The Agent reconnects after a Mac wakes from sleep before it runs waiting calls, and an expired call is refused before it starts.
- While a task you allowed to keep the computer awake runs, a Mac on power stays awake; the display can still sleep.
- The Dashboard shows when a device signal expired or a result was not confirmed, and offers the owner a connection recovery check. An uncertain operation is never run again automatically.

### Google Apps Beta

- Google Apps (Beta) can be requested, separate from signing in with Google. Google Apps call contents are kept for seven days.

## 0.6.5 - 2026-10-28

### Dashboard browser authentication and reliable process admission

- Allow or revoke one-time code sign-in and supported CAPTCHA controls per computer and per website from the Dashboard.
- Shared tabs and the Remote Arc Browser extension (0.4.1) follow the same one-time code rules. CAPTCHA response tokens stay private, and final submissions still need their own approval.
- Authentication codes are never recorded or kept in resumable links.
- Up to 64 commands can run at once by default, configurable with `REMOTEARC_MAX_ACTIVE_PROCESSES`, and finished commands no longer take running slots.

### Device tools, browser handoff and local media

- Your AI can see Codex and Claude Code sessions and worktrees on a computer, read-only, with credentials hidden.
- Your AI can search and read Skills.
- Browser tasks can hand delayed verification to you, and wait for a page, an upload or for you to finish a step.
- The owner can watch a browser task live, view-only, in the Dashboard.
- Process status can wait up to 40 seconds for output or completion.
- Guidance for video, maps and Whisper transcription, with rules for large downloads.

### Video uploads and clearer setup on Windows and WSL

- Browser Runner can attach video (mp4, mov, m4v, webm, up to 2 GB), audio (mp3, wav, m4a, up to 512 MB) and more document and image types (csv, xlsx, pptx, gif, webp).
- Automatic Codex setup works with Codex 0.163 and later. When Codex cannot list its ChatGPT connectors, the message says how to continue.
- In WSL, a missing Claude Code or Codex now explains that Windows apps are set up by running `npx remotelink@latest` in Windows PowerShell.
- When an old global install runs an older version than the running Agent, the message points to `npx remotelink@latest`.
- On Windows, command output in the console's code page (for example GBK on Chinese Windows) is no longer garbled.
- `start_process` tells the AI which shell runs the command, how to use PowerShell, and when to allow more time or run in the background.
- A connection made before a newer permission (for example Apps access) explains that you should reconnect Remote Arc in the AI app's connector settings.

### Correct systemd service log paths

- On Linux and WSL, the background service writes Agent logs without path warnings, including paths with spaces or Unicode.

## 0.6.3 - 2026-10-23

### Connected browsers and Slack conversations

- Browser Runner task windows stay out of sight on desktop computers. You can show or hide one without losing what was entered, and it goes back out of sight once you finish a sign-in.
- Slack account confirmation, links and member lookup work. Linked users use their own Arc account, device access and allowance, and failed verification is explained instead of dropping the conversation.
- Arc in Slack confirms each message at once and can show that it is working.
- Upgrading is one command that takes over an older idle Agent, asks before interrupting active work, and keeps the computer's recovery setting.
- In the browser extension, Space-key actions and older click calls go through the same submit checks as ordinary clicks, across tabs.

### Remote Arc Browser extension 0.4.0

- The extension can now work on its own in your browser, on sites you allowed: it opens tabs in the background, signed in as you are, and clicks, fills, selects, presses keys, scrolls, navigates and fills whole forms.
- Sites are allowed one at a time through Chrome's own permission prompt, from the popup or when the AI asks for a site. The popup lists allowed sites and removes them. The extension still has no access to all sites, cookies or passwords.
- Orders, payments, posts, comments, messages and other final submits are sent only once, and a repeat of the same form is refused until the first is confirmed.
- Passwords, card numbers and file pickers are never filled; one-time codes can be, unless you turn that off in the popup.
- Already paired extensions need no new pairing. An extension older than 0.4.0 is asked to update.

## 0.6.2 - 2026-10-23

### Browser Runner, native client setup and device upgrades

- Browser Runner (beta) in the native Agent: browser tasks in Chrome, Edge or Chromium with declared site limits, submit receipts and recovery after a restart. Turn it on for each computer in the Dashboard.
- Browser Runner can use your running Chrome (`browser=your_chrome`) with your existing sign-ins, in a window of its own. Chrome 144 and later asks you to approve each new connection. Your Chrome profile is kept when a task closes.
- Browser Runner waits for pages to settle instead of fixed delays, can fill a whole form at once, and can return the page that results.
- Sign-in steps and intermediate pages can be retried; final submit, pay, book, post and send actions are sent only once and need confirmation.
- Open CAPTCHA challenges are handed to you, and the task resumes when they close. The AI cannot read or fill CAPTCHA responses.
- Browser profiles and saved sign-ins are kept across conversations.
- One-time sign-in codes can be filled from connected sources you authorized, without recording them. Each computer can turn this off. Passwords and payment details are never typed from the conversation.
- Save sign-ins on the computer with `remotelink vault add`, used only on the saved site and protected by Windows DPAPI, the macOS Keychain or a file only you can read.
- At startup, the Agent sets up Codex and Claude Code in the background, keeping existing settings; a problem never blocks the Agent.
- On Windows, the Agent finds AI clients installed with npm more reliably.
- A newer release replaces an older idle Agent, keeping pairing, permissions, pause state and recovery. An Agent with work running asks first.
- Browser tools are named `browser_runner_*` and `shared_tab_*`. Refresh your AI client's tool list after updating.
- Fleet places work by each computer's processor and free memory, within its permissions.

## 0.6.1 - 2026-10-11

### Native pause, resume and recovery fixes

- Pause a computer from the Dashboard: its files, terminal and processes are unavailable until you resume it.
- A paused computer stays paused across restarts.
- Disconnect Completely turns off background recovery and disconnects the computer until it is restarted locally. A paused computer can also be fully disconnected.
- Stop Agent works again from the Dashboard, and reports success only once the computer has disconnected.
- On macOS, an older idle background Agent moves to the native service on its own, keeping its pairing.

## 0.6.0 - 2026-10-09

### Native Go Agent and Execution Core by default

- The native Go Agent is now the default for `npx remotelink`. `--ts` keeps the previous Agent.
- Settings and Undo history stay where they were, in `~/.remotearc`.
- Undo keeps the right order during rapid edits and when the clock goes back.
- Standalone `remotelink` binaries and a Homebrew `remotelink` formula install the Agent without Node.js. The `remotelink-go` formula still works.

## 0.5.0 - 2026-10-08

### Complete native Go device runtime

- An opt-in native Go Agent with pairing, file and process tools, Undo, local MCP and background recovery.
- Try it with `npx remotelink@latest --go`; `--ts` keeps the current Agent.
- Native binaries for Windows, macOS and Linux on amd64 and arm64, and a Homebrew formula, install without Node.js.

## 0.4.8 - 2026-10-08

### Device-local execution logs in Dashboard

- Dashboard → Activity & details shows a live execution log, read on demand from the computer's own local log: recent tool calls, failures, reconnects and recovery.
- The log stays on the computer and is not stored in the cloud. Older Agents are asked to update.

## 0.4.7 - 2026-10-07

### Pairing repair

- Forget device now disconnects the computer at once, and the Agent clears its credentials and starts pairing again.

## 0.4.6 - 2026-10-07

### Safe Agent handoff and runtime visibility

- Upgrading over an older background Agent now stops it, replaces it and restarts it, instead of leaving the new one waiting.
- The Dashboard shows each computer's running Agent version and flags computers that are behind.
- Experimental Agent Goal tools are no longer offered to AI clients.
- Device discovery and computer tool calls keep working while the service is updated.

## 0.4.5 - 2026-10-06

### Safer background upgrades

- Upgrading hands over safely from a known older background Agent, keeping pairing and settings and never running two at once.
- ChatGPT now sees every Remote Arc tool, including durable tasks and Agent Goals.

## 0.4.4 - 2026-10-05

### Durable tasks and adaptive execution

- A goal is created from its objective, who decides, a budget and its triggers; command automations stay available separately.
- Scheduled tasks start on time again, and resumed goals keep their queued events.
- A failed or malformed response shows an error you can recover from instead of crashing the page.
- Turning on recovery keeps the attached terminal and its history.
- Only one Agent runs work on a computer at a time; other terminals show its log.
- On Windows, background recovery restarts the Agent if it stops.
- The Dashboard shows recovery, its supervisor and the live connection separately. Turning off recovery keeps the Agent running; stopping it is a separate action.

## 0.4.3 - 2026-10-05

### Reliable background connections

- Background Agents on macOS no longer crash over and over at start.
- On Windows, the background connection no longer needs administrator rights.
- The Dashboard shows whether the background Agent is running, with its version and connection time, and can repair or stop it.
- Turning off background mode stops the background Agent at once.

## 0.4.2 - 2026-10-05

### Fix for the broken 0.4.1 release

- Fixes the 0.4.1 release, which installed but failed at startup.

## 0.4.1 - 2026-10-05

### Broken release, superseded

- **Broken release:** the CLI installed but failed at startup. Superseded by 0.4.2.

## 0.4.0 - 2026-10-05

### Trusted Write Locations and Approval Broker

### Security and permissions

- **Trusted Write Locations** set where the AI may change files; they no longer limit what it can see.
- Ordinary, non-sensitive files can be read outside Trusted Write Locations.
- The **Approval Broker** asks you before `write_file` and `edit_block` change files outside them.
- Choose **Allow once**, **Allow 10 min**, **Trust this folder** or **Deny**, in the Dashboard or the terminal. Allow once is used up after one write.
- Each approval applies only to that request, computer, AI client and file.
- Sensitive Path Protection always applies to remote MCP and can no longer be turned off remotely. Narrow exceptions remain for files that need them.
- Revoking an AI client's authorization revokes only that one, not every session of the client.
- Security audit events show which request and client acted.
- Safety Guard no longer blocks commands that merely contain destructive keywords.

### Reliability and compatibility

- Terminal commands stay a separate high-risk permission; Trusted Write Locations are not an operating-system sandbox.
- Older Agents also trigger the new approval flow.

### Browser and product surface

- Browser extension permissions stay separate for each tab and each computer.
