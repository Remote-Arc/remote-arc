//! The app's sign-in tokens, kept in the system credential store (the macOS
//! Keychain, Windows Credential Manager) rather than in the web view's
//! storage. The web side passes an opaque JSON string; nothing here reads it.
//!
//! Opening the app must never ask for the Mac's password. macOS asks when an
//! item's access list does not trust the app reading or changing it, as with
//! an item a differently signed build made. So on a Mac every call runs with
//! the Keychain's prompts turned off, and an item this build cannot read is
//! passed over: it counts as signed out, and tokens go to the next account
//! name rather than over it. Only release builds use the release names, so a
//! test build never makes an item a release cannot read. The store is read
//! once and kept in memory, and a save that changes nothing does not reach it.

use std::sync::Mutex;

const SERVICE: &str = "app.remotearc.desktop";
/// Where earlier builds kept the tokens, and where Windows and Linux still do.
const LEGACY_ACCOUNT: &str = "app-tokens";

/// The account names a build keeps its tokens under, tried in order, and the
/// earlier account it adopts tokens from.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Accounts {
    pub slots: &'static [&'static str],
    pub legacy: Option<&'static str>,
}

/// A Mac release. The later names are for when an item under an earlier one
/// belongs to a build signed another way and cannot be read or replaced.
pub const RELEASE: Accounts = Accounts {
    slots: &["app-tokens-v2", "app-tokens-v3", "app-tokens-v4"],
    legacy: Some(LEGACY_ACCOUNT),
};
/// Every other Mac build: `tauri dev`, ad hoc and test-signed builds. They
/// never read or write a release's items.
pub const LOCAL: Accounts = Accounts {
    slots: &[
        "app-tokens-local",
        "app-tokens-local-2",
        "app-tokens-local-3",
    ],
    legacy: None,
};
/// Credential Manager and the kernel keyring never prompt, so Windows and
/// Linux keep the account they had.
pub const UNPROMPTED: Accounts = Accounts {
    slots: &[LEGACY_ACCOUNT],
    legacy: None,
};

/// `release` when the release workflow built this app
/// (`REMOTE_ARC_KEYCHAIN=release`); `package.sh` checks the mark against
/// the signature before it signs with the Developer ID.
const BUILD: &str = match option_env!("REMOTE_ARC_KEYCHAIN") {
    Some(build) => build,
    None => "local",
};

pub const fn accounts_for(macos: bool, build: &str, debug: bool) -> Accounts {
    if !macos {
        UNPROMPTED
    } else if !debug && is_release(build) {
        RELEASE
    } else {
        LOCAL
    }
}

const fn is_release(build: &str) -> bool {
    let build = build.as_bytes();
    let release = b"release";
    if build.len() != release.len() {
        return false;
    }
    let mut index = 0;
    while index < build.len() {
        if build[index] != release[index] {
            return false;
        }
        index += 1;
    }
    true
}

const ACCOUNTS: Accounts = accounts_for(cfg!(target_os = "macos"), BUILD, cfg!(debug_assertions));

/// Kept in the executable so `package.sh` can tell which names a build uses
/// (`scripts/macos/check-keychain-build.sh`).
static BUILD_MARK: &str = if is_release(BUILD) && !cfg!(debug_assertions) {
    "remote-arc-keychain-accounts:release"
} else {
    "remote-arc-keychain-accounts:local"
};

/// Two tokens and an expiry are well under 1 KB.
const MAX_LEN: usize = 8 * 1024;

/// Why the store did not return a value.
#[derive(Debug, PartialEq)]
pub enum StoreError {
    NoEntry,
    /// The system would have had to ask the person (on a Mac, for the login
    /// password) and was told not to.
    NeedsPrompt,
    Other(String),
}

/// One credential store, every call made without a prompt.
pub trait Store {
    fn get(&self, account: &str) -> Result<String, StoreError>;
    fn set(&self, account: &str, value: &str) -> Result<(), StoreError>;
    fn delete(&self, account: &str) -> Result<(), StoreError>;
}

/// The tokens as this run of the app knows them: `None` until the store
/// has given a definite answer, then what it holds (`Some(None)` when signed
/// out).
pub struct Vault<S: Store> {
    store: S,
    accounts: Accounts,
    cached: Option<Option<String>>,
    /// The slot the tokens were last read from or written to.
    held: Option<usize>,
}

impl<S: Store> Vault<S> {
    pub const fn new(store: S, accounts: Accounts) -> Self {
        Self {
            store,
            accounts,
            cached: None,
            held: None,
        }
    }

    /// The first slot this build can read without a prompt. An item that
    /// needs one is passed over, and signed out is then only for this call:
    /// a locked Keychain answers the same way, and is readable once unlocked.
    pub fn load(&mut self) -> Result<Option<String>, String> {
        if let Some(cached) = &self.cached {
            return Ok(cached.clone());
        }
        let mut definite = true;
        for (slot, account) in self.accounts.slots.iter().enumerate() {
            match self.store.get(account) {
                Ok(value) => {
                    self.held = Some(slot);
                    self.cached = Some(Some(value.clone()));
                    return Ok(Some(value));
                }
                Err(StoreError::NoEntry) => {}
                Err(StoreError::NeedsPrompt) => definite = false,
                Err(StoreError::Other(error)) => return Err(error),
            }
        }
        let loaded = match self.adopt_legacy() {
            Ok(value) => value,
            Err(()) => {
                definite = false;
                None
            }
        };
        if definite || loaded.is_some() {
            self.cached = Some(loaded.clone());
        }
        Ok(loaded)
    }

    /// Tokens an earlier build kept under the legacy account, when this
    /// build can read them without a prompt: moved to a slot, so an update
    /// keeps the person signed in. `Err` when the item needs a prompt.
    fn adopt_legacy(&mut self) -> Result<Option<String>, ()> {
        let Some(legacy) = self.accounts.legacy else {
            return Ok(None);
        };
        let value = match self.store.get(legacy) {
            Ok(value) => value,
            Err(StoreError::NeedsPrompt) => return Err(()),
            Err(_) => return Ok(None),
        };
        if self.write(&value).is_ok() {
            // Read without a prompt, so this build may remove it too.
            let _ = self.store.delete(legacy);
        }
        Ok(Some(value))
    }

    pub fn save(&mut self, value: &str) -> Result<(), String> {
        if value.is_empty() || value.len() > MAX_LEN {
            return Err("TOKENS_INVALID".to_string());
        }
        if matches!(&self.cached, Some(Some(cached)) if cached == value) {
            return Ok(());
        }
        // Forget the copy first: if the write fails, the next read asks the store.
        self.cached = None;
        self.write(value).map_err(describe)?;
        self.cached = Some(Some(value.to_string()));
        Ok(())
    }

    /// Writes the first slot this build can write without a prompt, then
    /// removes the copy it held elsewhere, so a later read finds these tokens.
    fn write(&mut self, value: &str) -> Result<(), StoreError> {
        for (slot, account) in self.accounts.slots.iter().enumerate() {
            match self.store.set(account, value) {
                Ok(()) => {
                    if let Some(held) = self.held.filter(|held| *held != slot) {
                        let _ = self.store.delete(self.accounts.slots[held]);
                    }
                    self.held = Some(slot);
                    return Ok(());
                }
                Err(StoreError::NeedsPrompt) => {}
                Err(error) => return Err(error),
            }
        }
        Err(StoreError::NeedsPrompt)
    }

    pub fn clear(&mut self) -> Result<(), String> {
        self.cached = None;
        for account in self.accounts.slots {
            match self.store.delete(account) {
                // An item this build cannot reach is left alone.
                Ok(()) | Err(StoreError::NoEntry) | Err(StoreError::NeedsPrompt) => {}
                Err(error) => return Err(describe(error)),
            }
        }
        if let Some(legacy) = self.accounts.legacy {
            // So signing out also drops tokens a later launch would adopt.
            let _ = self.store.delete(legacy);
        }
        self.held = None;
        self.cached = Some(None);
        Ok(())
    }
}

fn describe(error: StoreError) -> String {
    match error {
        StoreError::NoEntry => "TOKENS_NOT_FOUND".to_string(),
        StoreError::NeedsPrompt => "TOKENS_STORE_LOCKED".to_string(),
        StoreError::Other(error) => error,
    }
}

/// The system's store through the keyring crate.
pub struct SystemStore;

impl SystemStore {
    fn entry(account: &str) -> Result<keyring::Entry, StoreError> {
        keyring::Entry::new(SERVICE, account).map_err(|error| StoreError::Other(error.to_string()))
    }
}

impl Store for SystemStore {
    fn get(&self, account: &str) -> Result<String, StoreError> {
        let _quiet = quiet()?;
        Self::entry(account)?.get_password().map_err(decode)
    }

    fn set(&self, account: &str, value: &str) -> Result<(), StoreError> {
        let _quiet = quiet()?;
        Self::entry(account)?.set_password(value).map_err(decode)
    }

    fn delete(&self, account: &str) -> Result<(), StoreError> {
        let _quiet = quiet()?;
        Self::entry(account)?.delete_credential().map_err(decode)
    }
}

/// macOS's errSecInteractionNotAllowed: the call needed a prompt.
const INTERACTION_NOT_ALLOWED: i32 = -25308;

fn decode(error: keyring::Error) -> StoreError {
    match error {
        keyring::Error::NoEntry => StoreError::NoEntry,
        error if platform_code(&error) == Some(INTERACTION_NOT_ALLOWED) => StoreError::NeedsPrompt,
        error => StoreError::Other(error.to_string()),
    }
}

#[cfg(target_os = "macos")]
fn platform_code(error: &keyring::Error) -> Option<i32> {
    match error {
        keyring::Error::PlatformFailure(inner) | keyring::Error::NoStorageAccess(inner) => inner
            .downcast_ref::<security_framework::base::Error>()
            .map(|error| error.code()),
        _ => None,
    }
}

#[cfg(not(target_os = "macos"))]
fn platform_code(_: &keyring::Error) -> Option<i32> {
    None
}

/// Turns the Keychain's prompts off until dropped. The setting is the whole
/// process's, so the vault's lock keeps calls from overlapping; nothing else
/// in the app uses the Keychain.
#[cfg(target_os = "macos")]
fn quiet(
) -> Result<security_framework::os::macos::keychain::KeychainUserInteractionLock, StoreError> {
    security_framework::os::macos::keychain::SecKeychain::disable_user_interaction()
        .map_err(|error| StoreError::Other(error.to_string()))
}

/// Credential Manager and the kernel keyring never prompt.
#[cfg(not(target_os = "macos"))]
struct NoPrompts;

#[cfg(not(target_os = "macos"))]
fn quiet() -> Result<NoPrompts, StoreError> {
    Ok(NoPrompts)
}

static VAULT: Mutex<Vault<SystemStore>> = Mutex::new(Vault::new(SystemStore, ACCOUNTS));

fn vault() -> Result<std::sync::MutexGuard<'static, Vault<SystemStore>>, String> {
    // Read on every call, so no linker drops the mark.
    std::hint::black_box(BUILD_MARK);
    VAULT.lock().map_err(|_| "TOKENS_UNAVAILABLE".to_string())
}

pub fn load() -> Result<Option<String>, String> {
    vault()?.load()
}

pub fn save(value: &str) -> Result<(), String> {
    vault()?.save(value)
}

pub fn clear() -> Result<(), String> {
    vault()?.clear()
}

#[cfg(test)]
mod tests;
