//! Remote Arc's desktop app is about this computer: its Agent, the work it is
//! doing and the approvals it is waiting for, plus Arc chat and shortcuts to
//! AI clients. Everything about other computers stays in the Dashboard and
//! the mobile app.

mod agent;
mod ai;
mod background;
mod downloads;
mod indicator;
mod install;
mod setup;
mod tokens;
mod update;

use remote_arc_agent_log as agent_log;
use tauri::menu::{Menu, MenuItem};
use tauri::tray::{TrayIcon, TrayIconBuilder};
use tauri::webview::PageLoadEvent;
use tauri::Manager;
use tauri_plugin_opener::OpenerExt;

/// Runs work that can wait on the network off the thread that serves the web
/// view: a command without `async` runs on that thread, so a stale control
/// file (Windows takes about two seconds to refuse a closed local port) or a
/// hung Agent would freeze the window on every poll.
async fn off_ui_thread<T: Send + 'static>(
    work: impl FnOnce() -> Result<T, String> + Send + 'static,
) -> Result<T, String> {
    tauri::async_runtime::spawn_blocking(work)
        .await
        .map_err(|error| error.to_string())?
}

#[tauri::command]
async fn agent_status() -> Result<Option<serde_json::Value>, String> {
    off_ui_thread(|| agent::status(&agent::home()?)).await
}

/// The Agent's log on this computer since `cursor` (agent-log/src/lib.rs). It is read
/// here and shown in the window only, never sent anywhere.
#[tauri::command]
async fn agent_log(
    cursor: Option<u64>,
    stamp: Option<String>,
) -> Result<agent_log::LogRead, String> {
    off_ui_thread(move || {
        agent_log::read(
            &agent_log::log_path(&agent::home()?),
            cursor,
            stamp.as_deref(),
        )
    })
    .await
}

/// Whether this computer was ever connected, for the overview's first words.
#[tauri::command]
async fn agent_paired() -> Result<bool, String> {
    off_ui_thread(|| Ok(agent::paired(&agent::home()?))).await
}

#[tauri::command]
async fn agent_stop() -> Result<(), String> {
    off_ui_thread(|| agent::stop(&agent::home()?)).await
}

#[tauri::command]
fn token_load() -> Result<Option<String>, String> {
    tokens::load()
}

#[tauri::command]
fn token_save(value: String) -> Result<(), String> {
    tokens::save(&value)
}

#[tauri::command]
fn token_clear() -> Result<(), String> {
    tokens::clear()
}

/// Which AI clients have a Mac app installed, so the button can say so.
#[tauri::command]
fn ai_installed() -> Vec<&'static str> {
    let Ok(home) = agent::home() else {
        return vec![];
    };
    if !cfg!(target_os = "macos") {
        return vec![];
    }
    let roots = ai::app_roots(&home);
    ["claude", "chatgpt"]
        .into_iter()
        .filter(|id| ai::client(id).is_some_and(|c| ai::installed_in(&roots, c.app).is_some()))
        .collect()
}

/// Opens a new conversation: the Mac app when installed, otherwise the website.
/// Returns "app" or "web".
#[tauri::command]
fn ai_open(app: tauri::AppHandle, id: String) -> Result<&'static str, String> {
    let client = ai::client(&id).ok_or_else(|| "UNKNOWN_CLIENT".to_string())?;
    if cfg!(target_os = "macos") {
        if let Some(bundle) = ai::installed_in(&ai::app_roots(&agent::home()?), client.app) {
            let opened = std::process::Command::new("/usr/bin/open")
                .arg(&bundle)
                .status()
                .map_err(|error| error.to_string())?;
            if opened.success() {
                return Ok("app");
            }
        }
    }
    app.opener()
        .open_url(client.web, None::<&str>)
        .map_err(|error| error.to_string())?;
    Ok("web")
}

/// Whether this app carries the Agent, so it can set this computer up itself.
#[tauri::command]
fn agent_bundled() -> bool {
    setup::bundled_agent().is_some()
}

/// Starts the bundled Agent so it pairs (or, if paired, connects).
#[tauri::command]
fn agent_launch(setup: tauri::State<'_, setup::AgentSetup>) -> Result<(), String> {
    setup.launch()
}

/// Windows: starts the Agent's supervisor again if it should run and does not.
#[tauri::command]
async fn agent_restore_background() -> Result<bool, String> {
    off_ui_thread(|| background::restore(&agent::home()?)).await
}

/// The pairing code the bundled Agent is waiting on, for the app to approve.
#[tauri::command]
fn agent_pairing(setup: tauri::State<'_, setup::AgentSetup>) -> Option<setup::PairingCode> {
    setup.pairing()
}

/// "macos", "windows" or "linux".
#[tauri::command]
fn platform() -> &'static str {
    std::env::consts::OS
}

/// The .app bundle this app runs from, on macOS: where it was installed, or
/// the disk image (/Volumes/...) or the randomized copy macOS runs a
/// quarantined app from (.../AppTranslocation/...). None elsewhere.
#[tauri::command]
fn app_bundle_path() -> Option<String> {
    if !cfg!(target_os = "macos") {
        return None;
    }
    install::current_bundle().map(|path| path.to_string_lossy().into_owned())
}

/// Moves the app from its disk image to /Applications: stops the Agent it
/// started from there, copies itself, quits, then opens the copy and ejects
/// the disk image. Returns only on failure, with the reason.
#[tauri::command]
fn move_to_applications(
    app: tauri::AppHandle,
    setup: tauri::State<'_, setup::AgentSetup>,
) -> Result<(), String> {
    if !cfg!(target_os = "macos") {
        return Err("NOT_MACOS".into());
    }
    let bundle = install::current_bundle().ok_or("NOT_A_BUNDLE")?;
    if !install::on_disk_image(&bundle) {
        return Err("NOT_ON_DISK_IMAGE".into());
    }
    setup.stop_started();
    let target = install::copy_to_applications(&bundle)?;
    install::relaunch_after_exit(&target, &bundle)?;
    app.exit(0);
    Ok(())
}

/// Quits the app.
#[tauri::command]
fn quit(app: tauri::AppHandle) {
    app.exit(0);
}

/// Brings the main window forward, from the tray or from a second launch.
fn show_main(app: &tauri::AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

/// The Agent's desktop state, or None without an Agent or desktop control.
fn desktop_state() -> Option<agent::DesktopState> {
    let home = agent::home().ok()?;
    agent::desktop_state(&agent::status(&home).ok()??)
}

/// Keeps the menu bar in step with the AI on this computer's desktop.
fn watch_desktop(tray: TrayIcon, pause: MenuItem<tauri::Wry>) {
    std::thread::spawn(move || {
        let mut shown = None;
        loop {
            let view = indicator::tray_view(desktop_state());
            if shown.as_ref() != Some(&view) {
                let _ = tray.set_tooltip(Some(view.tooltip));
                let _ = tray.set_title(view.title);
                let _ = pause.set_text(view.pause_text);
                let _ = pause.set_enabled(view.pause_enabled);
                shown = Some(view);
            }
            std::thread::sleep(indicator::POLL);
        }
    });
}

/// Pauses a running AI or resumes a paused one; the next poll shows it.
fn toggle_ai_pause() {
    std::thread::spawn(|| {
        if let (Ok(home), Some(state)) = (agent::home(), desktop_state()) {
            let _ = agent::set_ai_paused(&home, !state.paused);
        }
    });
}

pub fn run() {
    // An update starts this program once more to see the next app in.
    if remote_arc_app_update::hands_over(install::current_bundle) {
        return;
    }
    let mut context = tauri::generate_context!();
    // The name in "About RemoteArc". It comes from `productName`, which stays
    // the name of the app's file (docs/desktop-app.md, "The name macOS and
    // Windows show"). Linux finds the app's own files by it.
    if cfg!(target_os = "macos") {
        context.package_info_mut().name = "RemoteArc".into();
    }
    tauri::Builder::default()
        // First, so that a second launch hands over at once. On Windows and
        // Linux the sign-in callback starts the app again with the URL as an
        // argument; with the deep-link feature this passes it to the running
        // app's onOpenUrl, which holds the sign-in's PKCE verifier.
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            show_main(app)
        }))
        .manage(setup::AgentSetup::default())
        .manage(update::Updates::default())
        .plugin(tauri_plugin_opener::init())
        // Relay is called from Rust, so the web view needs no CORS exception;
        // capabilities/default.json limits it to Remote Arc's own hosts.
        .plugin(tauri_plugin_http::init())
        // Sign-in returns to app.remotearc.desktop://oauth/callback.
        .plugin(tauri_plugin_deep_link::init())
        // The native folder picker for trusted folders on this computer.
        .plugin(tauri_plugin_dialog::init())
        // System notices for what waits on this computer (hooks/use-attention-notices.ts).
        .plugin(tauri_plugin_notification::init())
        .setup(|app| {
            app.manage(update::last_update(app.handle()));
            // The main window is built here from tauri.conf.json (where
            // "create" is false) so that on a Mac it can take the files saved
            // from Arc's chat (downloads.rs).
            let mut config = app
                .config()
                .app
                .windows
                .iter()
                .find(|window| window.label == "main")
                .cloned()
                .ok_or("tauri.conf.json has no main window")?;
            // It opens as large as tauri.conf.json asks, or smaller to fit the
            // screen's usable area, in its middle (window-size).
            let usable = app.primary_monitor().ok().flatten().map(|monitor| {
                let area = monitor
                    .work_area()
                    .size
                    .to_logical::<f64>(monitor.scale_factor());
                remote_arc_window_size::Size {
                    width: area.width,
                    height: area.height,
                }
            });
            let size = remote_arc_window_size::opening_size(
                remote_arc_window_size::Size {
                    width: config.width,
                    height: config.height,
                },
                remote_arc_window_size::Size {
                    width: config.min_width.unwrap_or(config.width),
                    height: config.min_height.unwrap_or(config.height),
                },
                usable,
            );
            config.width = size.width;
            config.height = size.height;
            config.center = true;
            let window = tauri::WebviewWindowBuilder::from_config(app.handle(), &config)?;
            #[cfg(target_os = "macos")]
            let window = window.on_download(downloads::on_download);
            let window = window.on_page_load(|window, page| {
                if matches!(page.event(), PageLoadEvent::Finished) {
                    update::window_is_there(window.app_handle());
                }
            });
            window.build()?;
            // A bundled macOS app registers its URL scheme from Info.plist; a
            // development build on Windows or Linux registers it at start.
            #[cfg(all(debug_assertions, any(windows, target_os = "linux")))]
            {
                use tauri_plugin_deep_link::DeepLinkExt;
                let _ = app.deep_link().register_all();
            }
            if cfg!(windows) {
                std::thread::spawn(setup::delete_old_agents);
            }
            // A menu bar (tray) icon keeps the app one click away, and shows
            // when Remote Arc's AI is using this computer's desktop.
            let open = MenuItem::with_id(app, "open", "Open RemoteArc", true, None::<&str>)?;
            let initial = indicator::tray_view(None);
            let pause = MenuItem::with_id(
                app,
                indicator::PAUSE_ID,
                initial.pause_text,
                initial.pause_enabled,
                None::<&str>,
            )?;
            let quit = MenuItem::with_id(app, "quit", "Quit", true, None::<&str>)?;
            let menu = Menu::with_items(app, &[&open, &pause, &quit])?;
            let mut tray = TrayIconBuilder::with_id("main")
                .tooltip(initial.tooltip)
                .menu(&menu)
                .on_menu_event(|app, event| match event.id.as_ref() {
                    "open" => show_main(app),
                    indicator::PAUSE_ID => toggle_ai_pause(),
                    "quit" => app.exit(0),
                    _ => {}
                });
            if let Some(icon) = app.default_window_icon() {
                tray = tray.icon(icon.clone());
            }
            watch_desktop(tray.build(app)?, pause);
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            agent_status,
            agent_paired,
            agent_log,
            agent_stop,
            platform,
            token_load,
            token_save,
            token_clear,
            ai_installed,
            ai_open,
            agent_bundled,
            agent_launch,
            agent_pairing,
            agent_restore_background,
            app_bundle_path,
            move_to_applications,
            update::update_start,
            update::update_cancel,
            update::update_install,
            update::update_went_back,
            quit
        ])
        .run(context)
        .expect("RemoteArc failed to start");
}
