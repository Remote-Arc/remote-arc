//! Getting an installer. The file comes from Remote Arc's release mirror or,
//! when that fails, from GitHub; what it must be only ever comes from GitHub,
//! as for every other download of the Agent (apps/agent/internal/macapp/fetch.go).

use crate::release::TAG;
use crate::{disk, Cancel, Failure, Phase, Progress, Tell};
use reqwest::{redirect, Client, Response, StatusCode};
use sha2::{Digest, Sha256};
use std::fs::File;
use std::io::{Read, Seek, Write};
use std::path::Path;
use std::time::{Duration, Instant};

const MIRROR: &str = "https://remotearc.app/api/downloads/release";
const GITHUB: &str = "https://github.com/Remote-Arc/remote-arc/releases/download";

/// More than any installer has: 0.9.9 is 31 MB for a Mac and 10 MB for Windows.
const LARGEST: u64 = 300 << 20;
const LARGEST_CHECKSUM: usize = 4 << 10;
/// How often the window hears how far a download is.
const TELL_EVERY: Duration = Duration::from_millis(100);

pub type Sum = [u8; 32];

/// Where releases are published.
pub struct Places {
    checksum: String,
    files: Vec<String>,
    https_only: bool,
    largest: u64,
    /// How long a place may say nothing before the next one is tried.
    silence: Duration,
}

impl Places {
    pub fn published() -> Places {
        Places {
            checksum: GITHUB.into(),
            files: vec![MIRROR.into(), GITHUB.into()],
            https_only: true,
            largest: LARGEST,
            silence: Duration::from_secs(30),
        }
    }

    /// Writes the installer `file` of `version` to `to`, which must not be
    /// there yet, and answers with its checksum. What does not match the
    /// published checksum is not taken from any place.
    pub fn download(
        &self,
        version: &str,
        file: &str,
        to: &Path,
        cancel: &Cancel,
        tell: Tell,
    ) -> Result<Sum, Failure> {
        let runtime = tokio::runtime::Builder::new_current_thread()
            .enable_all()
            .build()?;
        runtime.block_on(async {
            tokio::select! {
                biased;
                () = cancel.cancelled() => Err(Failure::Cancelled),
                got = self.get(version, file, to, tell) => got,
            }
        })
    }

    async fn get(
        &self,
        version: &str,
        file: &str,
        to: &Path,
        tell: Tell<'_>,
    ) -> Result<Sum, Failure> {
        tell(Progress::at(Phase::Downloading));
        let client = Client::builder()
            .https_only(self.https_only)
            .redirect(redirect::Policy::limited(5))
            .connect_timeout(self.silence.min(Duration::from_secs(20)))
            .read_timeout(self.silence)
            .user_agent("remote-arc-desktop")
            .build()
            .map_err(|_| Failure::Failed)?;
        let address = |place: &str, file: &str| format!("{place}/{TAG}{version}/{file}");
        let wanted = self
            .checksum(
                &client,
                &address(&self.checksum, &format!("{file}.sha256")),
                file,
            )
            .await?;
        let mut out = File::options().write(true).create_new(true).open(to)?;
        let mut worst = Failure::Offline;
        for place in &self.files {
            out.set_len(0)?;
            out.rewind()?;
            match self
                .pour(&client, &address(place, file), &mut out, to, tell)
                .await
            {
                Ok(sum) if sum == wanted => {
                    out.sync_all()?;
                    return Ok(sum);
                }
                Ok(_) => worst = Failure::CheckFailed,
                Err(Miss::Here(failure)) => return Err(failure),
                Err(Miss::There(failure)) if worst == Failure::Offline => worst = failure,
                Err(Miss::There(_)) => {}
            }
        }
        Err(worst)
    }

    async fn checksum(&self, client: &Client, address: &str, file: &str) -> Result<Sum, Failure> {
        let mut answer = client.get(address).send().await.map_err(unreached)?;
        match answer.status() {
            StatusCode::OK => {}
            StatusCode::NOT_FOUND => return Err(Failure::ChecksumMissing),
            status => return Err(refused(status)),
        }
        let mut text = Vec::new();
        while let Some(chunk) = answer.chunk().await.map_err(unreached)? {
            text.extend_from_slice(&chunk);
            if text.len() > LARGEST_CHECKSUM {
                return Err(Failure::ChecksumMissing);
            }
        }
        std::str::from_utf8(&text)
            .ok()
            .and_then(|text| published_sum(text, file))
            .ok_or(Failure::ChecksumMissing)
    }

    /// Writes what `address` answers to `out`, as it comes.
    async fn pour(
        &self,
        client: &Client,
        address: &str,
        out: &mut impl Write,
        beside: &Path,
        tell: Tell<'_>,
    ) -> Result<Sum, Miss> {
        let there = |error| Miss::There(unreached(error));
        let mut answer: Response = client.get(address).send().await.map_err(there)?;
        if answer.status() != StatusCode::OK {
            return Err(Miss::There(refused(answer.status())));
        }
        let total = answer.content_length().unwrap_or(0);
        if total > self.largest {
            return Err(Miss::There(Failure::CheckFailed));
        }
        disk::room_for(beside.parent().unwrap_or(beside), total).map_err(Miss::Here)?;
        let (mut sum, mut received) = (Sha256::new(), 0);
        let mut told = Instant::now();
        let at = |received| Progress {
            phase: Phase::Downloading,
            received,
            total,
        };
        tell(at(0));
        while let Some(chunk) = answer.chunk().await.map_err(there)? {
            received += chunk.len() as u64;
            if received > self.largest {
                return Err(Miss::There(Failure::CheckFailed));
            }
            sum.update(&chunk);
            out.write_all(&chunk)
                .map_err(|error| Miss::Here(error.into()))?;
            if told.elapsed() >= TELL_EVERY {
                told = Instant::now();
                tell(at(received));
            }
        }
        tell(at(received));
        Ok(sum.finalize().into())
    }
}

/// Why a place gave no file: something there, so that the next may have it, or
/// something here, so that no place would do.
enum Miss {
    There(Failure),
    Here(Failure),
}

fn unreached(_: reqwest::Error) -> Failure {
    Failure::Offline
}

/// What an answer other than the file means: a place that is down or tells us
/// to wait is not reached, one that does not have the file is.
fn refused(status: StatusCode) -> Failure {
    if status.is_server_error() || status == StatusCode::TOO_MANY_REQUESTS {
        Failure::Offline
    } else {
        Failure::Failed
    }
}

/// The checksum in a published `<file>.sha256`: "<64 hex digits>  <file>".
fn published_sum(text: &str, file: &str) -> Option<Sum> {
    let mut words = text.split_whitespace();
    let (sum, name) = (words.next()?, words.next()?);
    if name.trim_start_matches('*') != file || words.next().is_some() || sum.len() != 64 {
        return None;
    }
    let mut bytes = [0; 32];
    for (byte, pair) in bytes.iter_mut().zip(sum.as_bytes().chunks(2)) {
        let digit = |c: u8| (c as char).to_digit(16);
        *byte = (digit(pair[0])? * 16 + digit(pair[1])?) as u8;
    }
    Some(bytes)
}

/// The checksum of an open file, from its beginning.
#[cfg_attr(not(windows), allow(dead_code))]
pub fn sum_of(file: &mut File) -> std::io::Result<Sum> {
    file.rewind()?;
    let (mut sum, mut buffer) = (Sha256::new(), vec![0; 1 << 16]);
    loop {
        match file.read(&mut buffer)? {
            0 => return Ok(sum.finalize().into()),
            read => sum.update(&buffer[..read]),
        }
    }
}

#[cfg(test)]
#[path = "fetch_tests.rs"]
pub mod tests;
