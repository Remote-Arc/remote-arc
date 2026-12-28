//! The desktop app's own update, for macOS and Windows: gets the installer of
//! the release that the window names, checks that it is ours, makes it ready
//! beside the app, and puts it in the app's place. The old app stays, and
//! opens, until the new one has taken over.
//!
//! The window gives a version and nothing else. Where the files come from, what
//! they are called and what they are checked against is decided here.

mod cancel;
mod disk;
mod fetch;
#[cfg_attr(not(target_os = "macos"), allow(dead_code))]
mod handover;
#[cfg(unix)]
#[cfg_attr(not(target_os = "macos"), allow(dead_code))]
mod mac;
mod note;
mod release;
mod swap;
mod updates;
#[cfg_attr(not(windows), allow(dead_code))]
mod windows;

#[cfg(test)]
mod failures_tests;

use note::Note;
use serde::Serialize;
use std::path::PathBuf;

pub use cancel::Cancel;
pub use disk::writable;
pub use swap::swap;
pub use updates::Updates;

/// Why an update did not go on. The window shows its words for each code
/// (src/lib/bridge.ts); nothing else about it leaves this crate.
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Failure {
    /// Neither the release mirror nor GitHub could be reached.
    Offline,
    /// The release has no published checksum for this system's installer.
    ChecksumMissing,
    /// What was downloaded is not the release that Remote Arc published.
    CheckFailed,
    DiskFull,
    /// This user may not write where the app is.
    NotWritable,
    Cancelled,
    Failed,
}

impl Failure {
    pub fn code(self) -> &'static str {
        match self {
            Failure::Offline => "UPDATE_OFFLINE",
            Failure::ChecksumMissing => "UPDATE_CHECKSUM_MISSING",
            Failure::CheckFailed => "UPDATE_CHECK_FAILED",
            Failure::DiskFull => "UPDATE_DISK_FULL",
            Failure::NotWritable => "UPDATE_NOT_WRITABLE",
            Failure::Cancelled => "UPDATE_CANCELLED",
            Failure::Failed => "UPDATE_FAILED",
        }
    }
}

impl From<Failure> for String {
    fn from(failure: Failure) -> String {
        failure.code().to_string()
    }
}

impl From<std::io::Error> for Failure {
    fn from(error: std::io::Error) -> Failure {
        use std::io::ErrorKind::*;
        match error.kind() {
            StorageFull | QuotaExceeded => Failure::DiskFull,
            PermissionDenied | ReadOnlyFilesystem => Failure::NotWritable,
            _ => Failure::Failed,
        }
    }
}

/// What an update is doing now.
#[derive(Clone, Copy, Debug, Eq, PartialEq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Phase {
    Downloading,
    Checking,
    Preparing,
}

/// How far an update is. `total` is 0 while the size is not known.
#[derive(Clone, Copy, Debug, Eq, PartialEq, Serialize)]
pub struct Progress {
    pub phase: Phase,
    pub received: u64,
    pub total: u64,
}

impl Progress {
    fn at(phase: Phase) -> Progress {
        Progress {
            phase,
            received: 0,
            total: 0,
        }
    }
}

/// Hears how far an update is.
pub type Tell<'a> = &'a dyn Fn(Progress);

/// The app that is to be updated.
#[derive(Clone, Debug)]
pub struct App {
    pub version: String,
    /// The bundle on macOS, the folder it is installed in on Windows.
    pub place: PathBuf,
    /// A folder for this crate alone, in the app's caches.
    pub scratch: PathBuf,
}

/// The first argument when this program is started not as the app but to see
/// the next one in.
const HAND_OVER: &str = "--remote-arc-hand-over";

/// A release that is checked and ready to take the app's place. What it keeps
/// on the disk goes with it when it is dropped.
pub struct Ready {
    version: String,
    note: Note,
    #[cfg(target_os = "macos")]
    system: mac::Ready,
    #[cfg(windows)]
    system: windows::Ready,
}

impl Ready {
    /// Puts the release in the app's place, and opens it once this process has
    /// ended: the app has to quit now. After a failure it is as it was.
    pub fn install(self) -> Result<(), Failure> {
        self.note.write(&self.version);
        #[cfg(any(target_os = "macos", windows))]
        let installed = self.system.install(&self.version);
        #[cfg(not(any(target_os = "macos", windows)))]
        let installed = Err(Failure::Failed);
        if installed.is_err() {
            self.note.take();
        }
        installed
    }
}

/// Gets `version`, checks it and makes it ready beside `app`, which goes on.
pub fn prepare(app: &App, version: &str, cancel: &Cancel, tell: Tell) -> Result<Ready, Failure> {
    if !release::newer(version, &app.version) {
        return Err(Failure::Failed);
    }
    let from = fetch::Places::published();
    #[cfg(target_os = "macos")]
    let system = mac::prepare(&from, app, version, cancel, tell)?;
    #[cfg(windows)]
    let system = windows::prepare(&from, app, version, cancel, tell)?;
    #[cfg(not(any(target_os = "macos", windows)))]
    {
        let _ = (from, cancel, tell);
        Err(Failure::Failed)
    }
    #[cfg(any(target_os = "macos", windows))]
    Ok(Ready {
        version: version.to_string(),
        note: Note::of(app),
        system,
    })
}

/// Deletes what earlier updates left: the app before this one, and what an
/// update that was cut off had made. For once this app's window is there: on
/// macOS it tells the program that waits beside the app that this one has
/// opened well. Answers whether nothing is left.
pub fn clear_leftovers(app: &App) -> bool {
    #[cfg(target_os = "macos")]
    return mac::clear_leftovers(app);
    #[cfg(windows)]
    return windows::clear_leftovers(app);
    #[cfg(not(any(target_os = "macos", windows)))]
    disk::clear(&app.scratch)
}

/// For the first thing that the program does. True when it was not started as
/// the app but to see the next one in, and has done so: it ends then. `app` is
/// the app that it is, on macOS, and is asked at once: the two change places
/// soon after. It is not among the arguments, which anybody could give.
pub fn hands_over(app: impl FnOnce() -> Option<PathBuf>) -> bool {
    let mut args = std::env::args_os().skip(1);
    if args.next().is_none_or(|first| first != HAND_OVER) {
        return false;
    }
    #[cfg(target_os = "macos")]
    if let Some(app) = app() {
        mac::hand_over(&app, args);
    }
    #[cfg(not(target_os = "macos"))]
    drop(app);
    #[cfg(windows)]
    windows::hand_over(args);
    true
}

/// Whether the last update did not take this app's place, although the app had
/// quit for it. For once, when the app starts: it is forgotten then.
pub fn last_one_failed(app: &App) -> bool {
    Note::of(app)
        .take()
        .is_some_and(|version| release::newer(&version, &app.version))
}
