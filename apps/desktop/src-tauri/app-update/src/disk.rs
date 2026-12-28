//! Room on the disk, and folders of this crate's own.

use crate::Failure;
use std::io;
use std::path::{Path, PathBuf};
use std::time::{SystemTime, UNIX_EPOCH};

/// What stays free after an update has what it needs.
const SPARE: u64 = 100 << 20;

/// Fails when the disk that `dir` is on has no room for `bytes` more.
pub fn room_for(dir: &Path, bytes: u64) -> Result<(), Failure> {
    if free(dir)? < bytes.saturating_add(SPARE) {
        return Err(Failure::DiskFull);
    }
    Ok(())
}

#[cfg(unix)]
fn free(dir: &Path) -> io::Result<u64> {
    use std::os::unix::ffi::OsStrExt;
    let path = std::ffi::CString::new(dir.as_os_str().as_bytes())?;
    // SAFETY: statvfs only writes to `told`, which is of its type.
    let mut told: libc::statvfs = unsafe { std::mem::zeroed() };
    if unsafe { libc::statvfs(path.as_ptr(), &mut told) } != 0 {
        return Err(io::Error::last_os_error());
    }
    #[allow(clippy::unnecessary_cast)] // the types differ between systems
    Ok((told.f_bavail as u64).saturating_mul(told.f_frsize as u64))
}

#[cfg(windows)]
fn free(dir: &Path) -> io::Result<u64> {
    use std::os::windows::ffi::OsStrExt;
    use windows_sys::Win32::Storage::FileSystem::GetDiskFreeSpaceExW;
    let path: Vec<u16> = dir.as_os_str().encode_wide().chain(Some(0)).collect();
    let mut available = 0;
    // SAFETY: `path` ends with a zero, and only `available` is written to.
    let answered = unsafe {
        GetDiskFreeSpaceExW(
            path.as_ptr(),
            &mut available,
            std::ptr::null_mut(),
            std::ptr::null_mut(),
        )
    };
    if answered == 0 {
        return Err(io::Error::last_os_error());
    }
    Ok(available)
}

/// Whether this user may create files in `dir`.
pub fn writable(dir: &Path) -> bool {
    let probe = dir.join(format!(".remote-arc-write-{}", std::process::id()));
    let ok = std::fs::File::create(&probe).is_ok();
    let _ = std::fs::remove_file(&probe);
    ok
}

/// Whether this user may change the folder `dir` itself. An app is not to be
/// tried with a file in it, which would break its signature.
#[cfg(unix)]
pub fn may_change(dir: &Path) -> bool {
    use std::os::unix::ffi::OsStrExt;
    std::ffi::CString::new(dir.as_os_str().as_bytes())
        // SAFETY: the path ends with a zero.
        .is_ok_and(|path| unsafe { libc::access(path.as_ptr(), libc::W_OK) } == 0)
}

/// The bytes of everything in `dir`. Links count as themselves.
pub fn size_of(dir: &Path) -> io::Result<u64> {
    let mut bytes = 0;
    for entry in std::fs::read_dir(dir)? {
        let entry = entry?;
        let meta = entry.metadata()?;
        bytes += if meta.is_dir() {
            size_of(&entry.path())?
        } else {
            meta.len()
        };
    }
    Ok(bytes)
}

/// A folder that nobody but this user may look into, and that is deleted with
/// everything in it when this is dropped.
pub struct Own(PathBuf);

impl Own {
    /// Makes a new folder in `parent`.
    pub fn new_in(parent: &Path) -> io::Result<Own> {
        make(parent, true)?;
        let now = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map_or(0, |since| since.as_nanos());
        Own::at(parent.join(format!("{}-{now}", std::process::id())))
    }

    /// Makes the folder `path`, which must not be there.
    pub fn at(path: PathBuf) -> io::Result<Own> {
        make(&path, false)?;
        Ok(Own(path))
    }

    pub fn path(&self) -> &Path {
        &self.0
    }

    /// Leaves the folder where it is.
    pub fn keep(self) -> PathBuf {
        let path = self.0.clone();
        std::mem::forget(self);
        path
    }
}

impl Drop for Own {
    fn drop(&mut self) {
        let _ = std::fs::remove_dir_all(&self.0);
    }
}

/// What another run of this program left in `parent`, where Own::new_in makes
/// its folders.
pub fn left_in(parent: &Path) -> Vec<PathBuf> {
    let own = format!("{}-", std::process::id());
    std::fs::read_dir(parent)
        .into_iter()
        .flatten()
        .flatten()
        .filter(|entry| !entry.file_name().to_string_lossy().starts_with(&own))
        .map(|entry| entry.path())
        .filter(|path| path.is_dir())
        .collect()
}

/// Deletes that, and answers whether nothing is left.
pub fn clear(parent: &Path) -> bool {
    for folder in left_in(parent) {
        let _ = std::fs::remove_dir_all(folder);
    }
    left_in(parent).is_empty()
}

fn make(path: &Path, parents: bool) -> io::Result<()> {
    let mut builder = std::fs::DirBuilder::new();
    builder.recursive(parents);
    #[cfg(unix)]
    std::os::unix::fs::DirBuilderExt::mode(&mut builder, 0o700);
    builder.create(path)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn knows_when_there_is_no_room() {
        let dir = tempfile::tempdir().unwrap();
        assert!(free(dir.path()).unwrap() > 0);
        assert_eq!(room_for(dir.path(), 0), Ok(()));
        assert_eq!(room_for(dir.path(), u64::MAX), Err(Failure::DiskFull));
        assert_eq!(room_for(&dir.path().join("gone"), 0), Err(Failure::Failed));
    }

    #[test]
    fn counts_what_is_in_a_folder() {
        let dir = tempfile::tempdir().unwrap();
        std::fs::create_dir(dir.path().join("in")).unwrap();
        std::fs::write(dir.path().join("in/a"), [0; 300]).unwrap();
        std::fs::write(dir.path().join("b"), [0; 20]).unwrap();
        assert_eq!(size_of(dir.path()).unwrap(), 320);
    }

    #[test]
    fn clears_what_another_run_left_but_not_what_this_one_uses() {
        let dir = tempfile::tempdir().unwrap();
        let scratch = dir.path().join("update");
        assert!(clear(&scratch), "there is nothing yet");
        let own = Own::new_in(&scratch).unwrap();
        std::fs::create_dir_all(scratch.join("1-23/volume")).unwrap();
        std::fs::write(scratch.join("1-23/file"), "x").unwrap();
        assert_eq!(left_in(&scratch), [scratch.join("1-23")]);
        assert!(clear(&scratch));
        assert!(own.path().is_dir() && left_in(&scratch).is_empty());
    }

    #[test]
    fn knows_where_it_may_write() {
        let dir = tempfile::tempdir().unwrap();
        assert!(writable(dir.path()));
        assert_eq!(std::fs::read_dir(dir.path()).unwrap().count(), 0);
        assert!(!writable(&dir.path().join("gone")));
        #[cfg(unix)]
        assert!(may_change(dir.path()) && !may_change(&dir.path().join("gone")));
    }

    #[test]
    fn a_folder_of_its_own_goes_when_it_is_dropped() {
        let dir = tempfile::tempdir().unwrap();
        let (first, second) = (
            Own::new_in(dir.path()).unwrap(),
            Own::new_in(dir.path()).unwrap(),
        );
        assert_ne!(first.path(), second.path());
        std::fs::write(first.path().join("x"), "x").unwrap();
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = first.path().metadata().unwrap().permissions().mode();
            assert_eq!(mode & 0o777, 0o700);
        }
        assert!(Own::at(first.path().into()).is_err(), "it is there already");
        let gone = first.path().to_path_buf();
        drop(first);
        assert!(!gone.exists());
        let kept = second.keep();
        assert!(kept.is_dir());
    }
}
