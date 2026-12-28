//! macOS: the app in the published disk image is copied beside this one,
//! checked there and swapped for it. Only macOS has these programs, so the
//! real run is desktop-upgrade.yml's (examples/update.rs).

use crate::disk::{self, Own};
use crate::handover::{self, Patience, Places, System};
use crate::{fetch, release, swap, App, Cancel, Failure, Phase, Progress, Tell, HAND_OVER};
use std::ffi::OsString;
use std::os::unix::process::{parent_id, CommandExt};
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::time::{Duration, Instant};

const IDENTIFIER: &str = "app.remotearc.desktop";
/// Developer ID of the same team, whatever the certificate is; as for the
/// Agent (apps/agent/internal/macapp/fetch.go).
const REQUIREMENT: &str = "=anchor apple generic and identifier \"app.remotearc.desktop\" \
    and certificate leaf[subject.OU] = \"U94L2UMT25\"";
/// No step on a Mac takes this long.
const LONGEST_STEP: Duration = Duration::from_secs(5 * 60);

pub struct Ready {
    places: Places,
    /// The folder beside the app, with the next one in it, checked.
    folder: Own,
}

pub fn prepare(
    from: &fetch::Places,
    app: &App,
    version: &str,
    cancel: &Cancel,
    tell: Tell,
) -> Result<Ready, Failure> {
    let places = places(app)?;
    let own = Own::new_in(&app.scratch)?;
    let image = own.path().join(release::MAC_FILE);
    from.download(version, release::MAC_FILE, &image, cancel, tell)?;

    tell(Progress::at(Phase::Preparing));
    let volume = own.path().join("volume");
    std::fs::create_dir(&volume)?;
    let mounted = Mounted::attach(&image, volume, cancel)?;
    let next = find(&mounted.0, cancel)?;
    let beside = places.app.parent().ok_or(Failure::Failed)?;
    disk::room_for(beside, disk::size_of(&next)?)?;
    places.clear()?;
    let folder = Own::at(places.folder.clone())?;
    // ditto keeps the signature, the stapled ticket and the bundle's links.
    run(
        Command::new("/usr/bin/ditto").args([&next, &places.fresh]),
        cancel,
    )
    .map_err(|failure| match (failure, disk::room_for(beside, 0)) {
        (Failure::Failed, Err(full)) => full,
        _ => failure,
    })?;
    drop(mounted);

    // The copy is checked and not the disk image: it is what will run.
    tell(Progress::at(Phase::Checking));
    check(&places.fresh, version, cancel)?;
    cancel.check()?;
    Ok(Ready { places, folder })
}

fn places(app: &App) -> Result<Places, Failure> {
    let places = Places::beside(&app.place).ok_or(Failure::Failed)?;
    // macOS runs an app that was never moved from a read-only copy.
    if app.place.to_string_lossy().contains("/AppTranslocation/") {
        return Err(Failure::NotWritable);
    }
    let beside = app.place.parent().ok_or(Failure::Failed)?;
    if !disk::writable(beside) || !disk::may_change(&app.place) {
        return Err(Failure::NotWritable);
    }
    Ok(places)
}

/// Fails unless `app` is `version` of Remote Arc, whole, signed by us and
/// notarised.
fn check(app: &Path, version: &str, cancel: &Cancel) -> Result<(), Failure> {
    let wrong = |failure| match failure {
        Failure::Cancelled => Failure::Cancelled,
        _ => Failure::CheckFailed,
    };
    run(
        Command::new("/usr/bin/codesign")
            .args(["--verify", "--deep", "--strict", "-R", REQUIREMENT])
            .arg(app),
        cancel,
    )
    .map_err(wrong)?;
    run(
        Command::new("/usr/sbin/spctl")
            .args(["--assess", "--type", "execute"])
            .arg(app),
        cancel,
    )
    .map_err(wrong)?;
    if property(app, "CFBundleIdentifier", cancel)? != IDENTIFIER
        || property(app, "CFBundleShortVersionString", cancel)? != version
    {
        return Err(Failure::CheckFailed);
    }
    Ok(())
}

/// The one app with our identifier in `volume`, whatever it is called.
fn find(volume: &Path, cancel: &Cancel) -> Result<PathBuf, Failure> {
    let mut found = None;
    for entry in std::fs::read_dir(volume)? {
        let entry = entry?;
        let path = entry.path();
        // Not what a link leads to, such as Applications.
        if !entry.file_type()?.is_dir() || path.extension().is_none_or(|kind| kind != "app") {
            continue;
        }
        if property(&path, "CFBundleIdentifier", cancel).is_ok_and(|id| id == IDENTIFIER)
            && found.replace(path).is_some()
        {
            return Err(Failure::CheckFailed);
        }
    }
    found.ok_or(Failure::CheckFailed)
}

/// What the app's Info.plist has for `key`.
fn property(app: &Path, key: &str, cancel: &Cancel) -> Result<String, Failure> {
    let said = run(
        Command::new("/usr/libexec/PlistBuddy")
            .args(["-c", &format!("Print :{key}")])
            .arg(app.join("Contents/Info.plist")),
        cancel,
    )
    .map_err(|failure| match failure {
        Failure::Cancelled => failure,
        _ => Failure::CheckFailed,
    })?;
    Ok(said.trim_end().to_string())
}

/// A disk image that is mounted, out of sight, until this is dropped.
struct Mounted(PathBuf);

impl Mounted {
    fn attach(image: &Path, volume: PathBuf, cancel: &Cancel) -> Result<Mounted, Failure> {
        // First, so that one that is attached half way is detached as well.
        let mounted = Mounted(volume);
        // To its end, for one that is stopped may still attach.
        run(
            Command::new("/usr/bin/hdiutil")
                .args([
                    "attach",
                    "-quiet",
                    "-nobrowse",
                    "-noautoopen",
                    "-readonly",
                    "-mountpoint",
                ])
                .args([&mounted.0, image]),
            &Cancel::default(),
        )?;
        cancel.check()?;
        Ok(mounted)
    }
}

impl Drop for Mounted {
    fn drop(&mut self) {
        let _ = Command::new("/usr/bin/hdiutil")
            .args(["detach", "-quiet", "-force"])
            .arg(&self.0)
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status();
    }
}

/// Runs a program to its end, unless it is cancelled, and answers with what
/// it printed.
fn run(command: &mut Command, cancel: &Cancel) -> Result<String, Failure> {
    cancel.check()?;
    let mut child = command
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()?;
    let begun = Instant::now();
    while child.try_wait()?.is_none() {
        let stop = if begun.elapsed() > LONGEST_STEP {
            Err(Failure::Failed)
        } else {
            cancel.check()
        };
        if let Err(failure) = stop {
            let _ = child.kill();
            let _ = child.wait();
            return Err(failure);
        }
        std::thread::sleep(Duration::from_millis(20));
    }
    // None of them prints more than a pipe holds before it ends.
    let output = child.wait_with_output()?;
    if !output.status.success() {
        return Err(Failure::Failed);
    }
    Ok(String::from_utf8_lossy(&output.stdout).into_owned())
}

impl Ready {
    pub fn install(self, version: &str) -> Result<(), Failure> {
        let Ready { places, folder } = self;
        // It was checked a while ago, perhaps.
        check(&places.fresh, version, &Cancel::default())?;
        // Before the two change places, while this program is still where it
        // was started from.
        let mut waits = start_hand_over()?;
        if let Err(error) = swap(&places.app, &places.fresh, &places.aside) {
            let _ = waits.kill();
            let _ = waits.wait();
            if places.aside.exists() {
                // Not even the old app could go back: it is in there.
                folder.keep();
            }
            return Err(error.into());
        }
        folder.keep();
        Ok(())
    }
}

fn start_hand_over() -> std::io::Result<Child> {
    Command::new(std::env::current_exe()?)
        .arg(HAND_OVER)
        .arg(std::process::id().to_string())
        .current_dir("/")
        // Of its own group, so that it is not ended with the app.
        .process_group(0)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
}

/// What the program that start_hand_over started does, with the argument after
/// HAND_OVER. `app` is where it was started from.
pub fn hand_over(app: &Path, mut args: impl Iterator<Item = OsString>) {
    let parent = args.next().and_then(|id| id.to_str()?.parse::<u32>().ok());
    let places = Places::beside(app);
    if let (Some(parent), Some(places)) = (parent, places) {
        while parent_id() == parent {
            std::thread::sleep(Duration::from_millis(100));
        }
        // Unless the app ended before the two had changed places.
        if places.aside.is_dir() {
            handover::hand_over(&places, &Mac, &Patience::usual());
        }
    }
}

struct Mac;

impl System for Mac {
    fn open(&self, app: &Path) -> bool {
        // A new one, even while macOS still counts the one that has just quit.
        Command::new("/usr/bin/open")
            .arg("-n")
            .arg(app)
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status()
            .is_ok_and(|status| status.success())
    }

    fn runs(&self, app: &Path) -> bool {
        // As macOS says it, without links on the way.
        let app = app.canonicalize().unwrap_or_else(|_| app.into());
        let programs = app.join("Contents/MacOS");
        running_programs()
            .iter()
            .any(|path| path.starts_with(&programs))
    }
}

/// Where the programs that run now are; those that this user may see.
#[cfg(target_os = "macos")]
fn running_programs() -> Vec<PathBuf> {
    use std::os::unix::ffi::OsStrExt;
    // SAFETY: each call writes at most the size that it is given.
    unsafe {
        let room = libc::proc_listallpids(std::ptr::null_mut(), 0).max(0) as usize + 64;
        let mut ids = vec![0 as libc::pid_t; room];
        let size = (room * std::mem::size_of::<libc::pid_t>()) as libc::c_int;
        let found = libc::proc_listallpids(ids.as_mut_ptr().cast(), size).max(0) as usize;
        ids.truncate(found);
        let mut path = vec![0u8; libc::PROC_PIDPATHINFO_MAXSIZE as usize];
        ids.into_iter()
            .filter(|id| *id as u32 != std::process::id())
            .filter_map(|id| {
                let length = libc::proc_pidpath(id, path.as_mut_ptr().cast(), path.len() as u32);
                (length > 0)
                    .then(|| PathBuf::from(std::ffi::OsStr::from_bytes(&path[..length as usize])))
            })
            .collect()
    }
}

#[cfg(not(target_os = "macos"))]
fn running_programs() -> Vec<PathBuf> {
    Vec::new()
}

pub fn clear_leftovers(app: &App) -> bool {
    // An update that was cut off may have left its disk image attached.
    for folder in disk::left_in(&app.scratch) {
        let volume = folder.join("volume");
        if volume.is_dir() {
            drop(Mounted(volume));
        }
    }
    let beside = Places::beside(&app.place).is_none_or(|places| places.clear().is_ok());
    disk::clear(&app.scratch) && beside
}

#[cfg(all(test, target_os = "macos"))]
#[path = "mac_tests.rs"]
mod tests;
