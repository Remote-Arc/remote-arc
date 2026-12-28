//! Updates an installed Remote Arc for real, as the app does it: the published
//! release is downloaded, checked, put in the app's place and opened. For
//! .github/workflows/desktop-upgrade.yml, and to try it on a computer.
//!
//!     update <the app: the bundle, or its folder on Windows> <its version> <the next version>

use remote_arc_app_update::{hands_over, prepare, App, Cancel, Failure};
use std::path::{Path, PathBuf};
use std::process::{Command, ExitCode};
use std::time::Duration;

const PLACE: &str = "REMOTE_ARC_UPDATE_EXAMPLE_APP";

fn main() -> ExitCode {
    // It is started once more to see the next app in. It is not itself in that
    // app, as the real program is, so it leaves itself a note of where it is.
    if hands_over(|| std::env::var_os(PLACE).map(PathBuf::from)) {
        return ExitCode::SUCCESS;
    }
    let args: Vec<String> = std::env::args().skip(1).collect();
    let [place, version, next] = args.as_slice() else {
        eprintln!("usage: update <app> <its version> <next version>");
        return ExitCode::from(2);
    };
    std::env::set_var(PLACE, place);
    match update(Path::new(place), version, next) {
        Ok(()) => {
            println!("{next} has taken the place of {version} and opens now");
            ExitCode::SUCCESS
        }
        Err(failure) => {
            eprintln!("{}", failure.code());
            ExitCode::FAILURE
        }
    }
}

fn update(place: &Path, version: &str, next: &str) -> Result<(), Failure> {
    let app = App {
        version: version.into(),
        place: place.into(),
        scratch: std::env::temp_dir().join("remote-arc-update"),
    };
    let last = std::cell::Cell::new(None);
    let ready = prepare(&app, next, &Cancel::default(), &|now| {
        if last.replace(Some(now.phase)) != Some(now.phase) {
            println!("{:?}", now.phase);
        }
    })?;
    ready.install()?;
    // On Windows the installer goes on by itself: the app would have quit now.
    let agent = agent(place);
    for _ in 0..120 {
        let said = Command::new(&agent).arg("--version").output();
        if said.is_ok_and(|said| String::from_utf8_lossy(&said.stdout).trim() == next) {
            return Ok(());
        }
        std::thread::sleep(Duration::from_secs(1));
    }
    Err(Failure::Failed)
}

fn agent(place: &Path) -> PathBuf {
    if cfg!(windows) {
        place.join("remotelink.exe")
    } else {
        place.join("Contents/Library/Helpers/Remote Arc.app/Contents/MacOS/remotelink")
    }
}
