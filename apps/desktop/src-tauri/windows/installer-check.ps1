# Tries the Windows installer on a new Windows (.github/workflows/desktop-installer.yml):
# from a published release to this one, and what someone sees on each page.
#   -Old   the published installer to start from
#   -New   the installer built from this folder (stand-in-bundle.sh)
#   -Shots a folder for a picture of every page, of the old and the new installer
# It fails at the first thing that is not as it should be.
param(
  [Parameter(Mandatory)] [string] $Old,
  [Parameter(Mandatory)] [string] $New,
  [Parameter(Mandatory)] [string] $Shots
)
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @"
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class Win {
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern IntPtr FindWindowEx(IntPtr parent, IntPtr after, string cls, string title);
  [DllImport("user32.dll")] public static extern IntPtr GetDlgItem(IntPtr dialog, int id);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr SendMessage(IntPtr h, int msg, IntPtr w, string l);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, StringBuilder text, int size);
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int Left, Top, Right, Bottom; }
}
"@

# Where the app goes and is registered: named after productName, "Remote Arc",
# which stays so that an update replaces what is there.
$app = Join-Path $env:LOCALAPPDATA "Remote Arc"
$programs = [Environment]::GetFolderPath("Programs")
$desktop = [Environment]::GetFolderPath("Desktop")
$uninstall = @(
  "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall",
  "HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall",
  "HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall"
)
New-Item -ItemType Directory -Force $Shots | Out-Null

function Fail([string] $what) { throw "FAIL: $what" }
function Check([bool] $ok, [string] $what) { if (-not $ok) { Fail $what }; Write-Host "ok: $what" }

function Install([string] $installer, [string[]] $arguments) {
  $p = Start-Process -FilePath $installer -ArgumentList $arguments -Wait -PassThru
  return $p.ExitCode
}

# The words of the message box in front: 65535 is its text
function MessageText {
  $text = New-Object System.Text.StringBuilder 1024
  [Win]::GetWindowText([Win]::GetDlgItem([Win]::GetForegroundWindow(), 65535), $text, 1024) | Out-Null
  return $text.ToString()
}

function Entries {
  foreach ($root in $uninstall) {
    if (Test-Path $root) {
      Get-ChildItem $root | ForEach-Object { Get-ItemProperty $_.PSPath } |
        Where-Object { $_.DisplayName -match "Remote ?Arc" }
    }
  }
}

function Shortcuts {
  Get-ChildItem $programs, $desktop -Filter *.lnk -Recurse -ErrorAction SilentlyContinue |
    Where-Object { $_.BaseName -match "^Remote ?Arc$" }
}

function Target([string] $lnk) {
  (New-Object -ComObject WScript.Shell).CreateShortcut($lnk).TargetPath
}

function WaitGone([string] $path) {
  foreach ($i in 1..60) { if (-not (Test-Path $path)) { return }; Start-Sleep 1 }
  Fail "$path is still there a minute after uninstalling"
}

function StopApp { Get-Process remote-arc-desktop, remotelink -ErrorAction SilentlyContinue | Stop-Process -Force }

# --- The pages, as somebody clicks through them --------------------------------

# The installer's window, brought to the front.
function Window($process) {
  foreach ($i in 1..30) {
    $process.Refresh()
    if ($process.MainWindowHandle -ne 0) {
      [Win]::SetForegroundWindow($process.MainWindowHandle) | Out-Null
      Start-Sleep -Milliseconds 700
      return $process.MainWindowHandle
    }
    Start-Sleep 1
  }
  Fail "the installer showed no window"
}

# A picture of the window in front, or with -Around, of the installer's window
# and what is around it (a message over it).
function Shot([string] $name, [int] $Around = 0) {
  Start-Sleep -Milliseconds 900
  $r = New-Object Win+RECT
  $window = if ($Around -gt 0) { $script:installer } else { [Win]::GetForegroundWindow() }
  [Win]::GetWindowRect($window, [ref] $r) | Out-Null
  $left = $r.Left - $Around; $top = $r.Top - [int]($Around / 2)
  $w = $r.Right - $r.Left + 2 * $Around; $h = $r.Bottom - $r.Top + $Around
  $picture = New-Object System.Drawing.Bitmap $w, $h
  [System.Drawing.Graphics]::FromImage($picture).CopyFromScreen($left, $top, 0, 0, $picture.Size)
  $picture.Save((Join-Path $Shots "$name.png"))
  Write-Host "picture: $name"
}

function Press([string] $keys) {
  [System.Windows.Forms.SendKeys]::SendWait($keys)
}

# Puts a folder in the folder page's box (1019), as typing it there does.
function FolderBox([string] $folder) {
  $page = [Win]::FindWindowEx($script:installer, [IntPtr]::Zero, "#32770", $null)
  $box = [Win]::GetDlgItem($page, 1019)
  if ($box -eq [IntPtr]::Zero) { Fail "no folder box on the folder page" }
  [Win]::SendMessage($box, 0x000C, [IntPtr]::Zero, $folder) | Out-Null
  [Win]::SetForegroundWindow($script:installer) | Out-Null
  Start-Sleep -Milliseconds 500
}

# Welcome, folder, installing, finished: Enter is the default button on each.
# Opens the folder page.
function Pages([string] $file, [string] $as) {
  $p = Start-Process -FilePath $file -PassThru
  $script:installer = Window $p
  Shot "$as-1-welcome"
  Press "{ENTER}"
  Shot "$as-2-folder"
  return $p
}

# After the folder page: installing, which stays open when done (Next), then finished.
function Finish($p, [string] $as) {
  foreach ($i in 1..120) {
    Start-Sleep 1
    if (Test-Path (Join-Path $app "uninstall.exe")) { break }
  }
  Start-Sleep 3
  Window $p | Out-Null
  Shot "$as-3-installed"
  Press "{ENTER}"
  Shot "$as-4-finished"
  # Leave the app closed: clear "Run" (Alt+R), then Finish
  Press "%r"; Press "{ENTER}"
  $p.WaitForExit(30000) | Out-Null
  StopApp
}

Write-Host "--- The pages of the published installer"
$p = Pages $Old "old"
Press "{ENTER}"
Finish $p "old"
& (Join-Path $app "uninstall.exe") /S
WaitGone (Join-Path $app "remote-arc-desktop.exe")

Write-Host "--- The pages of this one, first with folders it cannot use"
$p = Pages $New "new"
# The root of a drive that is there: NSIS's own rule, which the page now explains
$root = (Get-Location).Drive.Root
FolderBox $root
Press "{ENTER}"
Shot "new-2a-root-of-a-drive" -Around 160
Check ((MessageText) -match "needs a folder of its own, not a whole drive") "the root of a drive is refused as a whole drive"
# No: keep the folder, and the page stays
Press "n"
Start-Sleep 2
Check ((-not $p.HasExited) -and -not (Test-Path (Join-Path $root "uninstall.exe"))) "nothing is installed at the root of $root"
# A drive that is not there
FolderBox "Q:\RemoteArc"
Press "{ENTER}"
Shot "new-2b-folder-cannot-be-written" -Around 160
Check ((MessageText) -match "can't be installed in this folder") "a drive that is not there is refused as a folder that cannot be written"
# Yes: the default folder goes back in the box, and the page stays
Press "{ENTER}"
Shot "new-2c-default-folder-back"
Check (-not (Test-Path (Join-Path $app "remote-arc-desktop.exe"))) "nothing is installed while the folder is refused"
Press "{ENTER}"
Finish $p "new"
& (Join-Path $app "uninstall.exe") /S
WaitGone (Join-Path $app "remote-arc-desktop.exe")
Check (@(Entries).Count -eq 0) "uninstalling leaves no entry in Installed apps"
Check (@(Shortcuts).Count -eq 0) "uninstalling leaves no shortcut"

# --- From the published release to this one, as an update does it -------------

Write-Host "--- The published release, installed as the website's installer does"
Check ((Install $Old @("/S")) -eq 0) "the published installer installs"
$before = @(Entries)
Check ($before.Count -eq 1) "one entry in Installed apps before"
Check (@(Shortcuts | Where-Object BaseName -eq "Remote Arc").Count -ge 1) "the published release made its shortcuts as Remote Arc"
$appData = Join-Path $env:APPDATA "app.remotearc.desktop"
$localData = Join-Path $env:LOCALAPPDATA "app.remotearc.desktop"
New-Item -ItemType Directory -Force $appData, $localData | Out-Null
Set-Content (Join-Path $appData "kept.txt") "settings"
Set-Content (Join-Path $localData "kept.txt") "sign-in"

Write-Host "--- This installer over it"
Check ((Install $New @("/S")) -eq 0) "this installer installs over it"
$after = @(Entries)
Check ($after.Count -eq 1) "still one entry in Installed apps"
Check ($after[0].DisplayName -eq "RemoteArc") "it is called RemoteArc: $($after[0].DisplayName)"
Check ($after[0].PSChildName -eq "Remote Arc") "under the same key as before: $($after[0].PSChildName)"
Check ($after[0].UninstallString -eq "`"$app\uninstall.exe`"") "and in the same folder: $($after[0].UninstallString)"
Check (@(Get-ChildItem (Split-Path $app) -Directory | Where-Object Name -match "^Remote ?Arc$").Count -eq 1) "one program folder"
$links = @(Shortcuts)
Check (@($links | Where-Object BaseName -eq "Remote Arc").Count -eq 0) "no shortcut is left under the old name"
Check (@($links | Where-Object { $_.DirectoryName -eq $programs }).Count -eq 1) "one start menu shortcut"
Check (@($links | Where-Object { $_.DirectoryName -eq $desktop }).Count -eq 1) "one desktop shortcut"
foreach ($link in $links) {
  Check ($link.BaseName -eq "RemoteArc") "$($link.FullName) is called RemoteArc"
  Check ((Target $link.FullName) -eq "$app\remote-arc-desktop.exe") "$($link.Name) opens the app"
}
Check ((Test-Path (Join-Path $appData "kept.txt")) -and (Test-Path (Join-Path $localData "kept.txt"))) "settings and sign-in are kept"

Write-Host "--- An update does not bring back a shortcut somebody deleted"
Remove-Item (Join-Path $desktop "RemoteArc.lnk")
Check ((Install $New @("/S", "/UPDATE")) -eq 0) "an update installs"
Check (-not (Test-Path (Join-Path $desktop "RemoteArc.lnk"))) "the deleted desktop shortcut stays deleted"
Check ((Test-Path (Join-Path $programs "RemoteArc.lnk"))) "the start menu shortcut is still there"

Write-Host "--- A silent update that cannot write to the folder it remembers stops, and says so"
# The installer goes back to the folder the uninstall entry names.
$key = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Remote Arc"
$registered = (Get-ItemProperty $key).UninstallString
Set-ItemProperty $key UninstallString '"Q:\RemoteArc\uninstall.exe"'
$code = Install $New @("/S", "/UPDATE")
Set-ItemProperty $key UninstallString $registered
Check ($code -eq 1) "on a drive that is not there: exit code $code"
icacls $app /deny "$($env:USERNAME):(OI)(CI)(W,AD,WD)" | Out-Null
$code = Install $New @("/S", "/UPDATE")
icacls $app /remove:d "$env:USERNAME" | Out-Null
Check ($code -eq 1) "in a folder this account may not write to: exit code $code"
Check (@(Entries).Count -eq 1) "still one entry in Installed apps"
Check ((Test-Path (Join-Path $app "remote-arc-desktop.exe")) -and -not (Test-Path "$env:LOCALAPPDATA\RemoteArc")) "the installed app is untouched, and nothing went elsewhere"

Write-Host "--- Uninstalling"
& (Join-Path $app "uninstall.exe") /S
WaitGone (Join-Path $app "remote-arc-desktop.exe")
Check (@(Entries).Count -eq 0) "no entry in Installed apps"
Check (@(Shortcuts).Count -eq 0) "no shortcut"
Check (-not (Test-Path (Join-Path $app "remotelink.exe"))) "the Agent is gone from the program folder"

# --- A one-click update, started as the app starts it (app-update, windows.rs) ---

Write-Host "--- The published release in a folder somebody chose, then a one-click update"
$chosen = "C:\Chosen folder\Remote Arc"
Check ((Install $Old @("/S", "/D=$chosen")) -eq 0) "the published installer installs in $chosen"
StopApp
Remove-Item (Join-Path $desktop "Remote Arc.lnk")
# `/D=` last, with its spaces and no quotes, exactly as the app passes it
$p = Start-Process -FilePath $New -ArgumentList "/P /UPDATE /R /D=$chosen" -PassThru
Check ($p.WaitForExit(180000)) "the update finishes"
Check ($p.ExitCode -eq 0) "the update exits with 0: $($p.ExitCode)"
$after = @(Entries)
Check ($after.Count -eq 1) "one entry in Installed apps"
Check ($after[0].DisplayName -eq "RemoteArc") "it is called RemoteArc: $($after[0].DisplayName)"
Check ($after[0].UninstallString -eq "`"$chosen\uninstall.exe`"") "in the folder somebody chose: $($after[0].UninstallString)"
Check (-not (Test-Path (Join-Path $app "remote-arc-desktop.exe"))) "nothing went to the default folder"
$links = @(Shortcuts)
Check (@($links | Where-Object BaseName -eq "Remote Arc").Count -eq 0) "no shortcut is left under the old name"
Check (@($links | Where-Object { $_.FullName -eq (Join-Path $programs "RemoteArc.lnk") }).Count -eq 1) "one start menu shortcut, called RemoteArc"
Check ((Target (Join-Path $programs "RemoteArc.lnk")) -eq "$chosen\remote-arc-desktop.exe") "it opens the app in that folder"
Check (@($links | Where-Object { $_.DirectoryName -eq $desktop }).Count -eq 0) "the desktop shortcut somebody deleted stays deleted"
$opened = $null
foreach ($i in 1..30) {
  $opened = Get-Process remote-arc-desktop -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq "$chosen\remote-arc-desktop.exe" }
  if ($opened) { break }
  Start-Sleep 1
}
Check ([bool] $opened) "the app opens by itself after the update"
StopApp
& (Join-Path $chosen "uninstall.exe") /S
WaitGone (Join-Path $chosen "remote-arc-desktop.exe")
Check (@(Entries).Count -eq 0) "uninstalling leaves no entry in Installed apps"
Check (@(Shortcuts).Count -eq 0) "uninstalling leaves no shortcut"

Write-Host "PASS: the installer is called RemoteArc on every page, in its shortcuts and in Installed apps; over the published release, by itself or as a one-click update, it keeps one program, one entry and one of each shortcut, and the settings; it stops on a folder it cannot use, on its page and when silent; and it uninstalls cleanly"
