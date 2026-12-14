package loginwindow

import "strconv"

// The before-login service. A Mac with FileVault comes back from a restart
// at its login window, with nobody signed in, and the owner's Agent starts
// only once they sign in. install therefore also installs a LaunchDaemon
// that macOS starts at boot as the owner's own account (UserName, never
// root): `remotelink before-login` runs the owner's Agent while they have no
// session, so the computer is back in Remote Arc a minute after a restart,
// Live Desktop shows the login window through the helper and the owner can
// sign in from there. Once they have signed in, it hands the Agent over to
// their usual one (internal/beforelogin). It runs only while background
// recovery is on. It writes its own log, as the account, so launchd never
// opens a file in the account's home as root.

// beforeLoginPrefix starts every before-login LaunchDaemon's label.
const beforeLoginPrefix = "app.remotearc.agent.before-login."

// BeforeLoginLabel is the LaunchDaemon's label for an account.
func BeforeLoginLabel(uid int) string { return beforeLoginPrefix + strconv.Itoa(uid) }

// BeforeLoginPlistPath is where the LaunchDaemon for an account is installed.
func BeforeLoginPlistPath(uid int) string {
	return "/Library/LaunchDaemons/" + BeforeLoginLabel(uid) + ".plist"
}

// BeforeLoginPlist is the LaunchDaemon that runs program (the helper's copy
// of the signed app, which only root can change) as the account user, in
// its home.
func BeforeLoginPlist(program, user, home string, uid int) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>` + BeforeLoginLabel(uid) + `</string>
  <key>UserName</key>
  <string>` + escapeXML(user) + `</string>
  <key>GroupName</key>
  <string>staff</string>
  <key>SessionCreate</key>
  <true/>
  <key>EnvironmentVariables</key>
  <dict>
    <key>HOME</key>
    <string>` + escapeXML(home) + `</string>
    <key>USER</key>
    <string>` + escapeXML(user) + `</string>
    <key>LOGNAME</key>
    <string>` + escapeXML(user) + `</string>
    <key>PATH</key>
    <string>/usr/bin:/bin:/usr/sbin:/sbin</string>
  </dict>
  <key>WorkingDirectory</key>
  <string>` + escapeXML(home) + `</string>
  <key>ProgramArguments</key>
  <array>
    <string>` + escapeXML(program) + `</string>
    <string>before-login</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>10</integer>
  <key>ExitTimeOut</key>
  <integer>30</integer>
</dict>
</plist>
`
}
