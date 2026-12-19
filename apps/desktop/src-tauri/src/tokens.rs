//! The app's sign-in tokens, kept in the system credential store (the macOS
//! Keychain, Windows Credential Manager) rather than in the web view's
//! storage. The web side passes an opaque JSON string; nothing here reads it.

use keyring::{Entry, Error};

const SERVICE: &str = "app.remotearc.desktop";
const ACCOUNT: &str = "app-tokens";
/// Two tokens and an expiry are well under 1 KB.
const MAX_LEN: usize = 8 * 1024;

fn entry() -> Result<Entry, String> {
    Entry::new(SERVICE, ACCOUNT).map_err(|error| error.to_string())
}

pub fn load() -> Result<Option<String>, String> {
    match entry()?.get_password() {
        Ok(value) => Ok(Some(value)),
        Err(Error::NoEntry) => Ok(None),
        Err(error) => Err(error.to_string()),
    }
}

pub fn save(value: &str) -> Result<(), String> {
    if value.is_empty() || value.len() > MAX_LEN {
        return Err("TOKENS_INVALID".to_string());
    }
    entry()?
        .set_password(value)
        .map_err(|error| error.to_string())
}

pub fn clear() -> Result<(), String> {
    match entry()?.delete_credential() {
        Ok(()) | Err(Error::NoEntry) => Ok(()),
        Err(error) => Err(error.to_string()),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn refuses_empty_or_oversized_values_before_touching_the_store() {
        assert_eq!(save(""), Err("TOKENS_INVALID".to_string()));
        assert_eq!(
            save(&"x".repeat(MAX_LEN + 1)),
            Err("TOKENS_INVALID".to_string())
        );
    }
}
