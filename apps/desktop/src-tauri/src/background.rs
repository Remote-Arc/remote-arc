//! On Windows, a supervisor (`remotelink --supervise`) starts the Agent again
//! when it ends, and Windows starts that supervisor at sign-in. When a newer
//! Agent takes over from an older one, the old supervisor is ended by force, and
//! the next one can end at once because the old one's lease still stands
//! (apps/agent internal/lease). Nothing starts it again before the next sign-in,
//! so the app does, with the script Windows runs at sign-in. macOS and Linux
//! leave this to launchd and systemd.

use serde_json::Value;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};

use crate::setup::{bundled_agent, without_window};

/// Starts the supervisor if it should run and does not, and says whether it did.
/// Starting it once too often does no harm: it ends when another one runs, and
/// when the person has turned the background connection off.
pub fn restore(home: &Path) -> Result<bool, String> {
    if !cfg!(windows) {
        return Ok(false);
    }
    let mut status = Command::new(bundled_agent().ok_or("AGENT_NOT_BUNDLED")?);
    without_window(status.arg("--status").stdin(Stdio::null()));
    let output = status.output().map_err(|e| e.to_string())?;
    let script = startup_script(home);
    if !needs_supervisor(&output.stdout) || !script.is_file() {
        return Ok(false);
    }
    let mut start = Command::new(script_host());
    without_window(start.args(["//B", "//Nologo"]).arg(script));
    start
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .map_err(|e| e.to_string())?;
    Ok(true)
}

/// From what `remotelink --status` prints: Windows is set to start the
/// supervisor at sign-in, and none runs now. Turning the background connection
/// off removes that setting.
fn needs_supervisor(status: &[u8]) -> bool {
    let Ok(status) = serde_json::from_slice::<Value>(status) else {
        return false;
    };
    let recovery = &status["recovery"];
    recovery["service"] == "registry-run"
        && recovery["enabled"] == true
        && recovery["active"] == false
}

/// The script the Agent writes for Windows to run at sign-in
/// (`windowsStartupScriptPath` in apps/agent internal/service).
fn startup_script(home: &Path) -> PathBuf {
    home.join(".remotearc")
        .join("agent")
        .join("windows-autostart.vbs")
}

/// Windows's own script host, not one of the same name found elsewhere.
fn script_host() -> PathBuf {
    let windows = std::env::var_os("SystemRoot").unwrap_or_else(|| r"C:\Windows".into());
    PathBuf::from(windows).join("System32").join("wscript.exe")
}

#[cfg(test)]
mod tests {
    use super::*;

    fn status(recovery: &str) -> String {
        format!(r#"{{"agent":{{"engine":"go","pid":7}},"recovery":{recovery}}}"#)
    }

    #[test]
    fn starts_a_supervisor_only_where_one_is_missing() {
        let missing = r#"{"supported":true,"enabled":true,"active":false,"service":"registry-run","pid":null}"#;
        assert!(needs_supervisor(status(missing).as_bytes()));
        for (recovery, why) in [
            (
                r#"{"supported":true,"enabled":true,"active":true,"service":"registry-run","pid":9}"#,
                "one runs",
            ),
            (
                r#"{"supported":true,"enabled":false,"active":false,"service":"registry-run"}"#,
                "the background connection is off",
            ),
            (
                r#"{"supported":true,"enabled":true,"active":false,"service":"launchd"}"#,
                "macOS looks after its own",
            ),
            (
                r#"{"service":"registry-run","enabled":true}"#,
                "it does not say",
            ),
            ("null", "no answer about it"),
        ] {
            assert!(!needs_supervisor(status(recovery).as_bytes()), "{why}");
        }
        for text in ["", "{}", "not JSON", "[]"] {
            assert!(!needs_supervisor(text.as_bytes()), "{text:?}");
        }
    }

    #[test]
    fn finds_the_script_the_agent_writes() {
        assert!(
            startup_script(Path::new("home")).ends_with(".remotearc/agent/windows-autostart.vbs")
        );
    }

    #[test]
    fn leaves_other_systems_alone() {
        if !cfg!(windows) {
            assert_eq!(restore(Path::new("missing")), Ok(false));
        }
    }
}
