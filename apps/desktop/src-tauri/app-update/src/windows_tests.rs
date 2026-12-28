use super::*;
use std::io::PipeWriter;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;

#[test]
fn the_installer_is_told_the_folder_last_and_without_quotes() {
    let told = arguments(Path::new(r"D:\My apps\Remote Arc"));
    assert_eq!(told, ["/P", "/UPDATE", "/R", r"/D=D:\My apps\Remote Arc"]);
}

/// An installer that ends with `code` at once, or once it is given a line.
fn installer(waits: bool, code: u8) -> Command {
    let (shell, option, wait) = if cfg!(windows) {
        ("cmd", "/c", "set /p x= & ")
    } else {
        ("sh", "-c", "read x; ")
    };
    let mut command = Command::new(shell);
    command.args([
        option,
        &format!("{}exit {code}", if waits { wait } else { "" }),
    ]);
    command
}

/// What see_through says. An installer that waits ends once that is said, and
/// not before, however slow this computer is.
struct Said {
    text: Vec<u8>,
    installer: PipeWriter,
}

impl Write for Said {
    fn write(&mut self, text: &[u8]) -> std::io::Result<usize> {
        self.text.extend_from_slice(text);
        Ok(text.len())
    }
    fn flush(&mut self) -> std::io::Result<()> {
        self.installer.write_all(b"\n")
    }
}

const LONG: Duration = Duration::from_secs(60);
const SHORT: Duration = Duration::from_millis(100);

/// What came of it and what it said; and whether the old app was opened, and
/// had ended by then.
fn sees_through(mut installer: Command, settles: Duration) -> (Seen, String, Option<bool>) {
    let (input, goes_on) = std::io::pipe().unwrap();
    installer.stdin(input);
    let mut said = Said {
        text: Vec::new(),
        installer: goes_on,
    };
    let (mut old, app) = std::io::pipe().unwrap();
    let quits = Arc::new(AtomicBool::new(false));
    let quit = quits.clone();
    let app = std::thread::spawn(move || {
        std::thread::sleep(Duration::from_millis(300));
        quit.store(true, Ordering::SeqCst);
        drop(app);
    });
    let mut opened = None;
    let seen = see_through(installer, settles, &mut said, &mut old, || {
        opened = Some(quits.load(Ordering::SeqCst));
    });
    app.join().unwrap();
    (seen, String::from_utf8(said.text).unwrap(), opened)
}

#[test]
fn an_installer_that_succeeds_opens_the_app_itself() {
    for (waits, settles) in [(true, SHORT), (false, LONG)] {
        let (seen, said, opened) = sees_through(installer(waits, 0), settles);
        assert!(matches!(seen, Seen::Installed), "{seen:?}");
        assert_eq!((said.as_str(), opened), ("started\n", None));
    }
}

#[test]
fn an_installer_that_fails_on_the_way_brings_the_old_app_back() {
    let (seen, said, opened) = sees_through(installer(true, 2), SHORT);
    assert!(matches!(seen, Seen::WentBack), "{seen:?}");
    assert_eq!((said.as_str(), opened), ("started\n", Some(true)));
}

#[test]
fn the_old_app_goes_on_when_the_installer_does_not_run() {
    for installer in [installer(false, 2), Command::new("no-such-installer")] {
        let (seen, said, opened) = sees_through(installer, LONG);
        assert!(matches!(seen, Seen::DidNotStart(_)), "{seen:?}");
        assert_eq!((said.as_str(), opened), ("", None));
    }
}

/// A release whose installer is this file.
#[cfg(windows)]
fn ready(place: &Path, content: &[u8]) -> Ready {
    let own = Own::new_in(&place.join("scratch")).unwrap();
    let installer = own.path().join(release::WINDOWS_FILE);
    std::fs::write(&installer, content).unwrap();
    Ready {
        place: place.into(),
        held: hold(&installer).unwrap(),
        own,
    }
}

#[cfg(windows)]
#[test]
fn nobody_changes_the_installer_between_the_check_and_the_start() {
    let dir = tempfile::tempdir().unwrap();
    let ready = ready(dir.path(), b"installer");
    let file = &ready.own.path().join(release::WINDOWS_FILE);
    assert!(File::options().write(true).open(file).is_err());
    assert!(std::fs::write(file, "another").is_err());
    assert!(std::fs::remove_file(file).is_err());
    assert!(std::fs::rename(file, file.with_extension("old")).is_err());
    assert!(std::fs::rename(ready.own.path(), dir.path().join("scratch/other")).is_err());
    assert_eq!(std::fs::read(file).unwrap(), b"installer");
    // It can still be deleted afterwards.
    let own = ready.own.path().to_path_buf();
    drop(ready);
    assert!(!own.exists());
}
