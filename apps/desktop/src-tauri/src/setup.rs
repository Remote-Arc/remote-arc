//! Setting this computer up from the app: the Go Agent ships inside the
//! bundle (a Tauri sidecar next to the app's executable). The app starts it
//! with REMOTEARC_PAIRING_JSON=1, so instead of opening a browser the Agent
//! prints its pairing code as one JSON line; the signed-in app approves that
//! code with the Dashboard API, and the Agent finishes pairing on its own.
//! An update of the app starts its new Agent here too (use-agent-upgrade.ts).

use remote_arc_agent_process::AgentProcess;
use serde::{Deserialize, Serialize};
use std::io::{BufRead, BufReader};
use std::path::{Path, PathBuf};
use std::process::Command;
use std::sync::{Arc, Mutex};

#[derive(Clone, Debug, PartialEq, Serialize)]
pub struct PairingCode {
    pub user_code: String,
    pub expires_in: u64,
}

#[derive(Deserialize)]
struct Line {
    remotearc_pairing: Option<LineCode>,
}

#[derive(Deserialize)]
struct LineCode {
    user_code: String,
    expires_in: u64,
}

/// The code from one line of the Agent's output, if that line is the pairing line.
pub fn parse_pairing_line(line: &str) -> Option<PairingCode> {
    let line = line.trim();
    if !line.starts_with('{') || line.len() > 1024 {
        return None;
    }
    let code = serde_json::from_str::<Line>(line).ok()?.remotearc_pairing?;
    let valid = !code.user_code.is_empty()
        && code.user_code.len() <= 32
        && code
            .user_code
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || c == '-');
    valid.then_some(PairingCode {
        user_code: code.user_code,
        expires_in: code.expires_in,
    })
}

/// The Agent bundled with the app. A macOS release carries it as its own
/// signed app, Contents/Library/Helpers/Remote Arc.app, so macOS names it
/// RemoteArc with the app's icon when it asks for permissions; a development
/// build and Windows keep it beside the app's executable.
pub fn bundled_agent() -> Option<PathBuf> {
    let executable = std::env::current_exe().ok()?;
    agent_in(executable.parent()?)
}

/// The Agent for an app whose executable is in `dir`.
fn agent_in(dir: &Path) -> Option<PathBuf> {
    if cfg!(target_os = "macos") {
        let helper = dir.join("../Library/Helpers/Remote Arc.app/Contents/MacOS/remotelink");
        if helper.is_file() {
            return Some(helper);
        }
    }
    let name = if cfg!(windows) {
        "remotelink.exe"
    } else {
        "remotelink"
    };
    let path = dir.join(name);
    path.is_file().then_some(path)
}

/// The Agent is a console program: without this, Windows opens a console window
/// for it beside the app.
pub fn without_window(command: &mut Command) {
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        command.creation_flags(CREATE_NO_WINDOW);
    }
    #[cfg(not(windows))]
    let _ = command;
}

/// Deletes the Agents that updates of the Windows app set aside while they ran
/// (windows/hooks.nsh). Windows refuses for one that still runs, and the app
/// tries again when it next opens.
pub fn delete_old_agents() {
    let executable = std::env::current_exe();
    if let Some(dir) = executable.as_deref().ok().and_then(Path::parent) {
        delete_old_agents_in(dir);
    }
}

fn delete_old_agents_in(dir: &Path) {
    let Ok(entries) = std::fs::read_dir(dir) else {
        return;
    };
    for entry in entries.filter_map(Result::ok) {
        let name = entry.file_name();
        let number = name
            .to_str()
            .and_then(|name| name.strip_prefix("remotelink-old-"))
            .and_then(|rest| rest.strip_suffix(".exe"));
        if number.is_some_and(|n| !n.is_empty() && n.bytes().all(|b| b.is_ascii_digit())) {
            let _ = std::fs::remove_file(entry.path());
        }
    }
}

#[derive(Default)]
pub struct AgentSetup {
    child: Mutex<Option<AgentProcess>>,
    pairing: Arc<Mutex<Option<PairingCode>>>,
}

impl AgentSetup {
    /// Starts the bundled Agent unless the app already started one that is still running.
    /// While the app waits for the computer to connect it calls this again, for an Agent
    /// that has exited (src/lib/setup-flow.ts).
    pub fn launch(&self) -> Result<(), String> {
        let mut child = self.child.lock().map_err(|_| "SETUP_BUSY")?;
        if let Some(running) = child.as_mut() {
            if !running.has_ended().map_err(|e| e.to_string())? {
                return Ok(());
            }
        }
        *child = Some(self.start(bundled_agent().ok_or("AGENT_NOT_BUNDLED")?)?);
        Ok(())
    }

    /// Starts the Agent at `path` and keeps the pairing code it prints.
    fn start(&self, path: PathBuf) -> Result<AgentProcess, String> {
        *self.pairing.lock().map_err(|_| "SETUP_BUSY")? = None;
        let mut command = Command::new(path);
        command.env("REMOTEARC_PAIRING_JSON", "1");
        without_window(&mut command);
        let (started, output) =
            remote_arc_agent_process::start(command).map_err(|e| e.to_string())?;
        let pairing = Arc::clone(&self.pairing);
        std::thread::spawn(move || {
            for line in BufReader::new(output).lines().map_while(Result::ok) {
                if let Some(code) = parse_pairing_line(&line) {
                    if let Ok(mut slot) = pairing.lock() {
                        *slot = Some(code);
                    }
                }
            }
        });
        Ok(started)
    }

    /// Stops the Agent this app started, if it is still running: before the
    /// app moves, so nothing keeps running from the disk image.
    pub fn stop_started(&self) {
        if let Ok(mut child) = self.child.lock() {
            if let Some(running) = child.take() {
                running.stop();
            }
        }
    }

    /// The latest pairing code the Agent printed, if any.
    pub fn pairing(&self) -> Option<PairingCode> {
        self.pairing.lock().ok()?.clone()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reads_only_a_well_formed_pairing_line() {
        assert_eq!(
            parse_pairing_line(
                r#"{"remotearc_pairing":{"user_code":"ABCD-EFGH","expires_in":600}}"#
            ),
            Some(PairingCode {
                user_code: "ABCD-EFGH".into(),
                expires_in: 600
            })
        );
        assert_eq!(
            parse_pairing_line("Pair this computer: https://agent.remotearc.app/pair"),
            None
        );
        assert_eq!(parse_pairing_line("Code: ABCD-EFGH"), None);
        assert_eq!(parse_pairing_line(r#"{"other":1}"#), None);
        assert_eq!(
            parse_pairing_line(
                r#"{"remotearc_pairing":{"user_code":"AB CD; rm","expires_in":600}}"#
            ),
            None,
            "a code with anything but letters, digits and hyphens is refused"
        );
        assert_eq!(
            parse_pairing_line(r#"{"remotearc_pairing":{"user_code":"","expires_in":600}}"#),
            None
        );
    }

    /// Moving the app to Applications stops the Agent it started; the app opened
    /// from there starts another.
    #[cfg(unix)]
    #[test]
    fn reads_the_code_of_the_agent_it_started_and_stops_it() {
        use std::os::unix::fs::PermissionsExt;
        let dir = std::env::temp_dir().join(format!("ra-started-agent-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let agent = dir.join("remotelink");
        // Its number stands in for the code, so that the test can look for it.
        let script = r#"#!/bin/sh
[ "$REMOTEARC_PAIRING_JSON" = 1 ] || exit 1
echo "{\"remotearc_pairing\":{\"user_code\":\"$$\",\"expires_in\":600}}"
exec sleep 600
"#;
        std::fs::write(&agent, script).unwrap();
        std::fs::set_permissions(&agent, PermissionsExt::from_mode(0o755)).unwrap();
        let runs = |pid: &str| {
            let mut ask = Command::new("/bin/sh");
            ask.args(["-c", &format!("kill -0 {pid} 2>/dev/null")]);
            ask.status().unwrap().success()
        };

        let setup = AgentSetup::default();
        *setup.child.lock().unwrap() = Some(setup.start(agent).unwrap());
        let began = std::time::Instant::now();
        let code = loop {
            if let Some(code) = setup.pairing() {
                break code.user_code;
            }
            assert!(began.elapsed().as_secs() < 30, "no pairing code");
            std::thread::sleep(std::time::Duration::from_millis(20));
        };
        assert!(runs(&code));
        setup.stop_started();
        assert!(!runs(&code), "it went on after it was stopped");
        assert!(setup.child.lock().unwrap().is_none());
        setup.stop_started(); // Nothing is left to stop.
        std::fs::remove_dir_all(&dir).unwrap();
    }

    #[test]
    fn deletes_only_the_agents_an_update_set_aside() {
        let dir = std::env::temp_dir().join(format!("ra-old-agents-{}", std::process::id()));
        std::fs::create_dir_all(dir.join("remotelink-old-3.exe")).unwrap();
        let kept = [
            "remotelink.exe",
            "remote-arc-desktop.exe",
            "remotelink-old-.exe",
            "remotelink-old-1.exe.txt",
            "my-remotelink-old-1.exe",
            "remotelink-old-copy.exe",
        ];
        for name in kept
            .iter()
            .chain(&["remotelink-old-1.exe", "remotelink-old-12.exe"])
        {
            std::fs::write(dir.join(name), b"agent").unwrap();
        }
        delete_old_agents_in(&dir);
        let mut left: Vec<String> = std::fs::read_dir(&dir)
            .unwrap()
            .map(|entry| entry.unwrap().file_name().into_string().unwrap())
            .collect();
        left.sort();
        let mut expected: Vec<&str> = kept.to_vec();
        expected.push("remotelink-old-3.exe"); // A folder: not one of them.
        expected.sort();
        assert_eq!(left, expected);
        delete_old_agents_in(&dir.join("missing"));
        std::fs::remove_dir_all(&dir).unwrap();
    }

    #[test]
    fn finds_the_agent_beside_the_app_or_in_its_helper_app() {
        let root = std::env::temp_dir().join(format!("ra-agent-in-{}", std::process::id()));
        let macos = root.join("Remote Arc.app/Contents/MacOS");
        std::fs::create_dir_all(&macos).unwrap();
        assert_eq!(agent_in(&macos), None, "no Agent is bundled yet");
        let beside = macos.join(if cfg!(windows) {
            "remotelink.exe"
        } else {
            "remotelink"
        });
        std::fs::write(&beside, b"agent").unwrap();
        assert_eq!(agent_in(&macos), Some(beside.clone()));
        let helper = root.join(
            "Remote Arc.app/Contents/Library/Helpers/Remote Arc.app/Contents/MacOS/remotelink",
        );
        std::fs::create_dir_all(helper.parent().unwrap()).unwrap();
        std::fs::write(&helper, b"agent").unwrap();
        let found = agent_in(&macos).unwrap();
        if cfg!(target_os = "macos") {
            assert_eq!(
                found.canonicalize().unwrap(),
                helper.canonicalize().unwrap()
            );
        } else {
            assert_eq!(found, beside, "only macOS uses the helper app");
        }
        std::fs::remove_dir_all(&root).unwrap();
    }
}
