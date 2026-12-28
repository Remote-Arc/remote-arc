//! With macOS's own programs, and small apps made here.

use super::*;
use std::fs;

/// An app that leaves a file beside its program when it is started, and then
/// ends at once or stays for a while.
fn make(app: &Path, identifier: &str, version: &str, stays: bool) {
    let programs = app.join("Contents/MacOS");
    fs::create_dir_all(&programs).unwrap();
    fs::write(
        app.join("Contents/Info.plist"),
        format!(
            r#"<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>{identifier}</string>
<key>CFBundleShortVersionString</key><string>{version}</string>
<key>CFBundleExecutable</key><string>program</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>LSUIElement</key><true/>
</dict></plist>"#
        ),
    )
    .unwrap();
    let source = programs.join("program.c");
    fs::write(
        &source,
        format!(
            r#"#include <stdio.h>
#include <unistd.h>
int main(int count, char **said) {{
  char name[4096];
  snprintf(name, sizeof name, "%s.started", said[0]);
  fclose(fopen(name, "w"));
  if ({}) sleep(60);
  return 0;
}}"#,
            stays as u8
        ),
    )
    .unwrap();
    let made = Command::new("cc")
        .arg("-o")
        .args([&programs.join("program"), &source])
        .status()
        .unwrap();
    assert!(made.success());
    fs::remove_file(source).unwrap();
}

fn version(app: &Path) -> String {
    property(app, "CFBundleShortVersionString", &Cancel::default()).unwrap_or_default()
}

fn started(app: &Path) -> bool {
    app.join("Contents/MacOS/program.started").exists()
}

/// Ends the app's program, so that nothing of a test stays.
fn end(app: &Path) {
    let _ = Command::new("/usr/bin/pkill")
        .arg("-f")
        .arg(app.join("Contents/MacOS/program"))
        .status();
}

#[test]
fn only_our_signed_app_is_taken() {
    let dir = tempfile::tempdir().unwrap();
    let ours = dir.path().join("Remote Arc.app");
    make(&ours, IDENTIFIER, "2.0.0", false);
    let cancel = Cancel::default();
    // Its name and version are right, but it is not signed by us.
    assert_eq!(
        (version(&ours), check(&ours, "2.0.0", &cancel)),
        ("2.0.0".into(), Err(Failure::CheckFailed))
    );
    // Signed and notarised, by somebody else.
    let theirs = Path::new("/System/Applications/Calculator.app");
    assert_eq!(
        check(theirs, &version(theirs), &cancel),
        Err(Failure::CheckFailed)
    );
    cancel.cancel();
    assert_eq!(check(theirs, "1", &cancel), Err(Failure::Cancelled));
}

/// It is checked once more when it is installed, perhaps days later.
#[test]
fn an_app_that_was_changed_since_it_was_made_ready_is_not_installed() {
    let dir = tempfile::tempdir().unwrap();
    let places = Places::beside(&dir.path().join("Remote Arc.app")).unwrap();
    make(&places.app, IDENTIFIER, "0.9.9", false);
    let folder = Own::at(places.folder.clone()).unwrap();
    make(&places.fresh, IDENTIFIER, "2.0.0", false);
    let ready = Ready {
        places: places.clone(),
        folder,
    };
    assert_eq!(ready.install("2.0.0"), Err(Failure::CheckFailed));
    assert_eq!(version(&places.app), "0.9.9");
    assert_eq!(fs::read_dir(dir.path()).unwrap().count(), 1);
}

#[test]
fn finds_our_app_in_a_disk_image_whatever_it_is_called() {
    let dir = tempfile::tempdir().unwrap();
    let source = dir.path().join("source");
    make(&source.join("A new name.app"), IDENTIFIER, "2.0.0", false);
    make(
        &source.join("Remote Arc.app"),
        "app.remotearc.other",
        "2.0.0",
        false,
    );
    std::os::unix::fs::symlink("/Applications", source.join("Applications")).unwrap();
    let image = dir.path().join("image.dmg");
    let made = Command::new("/usr/bin/hdiutil")
        .args(["create", "-quiet", "-fs", "HFS+", "-srcfolder"])
        .args([&source, &image])
        .status()
        .unwrap();
    assert!(made.success());

    let cancel = Cancel::default();
    let volume = dir.path().join("volume");
    fs::create_dir(&volume).unwrap();
    let mounted = Mounted::attach(&image, volume.clone(), &cancel).unwrap();
    assert_eq!(find(&volume, &cancel), Ok(volume.join("A new name.app")));
    drop(mounted);
    assert_eq!(
        fs::read_dir(&volume).unwrap().count(),
        0,
        "it is still attached"
    );
    assert_eq!(find(&volume, &cancel), Err(Failure::CheckFailed));
}

#[test]
fn opens_the_new_app_and_goes_back_when_it_ends_at_once() {
    let dir = tempfile::tempdir().unwrap();
    for (name, stays) in [("Good.app", true), ("Bad.app", false)] {
        let places = Places::beside(&dir.path().join(name)).unwrap();
        make(&places.app, "app.remotearc.test.next", "2.0.0", stays);
        make(&places.aside, "app.remotearc.test.next", "1.0.0", true);
        // The bad one goes back whether it was seen to run or not.
        let patience = Patience {
            appears: Duration::from_secs(if stays { 60 } else { 10 }),
            settles: Duration::from_secs(if stays { 2 } else { 60 }),
            look_every: Duration::from_millis(50),
        };
        let stayed = handover::hand_over(&places, &Mac, &patience);
        let (now, runs) = (version(&places.app), Mac.runs(&places.app));
        let opened = started(&places.app);
        end(&places.app);
        assert_eq!(stayed, stays, "{name}");
        assert_eq!(now, if stays { "2.0.0" } else { "1.0.0" });
        assert!(opened, "{name}");
        // The old one has only just been opened.
        assert!(runs || !stays);
        assert!(!places.folder.exists() && !places.waste.exists());
    }
}
