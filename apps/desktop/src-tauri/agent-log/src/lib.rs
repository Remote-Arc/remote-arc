//! The Agent's own log on this computer, for the This computer page: the lines
//! the Agent writes to `~/.remotearc/logs/events.log` (`apps/agent/internal/journal`),
//! read here and shown in the window only. Nothing is uploaded or sent in a
//! request.
//!
//! The page asks with a cursor, the byte where its last read ended, and the
//! file's stamp from that read. With no cursor it gets the last lines; after
//! that only what was added. Past 5 MB the Agent renames the file to
//! `events.log.1` and begins a new one: the stamp tells the two apart, and the
//! read takes what was left in the old file, then the new one from its start,
//! so no line is lost. It starts over from the end (`reset`) only when it
//! cannot follow: the page fell more than a tail behind, as after a long time
//! hidden, or the old file is gone. A read stops at the last newline, so a
//! line, and a character in it, is never cut in two.

use serde::Serialize;
use std::collections::hash_map::DefaultHasher;
use std::fs::File;
use std::hash::{Hash, Hasher};
use std::io::{ErrorKind, Read, Seek, SeekFrom};
use std::path::{Path, PathBuf};

/// The first look: about the last 200 lines, which fit in this many bytes.
/// A page further behind than this reads the tail again instead of catching up.
const TAIL_BYTES: u64 = 48 * 1024;
const TAIL_LINES: usize = 200;
/// How much of the file's start, up to its first newline, tells one file from the next.
const STAMP_BYTES: usize = 64;
/// A part of a stamp that is not known yet.
const UNKNOWN: &str = "-";

#[derive(Debug, PartialEq, Serialize)]
pub struct LogRead {
    /// Where the next read starts.
    pub cursor: u64,
    /// Which file this was, to send back with the cursor.
    pub stamp: String,
    /// Whole lines, without their newline.
    pub lines: Vec<String>,
    /// The page's lines so far cannot be followed on: start over with these.
    pub reset: bool,
    /// There is no log yet (the Agent never ran here).
    pub missing: bool,
}

pub fn log_path(home: &Path) -> PathBuf {
    home.join(".remotearc").join("logs").join("events.log")
}

/// Where the Agent moves the log past 5 MB (`journal.go`).
fn rotated_path(path: &Path) -> PathBuf {
    let mut name = path.as_os_str().to_owned();
    name.push(".1");
    PathBuf::from(name)
}

/// Opens the file without stopping the Agent from writing it or renaming it to
/// `events.log.1`: on Windows another program's open file can block a rename
/// unless it was opened to share deletes, so this says so, not leaving it to
/// the default. The file is closed again when the read returns.
fn open_shared(path: &Path) -> std::io::Result<File> {
    let mut options = std::fs::OpenOptions::new();
    options.read(true);
    #[cfg(windows)]
    {
        use std::os::windows::fs::OpenOptionsExt;
        // FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE
        options.share_mode(0x1 | 0x2 | 0x4);
    }
    options.open(path)
}

fn hex(value: impl Hash) -> String {
    let mut hasher = DefaultHasher::new();
    value.hash(&mut hasher);
    format!("{:016x}", hasher.finish())
}

/// Which file this is: when the system says it was made, and its first line
/// (up to STAMP_BYTES), as "made:line". A part not known yet is "-": a system
/// that keeps no creation time, or a first line still being written.
fn stamp(file: &mut File) -> Result<String, String> {
    let mut start = vec![0; STAMP_BYTES];
    file.seek(SeekFrom::Start(0))
        .map_err(|error| error.to_string())?;
    let mut filled = 0;
    while filled < STAMP_BYTES {
        match file
            .read(&mut start[filled..])
            .map_err(|error| error.to_string())?
        {
            0 => break,
            count => filled += count,
        }
    }
    let line = match start[..filled].iter().position(|&byte| byte == b'\n') {
        Some(end) => hex(&start[..end]),
        None if filled == STAMP_BYTES => hex(&start[..]),
        None => UNKNOWN.to_string(),
    };
    let made = file
        .metadata()
        .and_then(|meta| meta.created())
        .map_or(UNKNOWN.to_string(), hex);
    Ok(format!("{made}:{line}"))
}

/// Whether two stamps can be the same file: no part known on both sides differs.
fn same_file(before: &str, now: &str) -> bool {
    let mut before = before.split(':');
    let mut now = now.split(':');
    (0..2).all(|_| match (before.next(), now.next()) {
        (Some(a), Some(b)) => a == UNKNOWN || b == UNKNOWN || a == b,
        _ => false,
    })
}

/// Whole lines between `start` and the file's end, and where they end. A start
/// mid-file (`mid_line`) drops the part line it begins with.
fn lines_from(
    file: &mut File,
    start: u64,
    size: u64,
    mid_line: bool,
) -> Result<(Vec<String>, u64), String> {
    let mut bytes = vec![0; (size - start) as usize];
    file.seek(SeekFrom::Start(start))
        .map_err(|error| error.to_string())?;
    file.read_exact(&mut bytes)
        .map_err(|error| error.to_string())?;
    // Only up to the last newline: the rest is a line still being written.
    let whole = bytes
        .iter()
        .rposition(|&byte| byte == b'\n')
        .map_or(0, |at| at + 1);
    let mut text = &bytes[..whole];
    if mid_line {
        let first = text
            .iter()
            .position(|&byte| byte == b'\n')
            .map_or(text.len(), |at| at + 1);
        text = &text[first..];
    }
    let lines = String::from_utf8_lossy(text)
        .split('\n')
        .map(|line| line.trim_end_matches('\r').to_string())
        .filter(|line| !line.trim().is_empty())
        .collect();
    Ok((lines, start + whole as u64))
}

/// The last lines of the file, as the first look and after a start-over.
fn tail(file: &mut File, size: u64) -> Result<(Vec<String>, u64), String> {
    let start = size.saturating_sub(TAIL_BYTES);
    let (mut lines, end) = lines_from(file, start, size, start > 0)?;
    if lines.len() > TAIL_LINES {
        lines.drain(..lines.len() - TAIL_LINES);
    }
    Ok((lines, end))
}

/// What was left in the renamed file after `at`, when it is the file the page
/// read before and not too far behind; None when it cannot be followed.
fn rest_of_rotated(path: &Path, at: u64, seen: &str) -> Result<Option<Vec<String>>, String> {
    let Ok(mut old) = open_shared(&rotated_path(path)) else {
        return Ok(None);
    };
    let size = old.metadata().map_err(|error| error.to_string())?.len();
    if !same_file(seen, &stamp(&mut old)?) || at > size || size - at > TAIL_BYTES {
        return Ok(None);
    }
    Ok(Some(lines_from(&mut old, at, size, false)?.0))
}

pub fn read(path: &Path, cursor: Option<u64>, seen: Option<&str>) -> Result<LogRead, String> {
    let (at, seen) = match (cursor, seen) {
        (Some(at), Some(seen)) => (at, seen),
        _ => return first_look(path),
    };
    let mut file = match open_shared(path) {
        Ok(file) => file,
        // Renamed, and the new file not begun yet: what was left in the old one.
        Err(error) if error.kind() == ErrorKind::NotFound => {
            return Ok(match rest_of_rotated(path, at, seen)? {
                Some(lines) => LogRead {
                    cursor: 0,
                    stamp: format!("{UNKNOWN}:{UNKNOWN}"),
                    lines,
                    reset: false,
                    missing: false,
                },
                None => missing(true),
            });
        }
        Err(error) => return Err(error.to_string()),
    };
    let size = file.metadata().map_err(|error| error.to_string())?.len();
    let now = stamp(&mut file)?;
    if same_file(seen, &now) && at <= size {
        if size - at > TAIL_BYTES {
            return start_over(&mut file, size, now);
        }
        let (lines, cursor) = lines_from(&mut file, at, size, false)?;
        return Ok(LogRead {
            cursor,
            stamp: now,
            lines,
            reset: false,
            missing: false,
        });
    }
    // Another file: the rest of the renamed one, then this one from its start.
    match rest_of_rotated(path, at, seen)? {
        Some(mut lines) if size <= TAIL_BYTES => {
            let (added, cursor) = lines_from(&mut file, 0, size, false)?;
            lines.extend(added);
            Ok(LogRead {
                cursor,
                stamp: now,
                lines,
                reset: false,
                missing: false,
            })
        }
        _ => start_over(&mut file, size, now),
    }
}

fn missing(reset: bool) -> LogRead {
    LogRead {
        cursor: 0,
        stamp: format!("{UNKNOWN}:{UNKNOWN}"),
        lines: vec![],
        reset,
        missing: true,
    }
}

fn first_look(path: &Path) -> Result<LogRead, String> {
    let mut file = match open_shared(path) {
        Ok(file) => file,
        Err(error) if error.kind() == ErrorKind::NotFound => return Ok(missing(false)),
        Err(error) => return Err(error.to_string()),
    };
    let size = file.metadata().map_err(|error| error.to_string())?.len();
    let stamp = stamp(&mut file)?;
    let (lines, cursor) = tail(&mut file, size)?;
    Ok(LogRead {
        cursor,
        stamp,
        lines,
        reset: false,
        missing: false,
    })
}

fn start_over(file: &mut File, size: u64, stamp: String) -> Result<LogRead, String> {
    let (lines, cursor) = tail(file, size)?;
    Ok(LogRead {
        cursor,
        stamp,
        lines,
        reset: true,
        missing: false,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::Write;

    fn log_with(text: &str) -> (tempdir::Dir, PathBuf) {
        let dir = tempdir::Dir::new();
        let path = dir.0.join("events.log");
        std::fs::write(&path, text).unwrap();
        (dir, path)
    }

    mod tempdir {
        pub struct Dir(pub std::path::PathBuf);
        static NEXT: std::sync::atomic::AtomicUsize = std::sync::atomic::AtomicUsize::new(0);
        impl Dir {
            pub fn new() -> Self {
                // Digits only: a name with ":" cannot be made on Windows.
                let path = std::env::temp_dir().join(format!(
                    "remotearc-log-{}-{}-{}",
                    std::process::id(),
                    std::time::SystemTime::now()
                        .duration_since(std::time::UNIX_EPOCH)
                        .unwrap()
                        .as_nanos(),
                    NEXT.fetch_add(1, std::sync::atomic::Ordering::Relaxed)
                ));
                std::fs::create_dir_all(&path).unwrap();
                Dir(path)
            }
        }
        impl Drop for Dir {
            fn drop(&mut self) {
                let _ = std::fs::remove_dir_all(&self.0);
            }
        }
    }

    #[test]
    fn reads_the_last_lines_then_only_what_was_added() {
        let (_dir, path) =
            log_with("[10:00:00] info    one\n[10:00:01] success two\n[10:00:02] warn    thr");
        let first = read(&path, None, None).unwrap();
        assert_eq!(
            first.lines,
            vec!["[10:00:00] info    one", "[10:00:01] success two"]
        );
        assert!(!first.reset && !first.missing);
        // The line still being written comes once it ends.
        std::fs::OpenOptions::new()
            .append(true)
            .open(&path)
            .unwrap()
            .write_all("ee 三\n".as_bytes())
            .unwrap();
        let next = read(&path, Some(first.cursor), Some(&first.stamp)).unwrap();
        assert_eq!(next.lines, vec!["[10:00:02] warn    three 三"]);
        assert!(!next.reset);
        let after = read(&path, Some(next.cursor), Some(&next.stamp)).unwrap();
        assert_eq!(after.lines, Vec::<String>::new());
    }

    #[test]
    fn starts_over_when_the_file_was_renamed_and_begun_again() {
        let (_dir, path) = log_with("[10:00:00] info    a long first file\n");
        let first = read(&path, None, None).unwrap();
        std::fs::write(&path, "[10:01:00] info    new\n").unwrap();
        let next = read(&path, Some(first.cursor), Some(&first.stamp)).unwrap();
        assert!(next.reset);
        assert_eq!(next.lines, vec!["[10:01:00] info    new"]);
    }

    #[test]
    fn starts_over_when_the_new_file_is_already_longer_than_the_cursor() {
        let (_dir, path) = log_with("[10:00:00] info    a\n");
        let first = read(&path, None, None).unwrap();
        // Renamed and begun again, and past the old cursor before the next read.
        std::fs::write(
            &path,
            "[10:02:00] info    begun again\n[10:02:01] info    more\n",
        )
        .unwrap();
        let next = read(&path, Some(first.cursor), Some(&first.stamp)).unwrap();
        assert!(next.reset);
        assert_eq!(
            next.lines,
            vec!["[10:02:00] info    begun again", "[10:02:01] info    more"]
        );
    }

    #[test]
    fn far_behind_reads_the_end_again_instead_of_catching_up() {
        let (_dir, path) = log_with("[10:00:00] info    start\n");
        let first = read(&path, None, None).unwrap();
        let mut file = std::fs::OpenOptions::new()
            .append(true)
            .open(&path)
            .unwrap();
        for at in 0..2000 {
            writeln!(file, "[10:00:01] info    line {at:04} {}", "x".repeat(40)).unwrap();
        }
        let next = read(&path, Some(first.cursor), Some(&first.stamp)).unwrap();
        assert!(next.reset);
        assert_eq!(next.lines.len(), TAIL_LINES);
        assert!(next.lines.last().unwrap().contains("line 1999"));
        assert_eq!(next.cursor, std::fs::metadata(&path).unwrap().len());
    }

    #[test]
    fn no_log_yet_is_not_an_error() {
        let dir = tempdir::Dir::new();
        let read = read(&dir.0.join("events.log"), None, None).unwrap();
        assert!(read.missing && read.lines.is_empty());
    }

    fn append(path: &Path, text: &str) {
        std::fs::OpenOptions::new()
            .append(true)
            .open(path)
            .unwrap()
            .write_all(text.as_bytes())
            .unwrap();
    }

    fn rotated(path: &Path) -> PathBuf {
        rotated_path(path)
    }

    #[test]
    fn keeps_the_lines_written_just_before_the_rename() {
        let (_dir, path) = log_with("[10:00:00] info    a\n");
        let first = read(&path, None, None).unwrap();
        // The Agent writes one more line, renames the file and begins a new one.
        append(&path, "[10:00:01] info    b\n");
        std::fs::rename(&path, rotated(&path)).unwrap();
        std::fs::write(&path, "[10:00:02] info    c\n").unwrap();
        let next = read(&path, Some(first.cursor), Some(&first.stamp)).unwrap();
        assert!(!next.reset, "the lines shown so far still stand");
        assert_eq!(
            next.lines,
            vec!["[10:00:01] info    b", "[10:00:02] info    c"]
        );
        append(&path, "[10:00:03] info    d\n");
        let after = read(&path, Some(next.cursor), Some(&next.stamp)).unwrap();
        assert_eq!(after.lines, vec!["[10:00:03] info    d"]);
    }

    #[test]
    fn between_the_rename_and_the_new_file_nothing_is_lost() {
        let (_dir, path) = log_with("[10:00:00] info    a\n");
        let first = read(&path, None, None).unwrap();
        append(&path, "[10:00:01] info    b\n");
        std::fs::rename(&path, rotated(&path)).unwrap();
        let between = read(&path, Some(first.cursor), Some(&first.stamp)).unwrap();
        assert_eq!(between.lines, vec!["[10:00:01] info    b"]);
        assert!(!between.reset);
        std::fs::write(&path, "[10:00:02] info    c\n").unwrap();
        let next = read(&path, Some(between.cursor), Some(&between.stamp)).unwrap();
        assert!(!next.reset);
        assert_eq!(next.lines, vec!["[10:00:02] info    c"]);
    }

    #[test]
    fn a_first_line_still_being_written_is_the_same_file() {
        let (_dir, path) = log_with("[10:00:00] info    fir");
        let first = read(&path, None, None).unwrap();
        assert!(first.lines.is_empty());
        append(&path, "st\n[10:00:01] info    second\n");
        let next = read(&path, Some(first.cursor), Some(&first.stamp)).unwrap();
        assert!(!next.reset);
        assert_eq!(
            next.lines,
            vec!["[10:00:00] info    first", "[10:00:01] info    second"]
        );
    }

    #[test]
    fn the_agent_can_rename_the_file_while_this_has_it_open() {
        // On Windows a file open without FILE_SHARE_DELETE cannot be renamed:
        // the Agent's rotation would fail while the page reads.
        let (_dir, path) = log_with("[10:00:00] info    a\n");
        let open = open_shared(&path).unwrap();
        std::fs::rename(&path, rotated(&path)).expect("rename while the log is open here");
        std::fs::write(&path, "[10:00:01] info    b\n")
            .expect("a new file while the old one is open here");
        drop(open);
    }
}
