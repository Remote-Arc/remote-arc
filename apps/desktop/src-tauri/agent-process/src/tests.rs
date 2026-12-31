use super::*;
use std::time::{Duration, Instant};

/// A program with a line of its own for each system: /bin/sh, or cmd on Windows.
fn shell(unix: &str, windows: &str) -> Command {
    if cfg!(windows) {
        let mut command = Command::new("cmd.exe");
        command.args(["/D", "/C", windows]);
        return command;
    }
    let mut command = Command::new("/bin/sh");
    command.args(["-c", unix]);
    command
}

fn printed(mut output: impl Read) -> String {
    let mut text = String::new();
    output.read_to_string(&mut text).unwrap();
    text.trim_end().to_owned()
}

fn wait_for_end(agent: &mut AgentProcess) {
    let began = Instant::now();
    while !agent.has_ended().unwrap() {
        assert!(began.elapsed() < Duration::from_secs(30), "it never ended");
        std::thread::sleep(Duration::from_millis(20));
    }
}

#[test]
fn passes_on_what_it_prints_and_says_when_it_ended() {
    let (mut agent, output) = start(shell(
        "echo first; echo lost >&2; echo second",
        "echo first& echo lost>&2& echo second",
    ))
    .unwrap();
    let lines: Vec<_> = printed(output)
        .lines()
        .map(|line| line.trim_end().to_owned())
        .collect();
    assert_eq!(lines, ["first", "second"], "its errors are not mixed in");
    wait_for_end(&mut agent);
    assert!(agent.has_ended().unwrap(), "and it stays ended");
    agent.stop();
}

#[test]
fn has_the_apps_environment_with_what_the_command_changes() {
    let mut command = shell(
        "echo \"$REMOTEARC_PAIRING_JSON,${CARGO_PKG_NAME-none},${PATH:+path}\"",
        "echo %REMOTEARC_PAIRING_JSON%,%CARGO_PKG_NAME%,path",
    );
    command
        .env("REMOTEARC_PAIRING_JSON", "1")
        .env("CARGO_PKG_NAME", "changed");
    let (_agent, output) = start(command).unwrap();
    assert_eq!(printed(output), "1,changed,path");
}

#[cfg(unix)]
#[test]
fn leaves_out_what_the_command_removes() {
    let mut command = shell("echo \"${CARGO_PKG_NAME-none}\"", "");
    command.env_remove("CARGO_PKG_NAME");
    let (_agent, output) = start(command).unwrap();
    assert_eq!(printed(output), "none");
}

#[test]
fn stops_one_that_would_go_on() {
    let (mut agent, output) = start(shell("exec sleep 600", "ping -n 600 127.0.0.1 >NUL")).unwrap();
    assert!(!agent.has_ended().unwrap());
    let began = Instant::now();
    agent.stop();
    if cfg!(unix) {
        assert_eq!(printed(output), "", "nothing holds its output any more");
    }
    assert!(began.elapsed() < Duration::from_secs(30));
}

/// Whether a process has this number, also one that ended and that nobody
/// waited for.
#[cfg(unix)]
fn is_there(pid: &str) -> bool {
    let mut ask = Command::new("/bin/sh");
    ask.args(["-c", &format!("kill -0 {pid} 2>/dev/null")]);
    ask.status().unwrap().success()
}

#[cfg(unix)]
fn first_line(output: &mut impl Read) -> String {
    let mut line = Vec::new();
    let mut byte = [0];
    while output.read(&mut byte).unwrap() == 1 && byte[0] != b'\n' {
        line.push(byte[0]);
    }
    String::from_utf8(line).unwrap()
}

/// What the app does before it moves to Applications, and what it leaves.
#[cfg(unix)]
#[test]
fn leaves_nothing_behind_once_stopped() {
    let (agent, mut output) = start(shell("echo $$; exec sleep 600", "")).unwrap();
    let pid = first_line(&mut output);
    assert!(is_there(&pid));
    agent.stop();
    assert!(
        !is_there(&pid),
        "neither running nor waiting to be collected"
    );
}

/// The app quits or updates itself: a connected Agent goes on without it.
#[cfg(unix)]
#[test]
fn goes_on_when_the_app_lets_go_of_it() {
    let (agent, mut output) = start(shell("echo $$; exec sleep 600", "")).unwrap();
    let pid = first_line(&mut output);
    drop((agent, output));
    std::thread::sleep(Duration::from_millis(200));
    assert!(is_there(&pid));
    let mut end = Command::new("/bin/sh");
    end.args(["-c", &format!("kill -9 {pid}")]);
    assert!(end.status().unwrap().success());
}

/// The app quits while the Agent waits to be paired: writing to nobody ends it.
/// That only works while nothing else, the Agent included, keeps the app's end open.
#[cfg(unix)]
#[test]
fn ends_once_it_writes_and_nobody_reads() {
    let (mut agent, output) = start(shell("while echo waiting; do sleep 0.05; done", "")).unwrap();
    drop(output);
    wait_for_end(&mut agent);
}

#[test]
fn says_that_the_program_is_not_there() {
    let missing = std::env::temp_dir().join("remotearc-no-such-agent");
    let refused = start(Command::new(missing)).err().unwrap();
    assert_eq!(refused.kind(), std::io::ErrorKind::NotFound);
}

/// The process whose permissions macOS uses for `pid`, as Chromium asks for it
/// (base/process/process_info_mac.mm).
#[cfg(target_os = "macos")]
fn responsible_for(pid: i32) -> i32 {
    let name = c"responsibility_get_pid_responsible_for_pid".as_ptr();
    // SAFETY: the name is a C string, and the function has this signature.
    unsafe {
        let found = libc::dlsym(libc::RTLD_DEFAULT, name);
        assert!(!found.is_null(), "macOS no longer says who is responsible");
        let ask: unsafe extern "C" fn(i32) -> i32 = std::mem::transmute(found);
        ask(pid)
    }
}

#[cfg(target_os = "macos")]
#[test]
fn on_a_mac_it_uses_its_own_permissions_and_not_the_apps() {
    // An ordinary child process: what the app did before.
    let mut child = Command::new("/bin/sleep").arg("600").spawn().unwrap();
    let ordinary = responsible_for(child.id() as i32);
    child.kill().unwrap();
    child.wait().unwrap();
    assert_ne!(ordinary, child.id() as i32, "it never answered for itself");

    // The Agent, and a program the Agent starts: it takes pictures of the
    // screen with one.
    let (agent, output) = start(shell(
        "echo \"${REMOTEARC_APP_PERMISSIONS-own}\"; echo $$; sleep 600 & echo $!; wait",
        "",
    ))
    .unwrap();
    let mut lines = std::io::BufRead::lines(std::io::BufReader::new(output));
    assert_eq!(lines.next().unwrap().unwrap(), "own", "no refusal to log");
    let mut next = || lines.next().unwrap().unwrap().parse::<i32>().unwrap();
    let (own, started) = (next(), next());
    let (for_own, for_started) = (responsible_for(own), responsible_for(started));
    // SAFETY: the shell still waits for it, so the number is still its own.
    unsafe { libc::kill(started, libc::SIGKILL) };
    agent.stop();
    assert_eq!(for_own, own, "the Agent answers for itself");
    assert_eq!(for_started, own, "and for what it starts");
}

#[cfg(target_os = "macos")]
#[test]
fn on_a_mac_without_the_function_it_starts_as_before_and_is_told_why() {
    let command = shell(
        "echo \"$REMOTEARC_APP_PERMISSIONS\"; echo $$; exec sleep 600",
        "",
    );
    let (mut child, mut output) = mac::spawn_with(command, c"remotearc_no_such_function").unwrap();
    assert_eq!(first_line(&mut output), "not found");
    let pid: i32 = first_line(&mut output).parse().unwrap();
    let responsible = responsible_for(pid);
    child.stop();
    assert_ne!(responsible, pid, "the app still answers for it");
}
