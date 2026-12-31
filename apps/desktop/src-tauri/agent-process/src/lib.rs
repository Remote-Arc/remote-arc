//! The Agent as a process the app starts. On a Mac it starts as a program that
//! answers for itself (mac.rs), so that macOS asks for and keeps its
//! permissions under the Agent, as it does when launchd starts it, and not
//! under the app. Elsewhere it is an ordinary child process.

#[cfg(target_os = "macos")]
mod mac;
#[cfg(not(target_os = "macos"))]
mod other;
#[cfg(test)]
mod tests;

#[cfg(target_os = "macos")]
use mac as system;
#[cfg(not(target_os = "macos"))]
use other as system;

use std::io::{Read, Result};
use std::process::Command;

/// An Agent that this app started. It goes on when this value is dropped and
/// when the app quits.
pub struct AgentProcess(system::Child);

/// Starts `command` with nothing to read and its errors dropped, and returns
/// what it prints. Its program is a path, and it starts in the app's folder:
/// on a Mac only the program, its arguments and its environment are taken
/// from `command`.
pub fn start(command: Command) -> Result<(AgentProcess, impl Read + Send + 'static)> {
    let (child, output) = system::spawn(command)?;
    Ok((AgentProcess(child), output))
}

impl AgentProcess {
    /// Whether it has ended.
    pub fn has_ended(&mut self) -> Result<bool> {
        self.0.has_ended()
    }

    /// Ends it at once and waits until it is gone.
    pub fn stop(mut self) {
        self.0.stop();
    }
}
