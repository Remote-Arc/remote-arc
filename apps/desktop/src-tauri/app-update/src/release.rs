//! Which versions may be asked for, and what a release's files are called.
//!
//! These names are for good. An app that is installed asks for its next release
//! by the names it was built with, so a release that calls them anything else is
//! one that nobody's app can update to, whatever the names are here by then.
//! apps/desktop/scripts/release-files.ts keeps such a release from going out.

/// A release's tag is this and its version.
pub const TAG: &str = "remotelink-v";
/// The installer of each system, beside a `<file>.sha256`.
#[cfg_attr(windows, allow(dead_code))]
pub const MAC_FILE: &str = "Remote-Arc-macos-universal.dmg";
pub const WINDOWS_FILE: &str = "Remote-Arc-Setup-windows-x64.exe";
/// The app's program in the folder that Windows has it installed in.
pub const WINDOWS_PROGRAM: &str = "remote-arc-desktop.exe";

/// A plain published release, such as 0.9.3, as isStableVersion has it
/// (packages/protocol/src/release-channel.ts). Nothing else may get into an
/// address or a file's name.
fn published(version: &str) -> Option<[u16; 3]> {
    let mut numbers = [0; 3];
    let mut parts = version.split('.');
    for number in &mut numbers {
        let part = parts.next()?;
        let plain = !part.is_empty()
            && part.len() <= 4
            && part.bytes().all(|byte| byte.is_ascii_digit())
            && (part == "0" || !part.starts_with('0'));
        *number = plain.then(|| part.parse().ok()).flatten()?;
    }
    parts.next().is_none().then_some(numbers)
}

/// Whether `version` is a published release that comes after `running`, which
/// may be a release candidate: 2.0.0 comes after 2.0.0-rc.1.
pub fn newer(version: &str, running: &str) -> bool {
    let (core, candidate) = match running.split_once('-') {
        Some((core, _)) => (core, true),
        None => (running, false),
    };
    match (published(version), published(core)) {
        (Some(version), Some(running)) => version > running || (candidate && version == running),
        _ => false,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn takes_only_a_later_release() {
        for (version, running) in [
            ("0.9.9", "0.9.8"),
            ("0.10.0", "0.9.9"),
            ("2.0.0", "0.9.9"),
            ("2.0.0", "2.0.0-rc.1"),
            ("2.0.1", "2.0.0-rc.1"),
        ] {
            assert!(newer(version, running), "{version} after {running}");
        }
        for (version, running) in [
            ("0.9.9", "0.9.9"),
            ("0.9.8", "0.9.9"),
            ("0.9.10", "0.10.0"),
            ("1.9.9", "2.0.0-rc.1"),
            ("2.0.0", "unknown"),
            ("2.0.0", ""),
        ] {
            assert!(!newer(version, running), "{version} is not after {running}");
        }
    }

    #[test]
    fn takes_nothing_but_a_version() {
        for version in [
            "",
            "2",
            "2.0",
            "2.0.0.0",
            "v2.0.0",
            "2.0.0-rc.1",
            "2.0.0+1",
            " 2.0.0",
            "2.0.0 ",
            "2.0.0\n",
            "02.0.0",
            "2.00.0",
            "20000.0.0",
            "2.0.x",
            "2..0",
            "-2.0.0",
            "+2.0.0",
            "2.0.0/../../x",
            "../2.0.0",
            "2.0.0?x=1",
            "2.0.0%2f..",
            "２.0.0",
            "999999999999.0.0",
        ] {
            assert!(!newer(version, "0.9.9"), "{version:?}");
        }
    }
}
