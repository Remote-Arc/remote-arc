use super::*;
use std::collections::HashMap;
use std::io::{BufRead, BufReader};
use std::net::{TcpListener, TcpStream};
use std::sync::{Arc, Mutex};

/// The installer of this system.
const FILE: &str = if cfg!(windows) {
    crate::release::WINDOWS_FILE
} else {
    crate::release::MAC_FILE
};

#[derive(Clone)]
pub enum Answer {
    Body(Vec<u8>),
    /// Without a length, so that the size is not known.
    Unsized(Vec<u8>),
    Status(u16),
    Redirect(String),
    /// Says that there are this many bytes, sends these and hangs up.
    CutOff(usize, Vec<u8>),
    /// Sends these bytes and then nothing, for as long as the test runs.
    Stalls(Vec<u8>),
}

/// A place that releases are published at, on this computer.
pub struct Site {
    origin: String,
    asked: Arc<Mutex<Vec<String>>>,
}

impl Site {
    fn new(answers: &[(&str, Answer)]) -> Site {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let origin = format!("http://{}", listener.local_addr().unwrap());
        let asked = Arc::new(Mutex::new(Vec::new()));
        let answers: HashMap<String, Answer> = answers
            .iter()
            .map(|(path, answer)| (path.to_string(), answer.clone()))
            .collect();
        let heard = asked.clone();
        std::thread::spawn(move || {
            for stream in listener.incoming().flatten() {
                let (answers, heard) = (answers.clone(), heard.clone());
                std::thread::spawn(move || serve(stream, &answers, &heard));
            }
        });
        Site { origin, asked }
    }

    pub fn asked(&self) -> Vec<String> {
        self.asked.lock().unwrap().clone()
    }
}

fn serve(mut stream: TcpStream, answers: &HashMap<String, Answer>, heard: &Mutex<Vec<String>>) {
    let mut lines = BufReader::new(stream.try_clone().unwrap()).lines();
    let first = lines.next().and_then(Result::ok).unwrap_or_default();
    while lines
        .next()
        .and_then(Result::ok)
        .is_some_and(|line| !line.is_empty())
    {}
    let path = first.split(' ').nth(1).unwrap_or_default().to_string();
    heard.lock().unwrap().push(path.clone());
    let head =
        |status: &str, more: &str| format!("HTTP/1.1 {status}\r\nConnection: close\r\n{more}\r\n");
    let sized = |length: usize| head("200 OK", &format!("Content-Length: {length}\r\n"));
    let (head, body, stays) = match answers.get(&path).cloned().unwrap_or(Answer::Status(404)) {
        Answer::Body(body) => (sized(body.len()), body, false),
        Answer::Unsized(body) => (head("200 OK", ""), body, false),
        Answer::Status(status) => (
            head(&format!("{status} No"), "Content-Length: 0\r\n"),
            vec![],
            false,
        ),
        Answer::Redirect(to) => (
            head(
                "302 Found",
                &format!("Location: {to}\r\nContent-Length: 0\r\n"),
            ),
            vec![],
            false,
        ),
        Answer::CutOff(says, body) => (sized(says), body, false),
        Answer::Stalls(body) => (sized(body.len() + 1000), body, true),
    };
    let _ = stream.write_all(head.as_bytes());
    let _ = stream.write_all(&body);
    let _ = stream.flush();
    if stays {
        std::thread::sleep(Duration::from_secs(60));
    }
}

fn at(file: &str) -> String {
    format!("/remotelink-v2.0.0/{file}")
}

fn sum_line(body: &[u8]) -> Answer {
    let sum: String = Sha256::digest(body)
        .iter()
        .map(|byte| format!("{byte:02x}"))
        .collect();
    Answer::Body(format!("{sum}  {FILE}\n").into_bytes())
}

pub fn installer() -> Vec<u8> {
    (0..300_000u32).flat_map(|n| n.to_le_bytes()).collect()
}

/// A mirror and a GitHub that answer so to the installer's address.
pub fn sites(mirror: Answer, github: Answer) -> (Site, Site) {
    let sum = sum_line(&installer());
    (
        Site::new(&[
            (&at(FILE), mirror),
            (&at(&format!("{FILE}.sha256")), Answer::Status(500)),
        ]),
        Site::new(&[(&at(FILE), github), (&at(&format!("{FILE}.sha256")), sum)]),
    )
}

pub fn places(mirror: &Site, github: &Site) -> Places {
    Places {
        checksum: github.origin.clone(),
        files: vec![mirror.origin.clone(), github.origin.clone()],
        https_only: false,
        largest: 2 << 20,
        silence: Duration::from_secs(30),
    }
}

impl Places {
    /// Takes a file of any size.
    pub fn whatever_the_size(mut self) -> Places {
        self.largest = u64::MAX;
        self
    }

    pub fn out_of_reach() -> Places {
        let nowhere = Site {
            origin: "http://127.0.0.1:1".into(),
            asked: Default::default(),
        };
        places(&nowhere, &nowhere)
    }
}

/// What came of a download, the file it wrote and what the window heard.
fn download(places: &Places) -> (Result<Sum, Failure>, Vec<u8>, Vec<Progress>) {
    let dir = tempfile::tempdir().unwrap();
    let to = dir.path().join(FILE);
    let told = Mutex::new(Vec::new());
    let got = places.download("2.0.0", FILE, &to, &Cancel::default(), &|progress| {
        told.lock().unwrap().push(progress)
    });
    (
        got,
        std::fs::read(&to).unwrap_or_default(),
        told.into_inner().unwrap(),
    )
}

#[test]
fn takes_the_file_from_the_mirror_and_its_checksum_from_github() {
    let (mirror, github) = sites(Answer::Body(installer()), Answer::Status(500));
    let (got, file, told) = download(&places(&mirror, &github));
    assert_eq!(got, Ok(Sha256::digest(installer()).into()));
    assert!(file == installer());
    assert_eq!(mirror.asked(), [at(FILE)]);
    assert_eq!(github.asked(), [at(&format!("{FILE}.sha256"))]);
    let total = installer().len() as u64;
    assert!(told.iter().all(|now| now.phase == Phase::Downloading));
    assert_eq!((told[1].received, told[1].total), (0, total));
    assert_eq!(told.last().map(|now| now.received), Some(total));
}

/// As the app has it: off its own thread, but in its runtime.
#[test]
fn a_download_runs_on_a_thread_of_another_runtime() {
    let (mirror, github) = sites(Answer::Body(installer()), Answer::Status(500));
    let places = places(&mirror, &github);
    let app = tokio::runtime::Builder::new_multi_thread()
        .worker_threads(1)
        .enable_all()
        .build()
        .unwrap();
    let got =
        app.block_on(async move { tokio::task::spawn_blocking(move || download(&places).0).await });
    assert!(got.unwrap().is_ok());
}

#[test]
fn takes_the_file_from_github_when_the_mirror_does_not_have_it_right() {
    let mut changed = installer();
    changed[200_000] ^= 1;
    for (what, answer) in [
        ("is down", Answer::Status(503)),
        ("does not have it", Answer::Status(404)),
        ("has another file", Answer::Body(changed)),
        (
            "has a longer file",
            Answer::Body([installer(), vec![0]].concat()),
        ),
        (
            "has part of it",
            Answer::Body(installer()[..500_000].to_vec()),
        ),
        (
            "hangs up",
            Answer::CutOff(installer().len(), installer()[..500_000].to_vec()),
        ),
        (
            "stops answering",
            Answer::Stalls(installer()[..500_000].to_vec()),
        ),
        ("has far too much", Answer::Body(vec![0; 3 << 20])),
        (
            "has far too much and does not say so",
            Answer::Unsized(vec![0; 3 << 20]),
        ),
    ] {
        let stalls = matches!(answer, Answer::Stalls(_));
        let (mirror, github) = sites(answer, Answer::Unsized(installer()));
        let mut places = places(&mirror, &github);
        if stalls {
            places.silence = Duration::from_secs(3);
        }
        let (got, file, _) = download(&places);
        assert!(got.is_ok(), "the mirror {what}: {got:?}");
        assert!(
            file == installer(),
            "the mirror {what}: another file was kept"
        );
        assert_eq!(mirror.asked(), [at(FILE)], "{what}");
    }
}

#[test]
fn a_mirror_that_is_not_there_is_passed_over() {
    let (_, github) = sites(Answer::Status(500), Answer::Body(installer()));
    let mut places = places(&github, &github);
    places.files[0] = "http://127.0.0.1:1".into();
    assert!(download(&places).0.is_ok());
}

#[test]
fn says_what_is_wrong_when_no_place_has_the_file() {
    let other = || Answer::Body(b"another file".to_vec());
    for (mirror, github, failure) in [
        (Answer::Status(503), Answer::Status(500), Failure::Offline),
        (
            Answer::Status(429),
            Answer::CutOff(9, vec![1]),
            Failure::Offline,
        ),
        (Answer::Status(404), Answer::Status(404), Failure::Failed),
        (other(), other(), Failure::CheckFailed),
        (other(), Answer::Status(500), Failure::CheckFailed),
        (Answer::Status(500), other(), Failure::CheckFailed),
    ] {
        let (mirror, github) = sites(mirror, github);
        assert_eq!(download(&places(&mirror, &github)).0, Err(failure));
    }
}

#[test]
fn nothing_is_fetched_without_a_published_checksum() {
    let good = "35df2e912f3509d34005fe85621492b74d9a17b8825607f810f1f6f51afe1609";
    for (answer, failure) in [
        (Answer::Status(404), Failure::ChecksumMissing),
        (Answer::Body(vec![]), Failure::ChecksumMissing),
        (Answer::Body(good.into()), Failure::ChecksumMissing),
        (
            Answer::Body(format!("{good}  another.dmg\n").into()),
            Failure::ChecksumMissing,
        ),
        (
            Answer::Body(format!("{}  {FILE}\n", &good[1..]).into()),
            Failure::ChecksumMissing,
        ),
        (
            Answer::Body(format!("{}g  {FILE}\n", &good[1..]).into()),
            Failure::ChecksumMissing,
        ),
        (Answer::Body(vec![b'a'; 1 << 20]), Failure::ChecksumMissing),
        (Answer::Status(500), Failure::Offline),
    ] {
        let github = Site::new(&[(&at(&format!("{FILE}.sha256")), answer)]);
        let mirror = Site::new(&[(&at(FILE), Answer::Body(installer()))]);
        assert_eq!(download(&places(&mirror, &github)).0, Err(failure));
        assert_eq!(mirror.asked().len() + github.asked().len(), 1);
    }
}

#[test]
fn the_network_is_gone() {
    assert_eq!(download(&Places::out_of_reach()).0, Err(Failure::Offline));
}

#[test]
fn follows_where_github_sends_it_but_only_with_https() {
    let (mirror, github) = sites(Answer::Status(500), Answer::Status(500));
    let elsewhere = Site::new(&[("/file", Answer::Body(installer()))]);
    let sends = Site::new(&[
        (
            &at(FILE),
            Answer::Redirect(format!("{}/file", elsewhere.origin)),
        ),
        (&at(&format!("{FILE}.sha256")), sum_line(&installer())),
    ]);
    assert!(download(&places(&mirror, &sends)).0.is_ok());
    // The real places are asked with https alone, and so is where they send us.
    assert!(Places::published().https_only);
    let mut strict = places(&mirror, &github);
    strict.https_only = true;
    assert_eq!(download(&strict).0, Err(Failure::Offline));
    assert!(github.asked().is_empty());
}

#[test]
fn a_cancelled_download_ends_at_once() {
    let (mirror, github) = sites(Answer::Stalls(installer()), Answer::Body(installer()));
    let mut places = places(&mirror, &github);
    places.silence = Duration::from_secs(50);
    let (dir, cancel) = (tempfile::tempdir().unwrap(), Cancel::default());
    let begun = Instant::now();
    let stops = cancel.clone();
    let got = places.download("2.0.0", FILE, &dir.path().join(FILE), &cancel, &|now| {
        if now.total > 0 {
            stops.cancel();
        }
    });
    assert_eq!(got, Err(Failure::Cancelled));
    // From another thread, while nothing comes; and before it begins.
    let (cancel, to) = (Cancel::default(), dir.path().join("second"));
    let stops = cancel.clone();
    std::thread::spawn(move || {
        std::thread::sleep(Duration::from_millis(300));
        stops.cancel();
    });
    assert_eq!(
        places.download("2.0.0", FILE, &to, &cancel, &|_| {}),
        Err(Failure::Cancelled)
    );
    assert_eq!(
        places.download("2.0.0", FILE, &to, &cancel, &|_| {}),
        Err(Failure::Cancelled)
    );
    assert!(begun.elapsed() < Duration::from_secs(20));
}

/// A disk that is full after this many bytes.
struct Full(usize);

impl Write for Full {
    fn write(&mut self, bytes: &[u8]) -> std::io::Result<usize> {
        if self.0 < bytes.len() {
            return Err(std::io::ErrorKind::StorageFull.into());
        }
        self.0 -= bytes.len();
        Ok(bytes.len())
    }
    fn flush(&mut self) -> std::io::Result<()> {
        Ok(())
    }
}

#[test]
fn a_disk_that_fills_up_ends_it_without_asking_the_next_place() {
    let (mirror, github) = sites(Answer::Body(installer()), Answer::Body(installer()));
    let places = places(&mirror, &github);
    let (dir, client) = (tempfile::tempdir().unwrap(), Client::new());
    let runtime = tokio::runtime::Builder::new_current_thread()
        .enable_all()
        .build()
        .unwrap();
    let address = format!("{}{}", mirror.origin, at(FILE));
    let poured = runtime.block_on(places.pour(
        &client,
        &address,
        &mut Full(700_000),
        &dir.path().join(FILE),
        &|_| {},
    ));
    assert!(matches!(poured, Err(Miss::Here(Failure::DiskFull))));
}

#[test]
fn does_not_write_over_a_file_that_is_there() {
    let (mirror, github) = sites(Answer::Body(installer()), Answer::Body(installer()));
    let dir = tempfile::tempdir().unwrap();
    let to = dir.path().join(FILE);
    std::fs::write(&to, "mine").unwrap();
    let got = places(&mirror, &github).download("2.0.0", FILE, &to, &Cancel::default(), &|_| {});
    assert_eq!(got, Err(Failure::Failed));
    assert_eq!(std::fs::read(&to).unwrap(), b"mine");
}

#[test]
fn reads_the_checksum_of_an_open_file() {
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("file");
    std::fs::write(&path, installer()).unwrap();
    let mut file = File::open(&path).unwrap();
    let wanted: Sum = Sha256::digest(installer()).into();
    assert_eq!(
        (sum_of(&mut file).unwrap(), sum_of(&mut file).unwrap()),
        (wanted, wanted)
    );
}
