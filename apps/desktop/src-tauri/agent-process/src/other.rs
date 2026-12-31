//! Windows and Linux know no process that answers for another one's
//! permissions, so the standard library starts the Agent.

use std::io::{Error, Result};
use std::process::{ChildStdout, Command, Stdio};

pub(crate) struct Child(std::process::Child);

pub(crate) fn spawn(mut command: Command) -> Result<(Child, ChildStdout)> {
    let mut child = command
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()?;
    let output = child
        .stdout
        .take()
        .ok_or_else(|| Error::other("NO_OUTPUT"))?;
    Ok((Child(child), output))
}

impl Child {
    pub(crate) fn has_ended(&mut self) -> Result<bool> {
        Ok(self.0.try_wait()?.is_some())
    }

    pub(crate) fn stop(&mut self) {
        let _ = self.0.kill();
        let _ = self.0.wait();
    }
}
