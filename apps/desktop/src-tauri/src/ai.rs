//! Starting a new conversation in an AI client that can use Remote Arc: its
//! Mac app when it is installed, otherwise its website.

use std::path::{Path, PathBuf};

pub struct AiClient {
    /// The app bundle's name in /Applications.
    pub app: &'static str,
    /// A new conversation on the web.
    pub web: &'static str,
}

pub fn client(id: &str) -> Option<AiClient> {
    match id {
        "claude" => Some(AiClient {
            app: "Claude",
            web: "https://claude.ai/new",
        }),
        "chatgpt" => Some(AiClient {
            app: "ChatGPT",
            web: "https://chatgpt.com/",
        }),
        _ => None,
    }
}

/// The app bundle in /Applications or ~/Applications, if there is one.
pub fn installed_in(roots: &[PathBuf], app: &str) -> Option<PathBuf> {
    roots
        .iter()
        .map(|root| root.join(format!("{app}.app")))
        .find(|bundle| bundle.is_dir())
}

pub fn app_roots(home: &Path) -> Vec<PathBuf> {
    vec![PathBuf::from("/Applications"), home.join("Applications")]
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn knows_only_the_listed_clients() {
        assert_eq!(
            client("claude").map(|c| c.web),
            Some("https://claude.ai/new")
        );
        assert_eq!(client("chatgpt").map(|c| c.app), Some("ChatGPT"));
        assert!(client("../etc").is_none());
    }

    #[test]
    fn finds_an_app_bundle_in_any_root_and_ignores_plain_files() {
        let base = std::env::temp_dir().join(format!("ra-ai-{}", std::process::id()));
        let system = base.join("system");
        let user = base.join("user");
        std::fs::create_dir_all(user.join("Claude.app")).unwrap();
        std::fs::create_dir_all(&system).unwrap();
        std::fs::write(system.join("ChatGPT.app"), b"not a bundle").unwrap();
        let roots = vec![system.clone(), user.clone()];
        assert_eq!(
            installed_in(&roots, "Claude"),
            Some(user.join("Claude.app"))
        );
        assert_eq!(installed_in(&roots, "ChatGPT"), None);
        std::fs::remove_dir_all(base).unwrap();
    }
}
