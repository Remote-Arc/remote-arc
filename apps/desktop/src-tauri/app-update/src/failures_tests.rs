//! Whatever an update fails of, the app that is installed is not touched, so it
//! still opens. With each system's own `prepare`, up to where it stops.

use crate::fetch::tests::{installer, places, sites, Answer};
use crate::fetch::Places;
#[cfg(unix)]
use crate::mac as system;
#[cfg(windows)]
use crate::windows as system;
use crate::{App, Cancel, Failure};
use std::path::Path;

/// Every file in `dir`, with what is in it.
fn everything(dir: &Path) -> Vec<(String, Vec<u8>)> {
    let mut found = Vec::new();
    for entry in std::fs::read_dir(dir).unwrap() {
        let path = entry.unwrap().path();
        if path.is_dir() {
            found.push((path.display().to_string(), Vec::new()));
            found.extend(everything(&path));
        } else {
            let content = std::fs::read(&path).unwrap();
            found.push((path.display().to_string(), content));
        }
    }
    found.sort();
    found
}

/// What an update of an installed app from `from` fails of. Nothing of it may
/// be left, on the disk or in the app.
fn fails(from: &Places, cancel: &Cancel) -> Failure {
    let dir = tempfile::tempdir().unwrap();
    let app = App {
        version: "0.9.9".into(),
        place: dir.path().join("apps/Remote Arc.app"),
        scratch: dir.path().join("scratch"),
    };
    std::fs::create_dir_all(app.place.join("Contents")).unwrap();
    std::fs::create_dir(&app.scratch).unwrap();
    std::fs::write(app.place.join("Contents/program"), "the old app").unwrap();
    let before = everything(dir.path());
    let failure = system::prepare(from, &app, "2.0.0", cancel, &|_| {}).err();
    assert!(
        before == everything(dir.path()),
        "{failure:?} left something"
    );
    failure.expect("it did not fail")
}

#[test]
fn an_installer_with_another_checksum_leaves_the_app_alone() {
    let other = || Answer::Body(b"another file".to_vec());
    let (mirror, github) = sites(other(), other());
    let failure = fails(&places(&mirror, &github), &Cancel::default());
    assert_eq!(failure, Failure::CheckFailed);
}

#[test]
fn no_network_leaves_the_app_alone() {
    let failure = fails(&Places::out_of_reach(), &Cancel::default());
    assert_eq!(failure, Failure::Offline);
    // And one that goes away half way.
    let half = || Answer::CutOff(installer().len(), installer()[..500_000].to_vec());
    let (mirror, github) = sites(half(), half());
    let failure = fails(&places(&mirror, &github), &Cancel::default());
    assert_eq!(failure, Failure::Offline);
}

#[test]
fn a_full_disk_leaves_the_app_alone() {
    // More than any disk has, so that this one has no room for it.
    let huge = || Answer::CutOff(1 << 60, installer());
    let (mirror, github) = sites(huge(), huge());
    let from = places(&mirror, &github).whatever_the_size();
    assert_eq!(fails(&from, &Cancel::default()), Failure::DiskFull);
}

#[test]
fn a_cancelled_update_leaves_the_app_alone() {
    let (mirror, github) = sites(Answer::Body(installer()), Answer::Body(installer()));
    let cancel = Cancel::default();
    cancel.cancel();
    assert_eq!(
        fails(&places(&mirror, &github), &cancel),
        Failure::Cancelled
    );
}

/// In a folder where nobody may write, whoever runs this.
#[test]
fn an_app_in_a_place_that_cannot_be_written_to_is_left_alone() {
    let dir = tempfile::tempdir().unwrap();
    #[cfg(target_os = "macos")]
    let place = Path::new("/System/Applications/Calculator.app").to_path_buf();
    #[cfg(target_os = "linux")]
    let place = Path::new("/proc/sys").to_path_buf();
    #[cfg(windows)]
    let place = {
        let place = dir.path().join("Remote Arc");
        std::fs::create_dir(&place).unwrap();
        let denied = std::process::Command::new("icacls")
            .arg(&place)
            .args(["/deny", "*S-1-1-0:(WD)"])
            .output()
            .unwrap();
        assert!(denied.status.success(), "{denied:?}");
        place
    };
    let app = App {
        version: "0.9.9".into(),
        place,
        scratch: dir.path().join("scratch"),
    };
    let (mirror, github) = sites(Answer::Body(installer()), Answer::Body(installer()));
    let from = places(&mirror, &github);
    let failure = system::prepare(&from, &app, "2.0.0", &Cancel::default(), &|_| {}).err();
    assert_eq!(failure, Some(Failure::NotWritable));
    assert!(mirror.asked().is_empty() && github.asked().is_empty());
    assert!(!app.scratch.exists());
}
