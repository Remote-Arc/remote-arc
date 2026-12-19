//! Files saved from Arc's chat. The page saves a file it fetched as a `blob:`
//! link; WebView2 on Windows saves it to Downloads and lists it by itself (a
//! handler here would hide that list), but the Mac's web view cancels every
//! download the app does not take. On a Mac the main window takes the page's
//! own files: each goes to Downloads under its own name (wry adds " (2)" when
//! the name is taken), and the page hears when it is saved, since nothing
//! else shows it. Any other download is refused.

use serde::Serialize;
use tauri::webview::DownloadEvent;
use tauri::{Emitter, Runtime, Webview};

/// What the page listens for (src/lib/bridge.ts).
pub const SAVED_EVENT: &str = "download-saved";

#[derive(Clone, Serialize)]
struct Saved {
    url: String,
    success: bool,
}

/// Only a file the page made itself is saved.
fn allowed(url: &str) -> bool {
    url.starts_with("blob:")
}

#[cfg_attr(not(target_os = "macos"), allow(dead_code))]
pub fn on_download<R: Runtime>(webview: Webview<R>, event: DownloadEvent<'_>) -> bool {
    match event {
        // The destination wry suggests is already Downloads.
        DownloadEvent::Requested { url, .. } => allowed(url.as_str()),
        DownloadEvent::Finished { url, success, .. } => {
            let _ = webview.emit(
                SAVED_EVENT,
                Saved {
                    url: url.to_string(),
                    success,
                },
            );
            true
        }
        _ => false,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn saves_only_the_pages_own_files() {
        assert!(allowed(
            "blob:tauri://localhost/5f0c1a2e-8d4b-4c1e-9a7f-3b2d1e0c9f8a"
        ));
        assert!(allowed("blob:http://tauri.localhost/5f0c1a2e"));
        assert!(!allowed(
            "https://agent.remotearc.app/api/arc/attachments/a/content"
        ));
        assert!(!allowed("file:///etc/passwd"));
        assert!(!allowed("data:text/plain,hi"));
    }
}
