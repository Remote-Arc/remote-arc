//! Seeing to it that the new app opens, and going back when it does not.
//!
//! On macOS the old app cannot do that: it has to quit first, or the new one
//! hands over to it. So before the two change places the old app starts its
//! own program once more, which waits for it to quit, opens the new app and
//! stays until that has taken over. It is our signed program, and not a shell,
//! because macOS lets an app be changed by programs of the same signer.

use crate::swap::swap;
use std::io;
use std::path::{Path, PathBuf};
use std::time::{Duration, Instant};

/// Where an app is, and the hidden folder beside it that an update uses. That
/// is on the same disk, so that a rename is all that it takes.
#[derive(Clone, Debug)]
pub struct Places {
    pub app: PathBuf,
    pub folder: PathBuf,
    /// The next app while it is made ready, or one that did not open.
    pub fresh: PathBuf,
    /// The old app until the new one has opened.
    pub aside: PathBuf,
    /// The folder once all of it is only to be deleted.
    pub waste: PathBuf,
}

impl Places {
    pub fn beside(app: &Path) -> Option<Places> {
        let name = app.file_name()?.to_str()?;
        let folder = app.with_file_name(format!(".{name}.update"));
        Some(Places {
            app: app.into(),
            fresh: folder.join("New.app"),
            aside: folder.join("Old.app"),
            waste: app.with_file_name(format!(".{name}.updated")),
            folder,
        })
    }

    /// Deletes what an update left. Taking the old app away in one step tells
    /// the program that waits beside it that the new one has opened well.
    pub fn clear(&self) -> io::Result<()> {
        delete(&self.waste)?;
        match std::fs::rename(&self.folder, &self.waste) {
            Err(error) if error.kind() != io::ErrorKind::NotFound => Err(error),
            _ => delete(&self.waste),
        }
    }

    fn waiting(&self) -> bool {
        self.aside.symlink_metadata().is_ok()
    }
}

pub fn delete(dir: &Path) -> io::Result<()> {
    match std::fs::remove_dir_all(dir) {
        Err(error) if error.kind() != io::ErrorKind::NotFound => Err(error),
        _ => Ok(()),
    }
}

/// What the system does with an app.
pub trait System {
    /// Whether macOS would open it.
    fn open(&self, app: &Path) -> bool;
    /// Whether its program runs now.
    fn runs(&self, app: &Path) -> bool;
}

pub struct Patience {
    /// How long an app may take until its program runs.
    pub appears: Duration,
    /// How long it has to run until it has opened well, unless it says so.
    pub settles: Duration,
    pub look_every: Duration,
}

impl Patience {
    pub fn usual() -> Patience {
        Patience {
            appears: Duration::from_secs(60),
            settles: Duration::from_secs(15),
            look_every: Duration::from_millis(250),
        }
    }
}

/// Opens the app that has just taken its place. When it does not open, or ends
/// before it has opened well, the old one goes back and is opened. Answers
/// whether the new one stayed.
pub fn hand_over(places: &Places, system: &impl System, patience: &Patience) -> bool {
    if system.open(&places.app) && opened_well(places, system, patience) {
        let _ = places.clear();
        return true;
    }
    let _ = delete(&places.fresh);
    if swap(&places.app, &places.aside, &places.fresh).is_ok() {
        let _ = places.clear();
    }
    system.open(&places.app);
    false
}

fn opened_well(places: &Places, system: &impl System, patience: &Patience) -> bool {
    let begun = Instant::now();
    let mut seen: Option<Instant> = None;
    loop {
        // It clears up once its window is there (Places::clear).
        if !places.waiting() {
            return true;
        }
        match (system.runs(&places.app), seen) {
            (true, None) => seen = Some(Instant::now()),
            (true, Some(since)) if since.elapsed() >= patience.settles => return true,
            (false, Some(_)) => {
                // It may have cleared up and quit since the look above. One
                // that somebody quits before its window is there counts as one
                // that did not open: the old one is opened again.
                return !places.waiting();
            }
            (false, None) if begun.elapsed() >= patience.appears => return false,
            _ => {}
        }
        std::thread::sleep(patience.look_every);
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::cell::RefCell;
    use std::fs;

    /// What a test waits for in earnest is short; what must not end it, long.
    const SHORT: Duration = Duration::from_millis(50);
    const LONG: Duration = Duration::from_secs(60);

    fn patience(appears: Duration, settles: Duration) -> Patience {
        Patience {
            appears,
            settles,
            look_every: Duration::from_millis(5),
        }
    }

    /// A system on which an app runs, once it is opened, as `runs` says at each
    /// look.
    struct Pretend<F: FnMut(usize) -> bool> {
        opens: bool,
        opened: RefCell<Vec<String>>,
        looks: RefCell<(usize, F)>,
    }

    impl<F: FnMut(usize) -> bool> System for Pretend<F> {
        fn open(&self, app: &Path) -> bool {
            self.opened.borrow_mut().push(says(app));
            self.opens
        }
        fn runs(&self, _: &Path) -> bool {
            let mut looks = self.looks.borrow_mut();
            looks.0 += 1;
            let look = looks.0;
            (looks.1)(look)
        }
    }

    fn pretend<F: FnMut(usize) -> bool>(opens: bool, runs: F) -> Pretend<F> {
        Pretend {
            opens,
            opened: RefCell::default(),
            looks: RefCell::new((0, runs)),
        }
    }

    fn says(app: &Path) -> String {
        fs::read_to_string(app.join("version")).unwrap_or_default()
    }

    /// Two apps that have just changed places.
    fn swapped() -> (tempfile::TempDir, Places) {
        let dir = tempfile::tempdir().unwrap();
        let places = Places::beside(&dir.path().join("Remote Arc.app")).unwrap();
        for (app, version) in [(&places.app, "new"), (&places.aside, "old")] {
            fs::create_dir_all(app).unwrap();
            fs::write(app.join("version"), version).unwrap();
        }
        (dir, places)
    }

    fn left(dir: &tempfile::TempDir) -> Vec<String> {
        let mut names: Vec<_> = fs::read_dir(dir.path())
            .unwrap()
            .map(|entry| entry.unwrap().file_name().into_string().unwrap())
            .collect();
        names.sort();
        names
    }

    #[test]
    fn the_old_app_goes_once_the_new_one_has_run_for_a_while() {
        let (dir, places) = swapped();
        let system = pretend(true, |look| look > 3);
        assert!(hand_over(&places, &system, &patience(LONG, SHORT)));
        assert_eq!(*system.opened.borrow(), ["new"]);
        assert_eq!(
            (says(&places.app), left(&dir)),
            ("new".into(), vec!["Remote Arc.app".into()])
        );
    }

    #[test]
    fn a_new_app_that_says_it_has_opened_may_quit_at_once() {
        let (dir, places) = swapped();
        let new = places.clone();
        let system = pretend(true, move |look| {
            if look == 3 {
                new.clear().unwrap();
            }
            look < 3
        });
        assert!(hand_over(&places, &system, &patience(LONG, LONG)));
        assert_eq!(*system.opened.borrow(), ["new"]);
        assert_eq!(
            (says(&places.app), left(&dir)),
            ("new".into(), vec!["Remote Arc.app".into()])
        );
    }

    #[test]
    fn goes_back_when_the_new_app_does_not_open() {
        let never: fn(usize) -> bool = |_| false;
        let ends: fn(usize) -> bool = |look| look < 4;
        for (what, opens, runs, patience) in [
            ("macOS refuses it", false, never, patience(LONG, LONG)),
            ("it never runs", true, never, patience(SHORT, LONG)),
            ("it ends at once", true, ends, patience(LONG, LONG)),
        ] {
            let (dir, places) = swapped();
            // Something of an earlier update is in the way.
            fs::create_dir(&places.fresh).unwrap();
            let system = pretend(opens, runs);
            assert!(!hand_over(&places, &system, &patience), "{what}");
            assert_eq!(*system.opened.borrow(), ["new", "old"], "{what}");
            assert_eq!(
                (says(&places.app), left(&dir)),
                ("old".into(), vec!["Remote Arc.app".into()]),
                "{what}"
            );
        }
    }

    #[test]
    fn clears_what_an_update_left_and_nothing_else() {
        let (dir, places) = swapped();
        for name in [&places.fresh, &places.waste] {
            fs::create_dir(name).unwrap();
            fs::write(name.join("version"), "x").unwrap();
        }
        let theirs = [".Remote Arc.app.moving", ".Other.app.update", "Other.app"];
        for name in theirs {
            fs::create_dir(dir.path().join(name)).unwrap();
        }
        places.clear().unwrap();
        places.clear().unwrap();
        let mut kept: Vec<String> = theirs.map(String::from).to_vec();
        kept.push("Remote Arc.app".into());
        kept.sort();
        assert_eq!((says(&places.app), left(&dir)), ("new".into(), kept));
    }
}
