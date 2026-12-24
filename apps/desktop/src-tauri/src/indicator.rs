//! The menu bar (tray) shows when Remote Arc's AI is using this computer's
//! screen, mouse and keyboard, whether or not anyone watches it in Live
//! Computer, and pauses the AI from here. lib.rs polls the Agent's status and
//! applies the view below; only what changes is applied.

use crate::agent::DesktopState;
use std::time::Duration;

/// How often the menu bar reads the Agent's status: a local file and a
/// loopback request, so a short interval costs nothing.
pub const POLL: Duration = Duration::from_secs(2);

pub const PAUSE_ID: &str = "pause_ai";

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct TrayView {
    pub tooltip: &'static str,
    /// Text beside the icon (macOS and Linux), only while the AI acts or is paused.
    pub title: Option<&'static str>,
    pub pause_text: &'static str,
    pub pause_enabled: bool,
}

pub fn tray_view(state: Option<DesktopState>) -> TrayView {
    let pause = |enabled| TrayView {
        tooltip: "Remote Arc",
        title: None,
        pause_text: "Pause AI on this screen",
        pause_enabled: enabled,
    };
    match state {
        // No Agent, or one that serves no desktop control.
        None => pause(false),
        Some(DesktopState { paused: true, .. }) => TrayView {
            tooltip: "Remote Arc: AI paused on this screen",
            title: Some("AI paused"),
            pause_text: "Resume AI on this screen",
            pause_enabled: true,
        },
        Some(DesktopState { active: true, .. }) => TrayView {
            tooltip: "Remote Arc: AI is using this computer",
            title: Some("AI"),
            ..pause(true)
        },
        Some(_) => pause(true),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn shows_the_ai_only_while_it_acts_or_is_paused() {
        let idle = tray_view(Some(DesktopState {
            active: false,
            paused: false,
        }));
        assert_eq!(idle.title, None);
        assert_eq!(idle.tooltip, "Remote Arc");
        assert!(idle.pause_enabled, "the AI can be paused before it starts");

        let acting = tray_view(Some(DesktopState {
            active: true,
            paused: false,
        }));
        assert_eq!(acting.title, Some("AI"));
        assert_eq!(acting.tooltip, "Remote Arc: AI is using this computer");
        assert_eq!(acting.pause_text, "Pause AI on this screen");
        assert!(acting.pause_enabled);

        // A paused AI shows as paused even while its last step lingers.
        let paused = tray_view(Some(DesktopState {
            active: true,
            paused: true,
        }));
        assert_eq!(paused.title, Some("AI paused"));
        assert_eq!(paused.tooltip, "Remote Arc: AI paused on this screen");
        assert_eq!(paused.pause_text, "Resume AI on this screen");
        assert!(paused.pause_enabled);
    }

    #[test]
    fn offers_no_pause_without_desktop_control() {
        let none = tray_view(None);
        assert_eq!(none.title, None);
        assert_eq!(none.tooltip, "Remote Arc");
        assert!(!none.pause_enabled);
    }
}
