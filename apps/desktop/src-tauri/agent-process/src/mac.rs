//! macOS asks for a permission (Screen Recording, Accessibility, a folder) in
//! the name of the process that is responsible for the one that needs it. For a
//! child process that is its parent, so an Agent the app started used the
//! app's permissions, and the ones people had given the Agent did not count.
//! `responsibility_spawnattrs_setdisclaim` makes the new process responsible for
//! itself, and so for what it starts in turn. Chromium
//! (base/process/launch_mac.cc) and LLDB (PosixSpawnResponsible.h) start
//! programs that are not theirs this way. It has been there since macOS 10.14
//! but is in no header, so it is looked up when needed: without it the Agent
//! still starts, under the app's permissions as before, and says so in its log
//! (`REFUSED`).
//!
//! It is an attribute of `posix_spawn`, which `std::process::Command` does not
//! let its caller set.

use libc::{c_char, c_int, c_short, pid_t};
use std::ffi::{CStr, CString, OsStr, OsString};
use std::io::{Error, ErrorKind, PipeReader, Result};
use std::mem::MaybeUninit;
use std::os::fd::AsRawFd;
use std::os::unix::ffi::OsStrExt;
use std::process::Command;
use std::ptr;

const SET_DISCLAIM: &CStr = c"responsibility_spawnattrs_setdisclaim";

/// Set for an Agent that could not be made responsible for itself, to why. The
/// Agent writes it to its log (apps/agent/internal/cli/start_lines.go).
const REFUSED: &str = "REMOTEARC_APP_PERMISSIONS";

pub(crate) struct Child {
    pid: pid_t,
    /// Once it was waited for, its number can belong to another process.
    ended: bool,
}

pub(crate) fn spawn(command: Command) -> Result<(Child, PipeReader)> {
    spawn_with(command, SET_DISCLAIM)
}

/// `set_disclaim` is the name of the function that makes it responsible for itself.
pub(crate) fn spawn_with(mut command: Command, set_disclaim: &CStr) -> Result<(Child, PipeReader)> {
    let mut attributes = Attributes::new()?;
    attributes.start_clean()?;
    match attributes.disclaim(set_disclaim) {
        Ok(()) => command.env_remove(REFUSED),
        Err(why) => command.env(REFUSED, why),
    };

    let program = c_string(command.get_program())?;
    let arguments = std::iter::once(command.get_program())
        .chain(command.get_args())
        .map(c_string)
        .collect::<Result<Vec<_>>>()?;
    let environment = environment(&command)
        .map(|(name, value)| {
            let mut entry = name;
            entry.push("=");
            entry.push(value);
            c_string(&entry)
        })
        .collect::<Result<Vec<_>>>()?;
    let (output, printed) = std::io::pipe()?;

    let mut actions = FileActions::new()?;
    actions.open(libc::STDIN_FILENO, libc::O_RDONLY)?;
    actions.copy(printed.as_raw_fd(), libc::STDOUT_FILENO)?;
    actions.open(libc::STDERR_FILENO, libc::O_WRONLY)?;

    let mut pid: pid_t = 0;
    let (arguments, environment) = (pointers(&arguments), pointers(&environment));
    // SAFETY: every pointer is to a value above that outlives the call, and both
    // lists end with a null pointer.
    check(unsafe {
        libc::posix_spawn(
            &mut pid,
            program.as_ptr(),
            &actions.0,
            &attributes.0,
            arguments.as_ptr(),
            environment.as_ptr(),
        )
    })?;
    Ok((Child { pid, ended: false }, output))
}

impl Child {
    pub(crate) fn has_ended(&mut self) -> Result<bool> {
        self.wait(libc::WNOHANG)
    }

    pub(crate) fn stop(&mut self) {
        if !self.ended {
            // SAFETY: it was not waited for yet, so the number is still its own.
            unsafe { libc::kill(self.pid, libc::SIGKILL) };
            let _ = self.wait(0);
        }
    }

    fn wait(&mut self, options: c_int) -> Result<bool> {
        while !self.ended {
            let mut status = 0;
            // SAFETY: `status` is written before the call returns.
            let waited = unsafe { libc::waitpid(self.pid, &mut status, options) };
            if waited == 0 {
                return Ok(false);
            }
            if waited < 0 {
                let error = Error::last_os_error();
                if error.kind() == ErrorKind::Interrupted {
                    continue;
                }
                return Err(error);
            }
            self.ended = true;
        }
        Ok(true)
    }
}

/// The app's own environment with what `command` sets and removes.
fn environment(command: &Command) -> impl Iterator<Item = (OsString, OsString)> + '_ {
    let changed = |name: &OsStr| command.get_envs().any(|(other, _)| other == name);
    std::env::vars_os()
        .filter(move |(name, _)| !changed(name))
        .chain(
            command
                .get_envs()
                .filter_map(|(name, value)| Some((name.to_owned(), value?.to_owned()))),
        )
}

fn c_string(text: &OsStr) -> Result<CString> {
    CString::new(text.as_bytes()).map_err(|_| ErrorKind::InvalidInput.into())
}

fn pointers(texts: &[CString]) -> Vec<*mut c_char> {
    texts
        .iter()
        .map(|text| text.as_ptr().cast_mut())
        .chain([ptr::null_mut()])
        .collect()
}

/// The `posix_spawn` functions return the error instead of setting `errno`.
fn check(code: c_int) -> Result<()> {
    match code {
        0 => Ok(()),
        code => Err(Error::from_raw_os_error(code)),
    }
}

/// What the new process has as its input, output and errors.
struct FileActions(libc::posix_spawn_file_actions_t);

impl FileActions {
    fn new() -> Result<Self> {
        let mut actions = MaybeUninit::uninit();
        // SAFETY: the value is taken only after the call that sets it up.
        unsafe {
            check(libc::posix_spawn_file_actions_init(actions.as_mut_ptr()))?;
            Ok(Self(actions.assume_init()))
        }
    }

    /// `/dev/null` as `descriptor`.
    fn open(&mut self, descriptor: c_int, flags: c_int) -> Result<()> {
        let nothing = c"/dev/null".as_ptr();
        // SAFETY: the actions were set up in `new`, and the path is copied.
        check(unsafe {
            libc::posix_spawn_file_actions_addopen(&mut self.0, descriptor, nothing, flags, 0)
        })
    }

    fn copy(&mut self, from: c_int, to: c_int) -> Result<()> {
        // SAFETY: the actions were set up in `new`.
        check(unsafe { libc::posix_spawn_file_actions_adddup2(&mut self.0, from, to) })
    }
}

impl Drop for FileActions {
    fn drop(&mut self) {
        // SAFETY: the actions were set up in `new`.
        unsafe { libc::posix_spawn_file_actions_destroy(&mut self.0) };
    }
}

struct Attributes(libc::posix_spawnattr_t);

impl Attributes {
    fn new() -> Result<Self> {
        let mut attributes = MaybeUninit::uninit();
        // SAFETY: the value is taken only after the call that sets it up.
        unsafe {
            check(libc::posix_spawnattr_init(attributes.as_mut_ptr()))?;
            Ok(Self(attributes.assume_init()))
        }
    }

    /// None of the app's open files, and signals as a new program expects them:
    /// none blocked, and SIGPIPE, which Rust programs ignore, back in place. The
    /// standard library does the same for signals.
    fn start_clean(&mut self) -> Result<()> {
        let flags = libc::POSIX_SPAWN_CLOEXEC_DEFAULT
            | libc::POSIX_SPAWN_SETSIGDEF
            | libc::POSIX_SPAWN_SETSIGMASK;
        let mut none = MaybeUninit::uninit();
        let mut pipe = MaybeUninit::uninit();
        // SAFETY: the attributes were set up in `new`, and both signal sets are
        // set up here before they are read.
        unsafe {
            libc::sigemptyset(none.as_mut_ptr());
            libc::sigemptyset(pipe.as_mut_ptr());
            libc::sigaddset(pipe.as_mut_ptr(), libc::SIGPIPE);
            check(libc::posix_spawnattr_setsigmask(&mut self.0, none.as_ptr()))?;
            check(libc::posix_spawnattr_setsigdefault(
                &mut self.0,
                pipe.as_ptr(),
            ))?;
            check(libc::posix_spawnattr_setflags(
                &mut self.0,
                flags as c_short,
            ))
        }
    }

    /// Makes the new process responsible for itself, or says why it cannot. An
    /// Agent under the app's name is better than none, so it starts either way.
    fn disclaim(&mut self, function: &CStr) -> std::result::Result<(), String> {
        type SetDisclaim = unsafe extern "C" fn(*mut libc::posix_spawnattr_t, c_int) -> c_int;
        // SAFETY: the function, when there, has this signature (Chromium and
        // LLDB above), and the attributes were set up in `new`.
        let refused = unsafe {
            let found = libc::dlsym(libc::RTLD_DEFAULT, function.as_ptr());
            if found.is_null() {
                return Err("not found".into());
            }
            let set_disclaim: SetDisclaim = std::mem::transmute(found);
            set_disclaim(&mut self.0, 1)
        };
        match refused {
            0 => Ok(()),
            code => Err(format!("error {code}")),
        }
    }
}

impl Drop for Attributes {
    fn drop(&mut self) {
        // SAFETY: the attributes were set up in `new`.
        unsafe { libc::posix_spawnattr_destroy(&mut self.0) };
    }
}
