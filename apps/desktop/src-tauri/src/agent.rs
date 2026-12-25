//! This computer's Agent, through the local control channel it already serves
//! for the terminal attach mode: `~/.remotearc/agent/control.json` names a
//! 127.0.0.1 port and a random token, and the Agent answers `GET /status`,
//! `POST /stop` and, with desktop control, `POST /desktop/pause` and
//! `POST /desktop/resume` only with that token. The checks here mirror the Agent's own
//! (`apps/agent/internal/control`): loopback HTTP only, no path, 64 hex digits.

use serde::Deserialize;
use serde_json::Value;
use std::io::{ErrorKind, Read, Write};
use std::net::{SocketAddr, TcpStream};
use std::path::{Path, PathBuf};
use std::time::Duration;

const TIMEOUT: Duration = Duration::from_secs(3);
/// The status body is a few hundred bytes; anything far larger is not the Agent.
const MAX_RESPONSE: u64 = 64 * 1024;

#[derive(Deserialize)]
struct ControlFile {
    url: String,
    token: String,
}

#[derive(Debug, PartialEq)]
pub struct Endpoint {
    pub addr: SocketAddr,
    pub token: String,
}

/// The signed-in person's home folder, found as the Go Agent finds it
/// (`config.Home`): REMOTEARC_HOME, then Go's `os.UserHomeDir`, which reads
/// USERPROFILE on Windows and HOME elsewhere. Git for Windows sets HOME to a
/// different folder, so Windows must not read HOME first.
pub fn home() -> Result<PathBuf, String> {
    home_from(|name| std::env::var_os(name), cfg!(windows))
}

pub fn home_from(
    var: impl Fn(&str) -> Option<std::ffi::OsString>,
    windows: bool,
) -> Result<PathBuf, String> {
    let user = if windows { "USERPROFILE" } else { "HOME" };
    ["REMOTEARC_HOME", user]
        .into_iter()
        .find_map(|name| var(name).filter(|value| !value.is_empty()))
        .map(PathBuf::from)
        .ok_or_else(|| "HOME_NOT_SET".to_string())
}

/// Whether this computer was ever connected: the Agent saves its pairing in
/// `~/.remotearc/config.json` (an older one in `~/.remote-link/config.json`)
/// and removes it when the pairing is reset (packages/execution-core/config).
/// Only whether the file is there: the device token in it is never read.
pub fn paired(home: &Path) -> bool {
    [".remotearc", ".remote-link"]
        .iter()
        .any(|dir| home.join(dir).join("config.json").is_file())
}

pub fn control_path(home: &Path) -> PathBuf {
    home.join(".remotearc").join("agent").join("control.json")
}

/// Accepts only what the Agent itself writes: http://127.0.0.1:<port> and a 64-hex token.
pub fn parse_endpoint(raw: &str) -> Result<Endpoint, String> {
    let file: ControlFile = serde_json::from_str(raw).map_err(|_| "CONTROL_FILE_INVALID")?;
    let port = file
        .url
        .strip_prefix("http://127.0.0.1:")
        .filter(|port| !port.is_empty() && port.bytes().all(|b| b.is_ascii_digit()))
        .and_then(|port| port.parse::<u16>().ok())
        .filter(|port| *port > 0)
        .ok_or("CONTROL_URL_INVALID")?;
    if file.token.len() != 64 || !file.token.bytes().all(|b| b.is_ascii_hexdigit()) {
        return Err("CONTROL_TOKEN_INVALID".into());
    }
    Ok(Endpoint {
        addr: SocketAddr::from(([127, 0, 0, 1], port)),
        token: file.token,
    })
}

/// One HTTP/1.0 request, so the Agent answers with a plain, unchunked body.
fn request(endpoint: &Endpoint, method: &str, path: &str) -> Result<Option<(u16, String)>, String> {
    let mut stream = match TcpStream::connect_timeout(&endpoint.addr, TIMEOUT) {
        Ok(stream) => stream,
        // A control file left behind by an Agent that exited.
        Err(error) if error.kind() == ErrorKind::ConnectionRefused => return Ok(None),
        Err(_) => return Err("AGENT_UNREACHABLE".into()),
    };
    stream.set_read_timeout(Some(TIMEOUT)).ok();
    stream.set_write_timeout(Some(TIMEOUT)).ok();
    let head = format!(
        "{method} {path} HTTP/1.0\r\nHost: 127.0.0.1\r\nAuthorization: Bearer {}\r\nContent-Length: 0\r\n\r\n",
        endpoint.token
    );
    stream
        .write_all(head.as_bytes())
        .map_err(|_| "AGENT_UNREACHABLE")?;
    let mut response = String::new();
    stream
        .take(MAX_RESPONSE)
        .read_to_string(&mut response)
        .map_err(|_| "AGENT_UNREACHABLE")?;
    let (head, body) = response
        .split_once("\r\n\r\n")
        .ok_or("AGENT_RESPONSE_INVALID")?;
    let status = head
        .split_whitespace()
        .nth(1)
        .and_then(|code| code.parse::<u16>().ok())
        .ok_or("AGENT_RESPONSE_INVALID")?;
    Ok(Some((status, body.to_string())))
}

fn endpoint(home: &Path) -> Result<Option<Endpoint>, String> {
    match std::fs::read_to_string(control_path(home)) {
        Ok(raw) => parse_endpoint(&raw).map(Some),
        Err(error) if error.kind() == ErrorKind::NotFound => Ok(None),
        Err(_) => Err("CONTROL_FILE_UNREADABLE".into()),
    }
}

/// The Agent's status, or None when no Agent is running on this computer.
pub fn status(home: &Path) -> Result<Option<Value>, String> {
    let Some(endpoint) = endpoint(home)? else {
        return Ok(None);
    };
    match request(&endpoint, "GET", "/status")? {
        None => Ok(None),
        Some((200, body)) => serde_json::from_str(&body)
            .map(Some)
            .map_err(|_| "AGENT_RESPONSE_INVALID".into()),
        Some((401, _)) => Err("AGENT_TOKEN_REJECTED".into()),
        Some((code, _)) => Err(format!("AGENT_STATUS_{code}")),
    }
}

pub fn stop(home: &Path) -> Result<(), String> {
    let Some(endpoint) = endpoint(home)? else {
        return Ok(());
    };
    match request(&endpoint, "POST", "/stop")? {
        None | Some((200, _)) => Ok(()),
        Some((401, _)) => Err("AGENT_TOKEN_REJECTED".into()),
        Some((code, _)) => Err(format!("AGENT_STOP_{code}")),
    }
}

/// What this computer shows about Remote Arc's AI on its own desktop: the
/// Agent's `desktop` status, which it gives only where it serves desktop
/// control (`apps/agent/internal/agent/desktop.go`).
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct DesktopState {
    /// The AI is using the screen, mouse or keyboard, or did a moment ago.
    pub active: bool,
    /// The person paused the AI's mouse and keyboard, here or in Live Desktop.
    pub paused: bool,
}

pub fn desktop_state(status: &Value) -> Option<DesktopState> {
    let desktop = status.get("desktop")?.as_object()?;
    let flag = |name: &str| desktop.get(name).and_then(Value::as_bool).unwrap_or(false);
    Some(DesktopState {
        active: flag("ai_active"),
        paused: flag("ai_paused"),
    })
}

/// Pauses or resumes the AI's mouse and keyboard on this computer: the same
/// pause as Live Desktop's.
pub fn set_ai_paused(home: &Path, paused: bool) -> Result<(), String> {
    let Some(endpoint) = endpoint(home)? else {
        return Err("AGENT_NOT_RUNNING".into());
    };
    let path = if paused {
        "/desktop/pause"
    } else {
        "/desktop/resume"
    };
    match request(&endpoint, "POST", path)? {
        Some((200, _)) => Ok(()),
        None => Err("AGENT_NOT_RUNNING".into()),
        Some((401, _)) => Err("AGENT_TOKEN_REJECTED".into()),
        Some((code, _)) => Err(format!("AGENT_DESKTOP_{code}")),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::net::TcpListener;
    use std::thread;

    const TOKEN: &str = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

    fn control(url: &str, token: &str) -> String {
        serde_json::json!({ "url": url, "token": token, "pid": 1, "engine": "go", "version": "0.7.3" })
            .to_string()
    }

    #[test]
    fn finds_home_as_the_go_agent_does() {
        let vars = |pairs: &'static [(&'static str, &'static str)]| {
            move |name: &str| {
                pairs
                    .iter()
                    .find(|(key, _)| *key == name)
                    .map(|(_, value)| std::ffi::OsString::from(value))
            }
        };
        let both = &[("HOME", "/c/Users/sam"), ("USERPROFILE", "C:\\Users\\sam")];
        assert_eq!(
            home_from(vars(both), true),
            Ok(PathBuf::from("C:\\Users\\sam")),
            "Windows reads USERPROFILE, not Git for Windows' HOME"
        );
        assert_eq!(
            home_from(vars(both), false),
            Ok(PathBuf::from("/c/Users/sam"))
        );
        assert_eq!(
            home_from(
                vars(&[("REMOTEARC_HOME", "/tmp/ra"), ("HOME", "/home/sam")]),
                false
            ),
            Ok(PathBuf::from("/tmp/ra"))
        );
        assert_eq!(
            home_from(
                vars(&[("REMOTEARC_HOME", ""), ("HOME", "/home/sam")]),
                false
            ),
            Ok(PathBuf::from("/home/sam"))
        );
        assert_eq!(
            home_from(vars(&[("HOME", "/home/sam")]), true),
            Err("HOME_NOT_SET".into())
        );
    }

    #[test]
    fn paired_once_the_agent_saved_its_pairing() {
        let home = std::env::temp_dir().join(format!("ra-desktop-paired-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&home);
        std::fs::create_dir_all(home.join(".remotearc/agent")).unwrap();
        assert!(
            !paired(&home),
            "a new install has only the Agent's own folder"
        );
        std::fs::create_dir_all(home.join(".remote-link")).unwrap();
        std::fs::write(home.join(".remote-link/config.json"), "{}").unwrap();
        assert!(paired(&home), "an older Agent's pairing counts");
        std::fs::remove_file(home.join(".remote-link/config.json")).unwrap();
        std::fs::create_dir_all(home.join(".remotearc/config.json")).unwrap();
        assert!(!paired(&home), "a folder by that name is not a pairing");
        std::fs::remove_dir(home.join(".remotearc/config.json")).unwrap();
        std::fs::write(home.join(".remotearc/config.json"), "{}").unwrap();
        assert!(paired(&home));
        std::fs::remove_dir_all(&home).unwrap();
    }

    #[test]
    fn accepts_only_the_agents_own_endpoint() {
        let parsed = parse_endpoint(&control("http://127.0.0.1:45123", TOKEN)).unwrap();
        assert_eq!(parsed.addr, SocketAddr::from(([127, 0, 0, 1], 45123)));
        for url in [
            "http://localhost:45123",
            "https://127.0.0.1:45123",
            "http://127.0.0.1:45123/status",
            "http://127.0.0.1:0",
            "http://127.0.0.1:99999",
            "http://127.0.0.1:",
            "http://10.0.0.1:45123",
            "http://user@127.0.0.1:45123",
        ] {
            assert_eq!(
                parse_endpoint(&control(url, TOKEN)),
                Err("CONTROL_URL_INVALID".into()),
                "{url}"
            );
        }
        for token in ["short", &"z".repeat(64), &format!("{TOKEN}0")] {
            assert_eq!(
                parse_endpoint(&control("http://127.0.0.1:45123", token)),
                Err("CONTROL_TOKEN_INVALID".into())
            );
        }
        assert_eq!(
            parse_endpoint("not json"),
            Err("CONTROL_FILE_INVALID".into())
        );
    }

    /// A one-shot Agent stand-in that checks the token and answers once.
    fn agent(reply: &'static str) -> (Endpoint, thread::JoinHandle<String>) {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap();
        let handle = thread::spawn(move || {
            let (mut stream, _) = listener.accept().unwrap();
            let mut buffer = [0u8; 2048];
            let read = stream.read(&mut buffer).unwrap();
            let request = String::from_utf8_lossy(&buffer[..read]).to_string();
            stream.write_all(reply.as_bytes()).unwrap();
            request
        });
        (
            Endpoint {
                addr,
                token: TOKEN.into(),
            },
            handle,
        )
    }

    fn home_with(endpoint: &Endpoint) -> PathBuf {
        let dir = std::env::temp_dir().join(format!("ra-desktop-test-{}", endpoint.addr.port()));
        std::fs::create_dir_all(dir.join(".remotearc/agent")).unwrap();
        std::fs::write(
            control_path(&dir),
            control(&format!("http://{}", endpoint.addr), TOKEN),
        )
        .unwrap();
        dir
    }

    #[test]
    fn reads_status_with_the_token() {
        let (endpoint, handle) =
            agent("HTTP/1.0 200 OK\r\nContent-Type: application/json\r\n\r\n{\"connected\":true,\"version\":\"0.7.3\"}\n");
        let home = home_with(&endpoint);
        let value = status(&home).unwrap().unwrap();
        assert_eq!(value["version"], "0.7.3");
        let request = handle.join().unwrap();
        assert!(request.starts_with("GET /status HTTP/1.0\r\n"));
        assert!(request.contains(&format!("Authorization: Bearer {TOKEN}\r\n")));
    }

    #[test]
    fn reports_a_rejected_token_and_stops() {
        let (endpoint, handle) = agent("HTTP/1.0 401 Unauthorized\r\n\r\nunauthorized\n");
        assert_eq!(
            status(&home_with(&endpoint)),
            Err("AGENT_TOKEN_REJECTED".into())
        );
        handle.join().unwrap();
        let (endpoint, handle) = agent("HTTP/1.0 200 OK\r\n\r\n{\"stopping\":true}");
        assert_eq!(stop(&home_with(&endpoint)), Ok(()));
        assert!(handle
            .join()
            .unwrap()
            .starts_with("POST /stop HTTP/1.0\r\n"));
    }

    #[test]
    fn reads_the_desktop_state() {
        let status = |desktop: Value| serde_json::json!({ "connected": true, "desktop": desktop });
        assert_eq!(
            desktop_state(&serde_json::json!({ "connected": true })),
            None
        );
        assert_eq!(
            desktop_state(&status(Value::Null)),
            None,
            "no desktop control here"
        );
        assert_eq!(
            desktop_state(&status(
                serde_json::json!({ "ai_active": true, "ai_paused": false })
            )),
            Some(DesktopState {
                active: true,
                paused: false
            })
        );
        assert_eq!(
            desktop_state(&status(serde_json::json!({ "ai_paused": true }))),
            Some(DesktopState {
                active: false,
                paused: true
            })
        );
    }

    #[test]
    fn pauses_and_resumes_the_ai() {
        for (paused, path) in [(true, "/desktop/pause"), (false, "/desktop/resume")] {
            let (endpoint, handle) = agent("HTTP/1.0 200 OK\r\n\r\n{\"ai_paused\":true}");
            assert_eq!(set_ai_paused(&home_with(&endpoint), paused), Ok(()));
            let request = handle.join().unwrap();
            assert!(
                request.starts_with(&format!("POST {path} HTTP/1.0\r\n")),
                "{request}"
            );
            assert!(request.contains(&format!("Authorization: Bearer {TOKEN}\r\n")));
        }
        // An Agent without desktop control serves no pause.
        let (endpoint, handle) = agent("HTTP/1.0 404 Not Found\r\n\r\n");
        assert_eq!(
            set_ai_paused(&home_with(&endpoint), true),
            Err("AGENT_DESKTOP_404".into())
        );
        handle.join().unwrap();
        let empty = std::env::temp_dir().join("ra-desktop-test-no-agent");
        std::fs::create_dir_all(&empty).unwrap();
        assert_eq!(set_ai_paused(&empty, true), Err("AGENT_NOT_RUNNING".into()));
    }

    #[test]
    fn no_agent_is_not_an_error() {
        let empty = std::env::temp_dir().join("ra-desktop-test-empty");
        std::fs::create_dir_all(&empty).unwrap();
        assert_eq!(status(&empty), Ok(None));
        // A control file left by an Agent that exited: nothing listens on its port.
        let unused = TcpListener::bind("127.0.0.1:0").unwrap();
        let endpoint = Endpoint {
            addr: unused.local_addr().unwrap(),
            token: TOKEN.into(),
        };
        drop(unused);
        assert_eq!(status(&home_with(&endpoint)), Ok(None));
    }
}
