//! What an app writes down before it quits for an update, so that the one that
//! starts next knows whether the update came to anything. Whatever happened to
//! it in between, an app that is still older than the note was not updated.

use crate::App;
use std::path::PathBuf;

pub struct Note(PathBuf);

impl Note {
    pub fn of(app: &App) -> Note {
        Note(app.scratch.join("installing"))
    }

    /// An update does not fail for want of a note.
    pub fn write(&self, version: &str) {
        let _ = std::fs::write(&self.0, version);
    }

    pub fn take(&self) -> Option<String> {
        let version = std::fs::read_to_string(&self.0).ok();
        let _ = std::fs::remove_file(&self.0);
        version
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::{clear_leftovers, last_one_failed};

    #[test]
    fn the_next_start_knows_once_whether_the_update_came_to_anything() {
        let dir = tempfile::tempdir().unwrap();
        let app = |version: &str| App {
            version: version.into(),
            place: dir.path().join("Remote Arc.app"),
            scratch: dir.path().into(),
        };
        assert!(!last_one_failed(&app("0.9.9")), "there was none");
        for (running, failed) in [
            ("0.9.9", true),
            ("2.0.0", false),
            ("2.0.1", false),
            ("2.0.0-rc.1", true),
        ] {
            Note::of(&app(running)).write("2.0.0");
            assert!(clear_leftovers(&app(running)));
            assert_eq!(last_one_failed(&app(running)), failed, "{running}");
            assert!(!last_one_failed(&app(running)), "{running}: a second time");
        }
        Note::of(&app("0.9.9")).write("not a version");
        assert!(!last_one_failed(&app("0.9.9")));
    }
}
