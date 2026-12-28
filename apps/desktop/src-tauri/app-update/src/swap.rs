//! Putting an app in the place of another, as an installer does.

use std::io;
use std::path::Path;

/// Puts `fresh` where `target` is, and what was there at `aside`. When it
/// fails, `target` is what it was. All three must be on one disk.
pub fn swap(target: &Path, fresh: &Path, aside: &Path) -> io::Result<()> {
    let replaces = target.symlink_metadata().is_ok();
    if replaces {
        std::fs::rename(target, aside)?;
    }
    if let Err(error) = std::fs::rename(fresh, target) {
        if replaces {
            let _ = std::fs::rename(aside, target);
        }
        return Err(error);
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::fs;
    use std::path::PathBuf;

    fn app(dir: &Path, name: &str, says: &str) -> PathBuf {
        let app = dir.join(name);
        fs::create_dir_all(app.join("Contents")).unwrap();
        fs::write(app.join("Contents/version"), says).unwrap();
        app
    }

    fn says(app: &Path) -> String {
        fs::read_to_string(app.join("Contents/version")).unwrap_or_default()
    }

    #[test]
    fn the_new_one_takes_the_place_and_the_old_one_is_kept() {
        let dir = tempfile::tempdir().unwrap();
        let (target, fresh) = (
            app(dir.path(), "R.app", "old"),
            app(dir.path(), "new", "new"),
        );
        let aside = dir.path().join("aside");
        swap(&target, &fresh, &aside).unwrap();
        assert_eq!((says(&target), says(&aside)), ("new".into(), "old".into()));
        assert!(!fresh.exists());
    }

    #[test]
    fn a_place_that_was_empty_is_filled() {
        let dir = tempfile::tempdir().unwrap();
        let fresh = app(dir.path(), "new", "new");
        let (target, aside) = (dir.path().join("R.app"), dir.path().join("aside"));
        swap(&target, &fresh, &aside).unwrap();
        assert_eq!(says(&target), "new");
        assert!(!aside.exists());
    }

    #[test]
    fn a_swap_that_fails_half_way_is_undone() {
        let dir = tempfile::tempdir().unwrap();
        let target = app(dir.path(), "R.app", "old");
        let aside = dir.path().join("aside");
        // The old one is set aside, and then there is nothing to put there.
        assert!(swap(&target, &dir.path().join("gone"), &aside).is_err());
        assert_eq!(says(&target), "old");
        assert!(!aside.exists());
    }

    #[test]
    fn a_swap_that_cannot_begin_changes_nothing() {
        let dir = tempfile::tempdir().unwrap();
        let (target, fresh) = (
            app(dir.path(), "R.app", "old"),
            app(dir.path(), "new", "new"),
        );
        assert!(swap(&target, &fresh, &dir.path().join("no folder/aside")).is_err());
        assert_eq!((says(&target), says(&fresh)), ("old".into(), "new".into()));
    }
}
