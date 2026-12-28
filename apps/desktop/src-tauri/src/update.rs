//! The window's commands for the app's own update (app-update/src/lib.rs).

use remote_arc_app_update::{clear_leftovers, last_one_failed, prepare, App, Failure, Ready};
use std::sync::Once;
use std::time::Duration;
use tauri::{AppHandle, Emitter, Manager};

/// What the window listens for while update_start runs: a Progress.
const PROGRESS_EVENT: &str = "update-progress";

pub type Updates = remote_arc_app_update::Updates<Ready>;

/// Gets `version`, checks it and makes it ready beside this app. Answers once
/// it is ready to install, or with a Failure's code.
#[tauri::command]
pub async fn update_start(app: AppHandle, version: String) -> Result<(), String> {
    apart(move || {
        let this = this_app(&app).ok_or(Failure::Failed)?;
        let tell = |progress| {
            let _ = app.emit(PROGRESS_EVENT, progress);
        };
        app.state::<Updates>()
            .start(&version, |cancel| prepare(&this, &version, cancel, &tell))
    })
    .await
}

/// Stops an update_start that runs, which then fails with UPDATE_CANCELLED,
/// and forgets a release that is ready.
#[tauri::command]
pub fn update_cancel(updates: tauri::State<'_, Updates>) {
    if let Some(release) = updates.cancel() {
        // Its files go with it.
        std::thread::spawn(move || drop(release));
    }
}

/// Puts the release that is ready in this app's place, quits and opens it.
/// Returns only on failure; this app then goes on as it was.
#[tauri::command]
pub async fn update_install(app: AppHandle) -> Result<(), String> {
    let installed = app.clone();
    apart(move || installed.state::<Updates>().install(Ready::install)).await?;
    app.exit(0);
    std::future::pending().await
}

/// Runs work that takes long off the thread that serves the web view. The
/// window gets a Failure's code whatever happens.
async fn apart(work: impl FnOnce() -> Result<(), Failure> + Send + 'static) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(work)
        .await
        .unwrap_or(Err(Failure::Failed))
        .map_err(String::from)
}

/// How the last update went, as this app found it when it started.
pub struct LastUpdate {
    failed: bool,
}

pub fn last_update(app: &AppHandle) -> LastUpdate {
    let failed = this_app(app).is_some_and(|this| last_one_failed(&this));
    LastUpdate { failed }
}

/// Whether the app quit for an update that did not take its place: it did not
/// install, or did not open, and this is the version from before.
#[tauri::command]
pub fn update_went_back(last: tauri::State<'_, LastUpdate>) -> bool {
    last.failed
}

/// Deletes what the last update left, once the window is there for the first
/// time. On Windows the installer may still be about to end.
pub fn window_is_there(app: &AppHandle) {
    static FIRST: Once = Once::new();
    let app = app.clone();
    FIRST.call_once(move || {
        std::thread::spawn(move || {
            let Some(this) = this_app(&app) else { return };
            for _ in 0..5 {
                let cleared = app.state::<Updates>().when_idle(|| clear_leftovers(&this));
                if cleared != Some(false) {
                    return;
                }
                std::thread::sleep(Duration::from_secs(3));
            }
        });
    });
}

/// This app, where it is installed. None for one that is not, as in
/// development on a Mac.
fn this_app(app: &AppHandle) -> Option<App> {
    let place = if cfg!(target_os = "macos") {
        crate::install::current_bundle()?
    } else {
        std::env::current_exe().ok()?.parent()?.to_path_buf()
    };
    Some(App {
        version: app.package_info().version.to_string(),
        place,
        scratch: app.path().app_cache_dir().ok()?.join("update"),
    })
}
