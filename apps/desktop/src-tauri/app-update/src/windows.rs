//! Windows: the published installer, run over this app without questions.
//! It is not signed, so it must be the file that its published checksum names
//! until the moment it runs.

use crate::disk::{self, Own};
use crate::{fetch, release, App, Cancel, Failure, Phase, Progress, Tell, HAND_OVER};
use std::ffi::OsString;
use std::fs::File;
use std::io::{BufRead, BufReader, Read, Write};
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

/// What the program that sees the installer through says once it runs.
const STARTED: &str = "started";

pub struct Ready {
    /// Where this app is installed; perhaps a folder that the person chose.
    place: PathBuf,
    /// Open so that nobody can change, replace or delete the installer.
    held: File,
    /// The folder with the installer in it.
    own: Own,
}

pub fn prepare(
    from: &fetch::Places,
    app: &App,
    version: &str,
    cancel: &Cancel,
    tell: Tell,
) -> Result<Ready, Failure> {
    if !disk::writable(&app.place) {
        return Err(Failure::NotWritable);
    }
    let own = Own::new_in(&app.scratch)?;
    let installer = own.path().join(release::WINDOWS_FILE);
    let wanted = from.download(version, release::WINDOWS_FILE, &installer, cancel, tell)?;

    tell(Progress::at(Phase::Checking));
    let mut held = hold(&installer)?;
    if fetch::sum_of(&mut held)? != wanted {
        return Err(Failure::CheckFailed);
    }
    tell(Progress::at(Phase::Preparing));
    // The new files need about what the old ones have, and the old Agent
    // stays beside the new one while it runs (windows/hooks.nsh).
    disk::room_for(&app.place, disk::size_of(&app.place)?)?;
    cancel.check()?;
    Ok(Ready {
        place: app.place.clone(),
        held,
        own,
    })
}

/// Opens a file so that others may read and run it, and nothing else.
fn hold(path: &Path) -> std::io::Result<File> {
    let mut options = File::options();
    options.read(true);
    #[cfg(windows)]
    std::os::windows::fs::OpenOptionsExt::share_mode(
        &mut options,
        windows_sys::Win32::Storage::FileSystem::FILE_SHARE_READ,
    );
    options.open(path)
}

/// What the installer is told (installer.nsi of tauri-bundler, which
/// @tauri-apps/cli brings): /P shows only how far it is and asks nothing,
/// /UPDATE leaves the old uninstaller alone, /R opens the app at the end, and
/// /D= is the folder. /D= has to be the last, without quotes.
fn arguments(place: &Path) -> Vec<OsString> {
    let mut folder = OsString::from("/D=");
    folder.push(place);
    vec!["/P".into(), "/UPDATE".into(), "/R".into(), folder]
}

/// The installer of a release, as it is run over the app in `place`.
fn run_over(installer: &Path, place: &Path) -> Command {
    let mut command = Command::new(installer);
    #[cfg(windows)]
    for argument in arguments(place) {
        std::os::windows::process::CommandExt::raw_arg(&mut command, argument);
    }
    #[cfg(not(windows))]
    command.args(arguments(place));
    command
}

impl Ready {
    /// The app quits while the installer runs, so another program has to see
    /// it through: a copy of this one, for the installer replaces this one.
    pub fn install(self, _version: &str) -> Result<(), Failure> {
        let copy = self.own.path().join("update.exe");
        std::fs::copy(std::env::current_exe()?, &copy)?;
        let mut watcher = Command::new(copy)
            .arg(HAND_OVER)
            .arg(&self.place)
            // Not from the app's folder, which is to change.
            .current_dir(self.own.path())
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .spawn()?;
        let mut said = String::new();
        if let Some(says) = watcher.stdout.take() {
            BufReader::new(says).read_line(&mut said)?;
        }
        if said.trim_end() != STARTED {
            let _ = watcher.wait();
            return Err(Failure::Failed);
        }
        drop(self.held);
        // They run from there; clear_leftovers deletes it.
        self.own.keep();
        // Its input stays open until this process ends: that tells it so.
        std::mem::forget(watcher);
        Ok(())
    }
}

/// What the program that `install` started does, with the argument after
/// HAND_OVER: the app's folder. The installer is the one beside this copy.
pub fn hand_over(mut args: impl Iterator<Item = OsString>) {
    let installer = std::env::current_exe().map(|copy| copy.with_file_name(release::WINDOWS_FILE));
    if let (Ok(installer), Some(place)) = (installer, args.next()) {
        let place = PathBuf::from(place);
        see_through(
            run_over(&installer, &place),
            Duration::from_millis(500),
            &mut std::io::stdout(),
            &mut std::io::stdin(),
            || {
                let app = place.join(release::WINDOWS_PROGRAM);
                let _ = Command::new(app).current_dir(&place).spawn();
            },
        );
    }
}

/// What came of an installer.
#[derive(Debug)]
enum Seen {
    /// Why it did not go on; the old app does.
    DidNotStart(#[allow(dead_code)] String),
    Installed,
    /// It failed after the old app had been told to quit, which is open again.
    WentBack,
}

/// Runs the installer. Says STARTED once it has gone on for `settles` or has
/// succeeded, and nothing when it cannot; `old` ends when the old app has. An
/// installer that then fails has opened nothing: `open` is for the old app.
fn see_through(
    mut installer: Command,
    settles: Duration,
    says: &mut impl Write,
    old: &mut impl Read,
    open: impl FnOnce(),
) -> Seen {
    let mut installer = match installer.spawn() {
        Ok(installer) => installer,
        Err(error) => return Seen::DidNotStart(error.to_string()),
    };
    // One that cannot run ends at once.
    let begun = Instant::now();
    while begun.elapsed() < settles {
        match installer.try_wait() {
            Ok(None) => std::thread::sleep(Duration::from_millis(20)),
            Ok(Some(ended)) if ended.success() => break,
            Ok(Some(ended)) => {
                let after = begun.elapsed();
                return Seen::DidNotStart(format!("{ended} after {after:?}"));
            }
            Err(error) => return Seen::DidNotStart(error.to_string()),
        }
    }
    let _ = writeln!(says, "{STARTED}").and_then(|()| says.flush());
    if installer.wait().is_ok_and(|ended| ended.success()) {
        return Seen::Installed;
    }
    // A second app would hand over to the one that is about to quit.
    let _ = old.read_to_end(&mut Vec::new());
    open();
    Seen::WentBack
}

pub fn clear_leftovers(app: &App) -> bool {
    disk::clear(&app.scratch)
}

#[cfg(test)]
#[path = "windows_tests.rs"]
mod tests;
