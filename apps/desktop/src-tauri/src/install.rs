//! Moving the Mac app from its disk image to /Applications in one click.
//! Opened straight from the disk image, the app runs from /Volumes/... or
//! from the read-only copy macOS translocates a quarantined app to; either is
//! gone once the disk image is ejected. The app copies itself to
//! /Applications, quits, and a small shell opens the copy and ejects the disk
//! image once this process has exited (the single-instance plugin would
//! otherwise hand the new copy straight back to this one).

use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};

/// The .app bundle the current executable belongs to.
pub fn current_bundle() -> Option<PathBuf> {
    let exe = std::env::current_exe().ok()?;
    exe.ancestors()
        .find(|path| path.extension().is_some_and(|ext| ext == "app"))
        .map(Path::to_path_buf)
}

/// Whether `bundle` runs from a disk image or a translocated copy of one.
pub fn on_disk_image(bundle: &Path) -> bool {
    let text = bundle.to_string_lossy();
    text.starts_with("/Volumes/") || text.contains("/AppTranslocation/")
}

/// The /Volumes/<name> mount point of a path under /Volumes.
fn volume_of(path: &Path) -> Option<PathBuf> {
    let mut parts = path.strip_prefix("/Volumes").ok()?.components();
    Some(Path::new("/Volumes").join(parts.next()?))
}

/// The mounted disk image this app came from: the volume it runs from, or,
/// for a translocated copy, a volume holding the same app beside an
/// Applications link, as the Remote Arc disk image does.
fn disk_image_volume(bundle: &Path) -> Option<PathBuf> {
    if let Some(volume) = volume_of(bundle) {
        return Some(volume);
    }
    let name = bundle.file_name()?;
    std::fs::read_dir("/Volumes")
        .ok()?
        .filter_map(Result::ok)
        .map(|entry| entry.path())
        .find(|volume| {
            volume.join(name).is_dir()
                && volume
                    .join("Applications")
                    .symlink_metadata()
                    .is_ok_and(|meta| meta.file_type().is_symlink())
        })
}

fn run(program: &str, args: &[&Path]) -> Result<(), String> {
    let status = Command::new(program)
        .args(args)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status()
        .map_err(|error| error.to_string())?;
    status
        .success()
        .then_some(())
        .ok_or_else(|| "COPY_FAILED".to_string())
}

/// Copies `bundle` to /Applications, replacing an older copy, and returns
/// the new path. "APPLICATIONS_NOT_WRITABLE" when this user may not write
/// there.
pub fn copy_to_applications(bundle: &Path) -> Result<PathBuf, String> {
    let name = bundle.file_name().ok_or("NOT_A_BUNDLE")?;
    let applications = Path::new("/Applications");
    let target = applications.join(name);
    let partial = applications.join(format!(".{}.moving", name.to_string_lossy()));
    let not_writable = |error: std::io::Error| {
        if error.kind() == std::io::ErrorKind::PermissionDenied {
            "APPLICATIONS_NOT_WRITABLE".to_string()
        } else {
            error.to_string()
        }
    };
    if !writable(applications) {
        return Err("APPLICATIONS_NOT_WRITABLE".into());
    }
    if partial.exists() {
        std::fs::remove_dir_all(&partial).map_err(not_writable)?;
    }
    // ditto keeps the signature, the stapled ticket and the bundle's links.
    if let Err(error) = run("/usr/bin/ditto", &[bundle, &partial]) {
        let _ = std::fs::remove_dir_all(&partial);
        return Err(error);
    }
    // The person chose to install it here, as a Finder drag would: without
    // the quarantine flag, macOS opens the copy in place instead of
    // translocating it again. The app is notarized and already approved.
    let _ = Command::new("/usr/bin/xattr")
        .args(["-d", "-r", "com.apple.quarantine"])
        .arg(&partial)
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status();
    // An older copy is set aside, the new one takes its name, and then the
    // older one is deleted, as an installer replaces an app. It cannot go to
    // the Trash: macOS refuses an app without Full Disk Access there.
    let replaced = applications.join(format!(".{}.replaced", name.to_string_lossy()));
    if target.exists() {
        if replaced.exists() {
            std::fs::remove_dir_all(&replaced).map_err(not_writable)?;
        }
        std::fs::rename(&target, &replaced).map_err(not_writable)?;
    }
    if let Err(error) = std::fs::rename(&partial, &target) {
        if replaced.exists() {
            let _ = std::fs::rename(&replaced, &target);
        }
        return Err(not_writable(error));
    }
    if replaced.exists() {
        let _ = std::fs::remove_dir_all(&replaced);
    }
    Ok(target)
}

/// Whether this user may create files in `dir`.
fn writable(dir: &Path) -> bool {
    let probe = dir.join(format!(".remote-arc-write-{}", std::process::id()));
    let ok = std::fs::File::create(&probe).is_ok();
    let _ = std::fs::remove_file(&probe);
    ok
}

/// Once this process has exited, opens `target` and ejects the disk image.
pub fn relaunch_after_exit(target: &Path, bundle: &Path) -> Result<(), String> {
    let volume = disk_image_volume(bundle).unwrap_or_default();
    Command::new("/bin/sh")
        .arg("-c")
        .arg(
            r#"while kill -0 "$1" 2>/dev/null; do sleep 0.2; done
/usr/bin/open "$2"
if [ -n "$3" ]; then sleep 1; /usr/bin/hdiutil detach "$3" -quiet || true; fi"#,
        )
        .arg("remote-arc-move")
        .arg(std::process::id().to_string())
        .arg(target)
        .arg(volume)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .map(|_| ())
        .map_err(|error| error.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn knows_a_disk_image_and_a_translocated_copy() {
        assert!(on_disk_image(Path::new(
            "/Volumes/Remote Arc/Remote Arc.app"
        )));
        assert!(on_disk_image(Path::new(
            "/private/var/folders/xy/T/AppTranslocation/0A1B/d/Remote Arc.app"
        )));
        assert!(!on_disk_image(Path::new("/Applications/Remote Arc.app")));
    }

    #[test]
    fn finds_the_volume_of_a_path_under_volumes() {
        assert_eq!(
            volume_of(Path::new("/Volumes/Remote Arc/Remote Arc.app")),
            Some(PathBuf::from("/Volumes/Remote Arc"))
        );
        assert_eq!(volume_of(Path::new("/Applications/Remote Arc.app")), None);
        assert_eq!(volume_of(Path::new("/Volumes")), None);
    }
}
