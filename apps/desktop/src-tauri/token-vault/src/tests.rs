//! The vault's rules against a fake store: an item this build cannot read
//! without a prompt is passed over, never written over and never a dead end,
//! tokens move from the legacy account, local builds keep away from a
//! release's items, and the store is read once and written only when the
//! tokens change.

use super::*;
use std::cell::RefCell;
use std::collections::HashMap;

#[derive(Default)]
struct FakeStore {
    items: RefCell<HashMap<String, String>>,
    /// Accounts whose item exists but needs a prompt for any access.
    guarded: RefCell<Vec<String>>,
    calls: RefCell<Vec<String>>,
    fail_set: bool,
}

impl FakeStore {
    fn with(account: &str, value: &str) -> Self {
        let store = Self::default();
        store
            .items
            .borrow_mut()
            .insert(account.into(), value.into());
        store
    }

    fn guard(self, account: &str) -> Self {
        self.guarded.borrow_mut().push(account.into());
        self
    }

    fn unguard(&self) {
        self.guarded.borrow_mut().clear();
    }

    fn calls(&self) -> Vec<String> {
        self.calls.borrow().clone()
    }

    fn value(&self, account: &str) -> Option<String> {
        self.items.borrow().get(account).cloned()
    }

    fn touch(&self, call: &str, account: &str) -> Result<(), StoreError> {
        self.calls.borrow_mut().push(format!("{call} {account}"));
        if self
            .guarded
            .borrow()
            .iter()
            .any(|guarded| guarded == account)
        {
            return Err(StoreError::NeedsPrompt);
        }
        Ok(())
    }
}

impl Store for FakeStore {
    fn get(&self, account: &str) -> Result<String, StoreError> {
        self.touch("get", account)?;
        self.value(account).ok_or(StoreError::NoEntry)
    }

    fn set(&self, account: &str, value: &str) -> Result<(), StoreError> {
        self.touch("set", account)?;
        if self.fail_set {
            return Err(StoreError::Other("write failed".into()));
        }
        self.items.borrow_mut().insert(account.into(), value.into());
        Ok(())
    }

    fn delete(&self, account: &str) -> Result<(), StoreError> {
        self.touch("delete", account)?;
        self.items
            .borrow_mut()
            .remove(account)
            .map(|_| ())
            .ok_or(StoreError::NoEntry)
    }
}

const V2: &str = "app-tokens-v2";
const V3: &str = "app-tokens-v3";
const V4: &str = "app-tokens-v4";
const OLD: &str = "app-tokens";

fn vault(store: FakeStore) -> Vault<FakeStore> {
    Vault::new(store, RELEASE)
}

/// The same store as the next launch of the app sees it.
fn relaunch(vault: Vault<FakeStore>) -> Vault<FakeStore> {
    vault.store.calls.borrow_mut().clear();
    Vault::new(vault.store, RELEASE)
}

fn count(vault: &Vault<FakeStore>, call: &str) -> usize {
    vault
        .store
        .calls()
        .iter()
        .filter(|made| made.starts_with(call))
        .count()
}

#[test]
fn refuses_empty_or_oversized_values_before_touching_the_store() {
    let mut vault = vault(FakeStore::default());
    assert_eq!(vault.save(""), Err("TOKENS_INVALID".to_string()));
    assert_eq!(
        vault.save(&"x".repeat(MAX_LEN + 1)),
        Err("TOKENS_INVALID".to_string())
    );
    assert!(vault.store.calls().is_empty());
}

#[test]
fn reads_the_store_once_and_keeps_the_tokens_in_memory() {
    let mut vault = vault(FakeStore::with(V2, "t1"));
    assert_eq!(vault.load(), Ok(Some("t1".into())));
    assert_eq!(vault.load(), Ok(Some("t1".into())));
    assert_eq!(vault.store.calls(), vec![format!("get {V2}")]);
}

#[test]
fn an_item_another_build_made_is_passed_over_and_signing_in_still_works() {
    // Another build's item under the first name: this build may not read
    // or replace it, and is never asked to.
    let mut vault = vault(FakeStore::with(V2, "theirs").guard(V2));
    assert_eq!(vault.load(), Ok(None));
    vault.save("t1").unwrap();
    assert_eq!(vault.store.value(V3), Some("t1".into()));
    assert_eq!(vault.store.value(V2), Some("theirs".into()));

    // The next launch reads the tokens without a prompt.
    let mut vault = relaunch(vault);
    assert_eq!(vault.load(), Ok(Some("t1".into())));
    vault.save("t2").unwrap();
    assert_eq!(vault.store.value(V3), Some("t2".into()));

    // Signing out removes everything this build can remove.
    vault.clear().unwrap();
    assert_eq!(vault.store.value(V3), None);
    assert_eq!(vault.store.value(V2), Some("theirs".into()));
    assert_eq!(relaunch(vault).load(), Ok(None));
}

#[test]
fn signing_in_fails_without_a_prompt_only_when_no_name_is_usable() {
    let store = FakeStore::default().guard(V2).guard(V3).guard(V4);
    let mut vault = vault(store);
    assert_eq!(vault.save("t1"), Err("TOKENS_STORE_LOCKED".to_string()));
    assert_eq!(count(&vault, "set"), 3);
}

#[test]
fn a_locked_keychain_is_signed_out_only_until_it_unlocks() {
    // A locked Keychain refuses every read the way another build's item does.
    let store = FakeStore::with(V2, "t1")
        .guard(V2)
        .guard(V3)
        .guard(V4)
        .guard(OLD);
    let mut vault = vault(store);
    assert_eq!(vault.load(), Ok(None));
    vault.store.unguard();
    assert_eq!(vault.load(), Ok(Some("t1".into())));
    assert_eq!(vault.load(), Ok(Some("t1".into())));
    assert_eq!(count(&vault, "get"), 5);
}

#[test]
fn an_item_that_needed_a_prompt_is_read_again_on_the_next_load() {
    for account in [V2, OLD] {
        let mut vault = vault(FakeStore::with(account, "t1").guard(account));
        assert_eq!(vault.load(), Ok(None), "{account}");
        vault.store.unguard();
        assert_eq!(vault.load(), Ok(Some("t1".into())), "{account}");
    }
}

#[test]
fn a_save_that_changes_nothing_does_not_reach_the_store() {
    let mut vault = vault(FakeStore::with(V2, "t1"));
    vault.load().unwrap();
    vault.save("t1").unwrap();
    vault.save("t2").unwrap();
    vault.save("t2").unwrap();
    assert_eq!(
        vault.store.calls(),
        vec![format!("get {V2}"), format!("set {V2}")]
    );
    assert_eq!(vault.load(), Ok(Some("t2".into())));
    assert_eq!(vault.store.calls().len(), 2);
}

#[test]
fn a_failed_write_is_reported_and_the_next_read_asks_the_store() {
    let mut store = FakeStore::with(V2, "t1");
    store.fail_set = true;
    let mut vault = vault(store);
    vault.load().unwrap();
    assert_eq!(vault.save("t2"), Err("write failed".to_string()));
    assert_eq!(vault.load(), Ok(Some("t1".into())));
    // A write that failed for another reason does not move to the next name.
    assert_eq!(
        vault.store.calls(),
        vec![
            format!("get {V2}"),
            format!("set {V2}"),
            format!("get {V2}")
        ]
    );
}

#[test]
fn tokens_written_under_an_earlier_name_remove_the_later_copy() {
    // Held under v3; the item under v2 has since gone, so v2 takes them.
    let mut vault = vault(FakeStore::with(V3, "t1"));
    assert_eq!(vault.load(), Ok(Some("t1".into())));
    vault.save("t2").unwrap();
    assert_eq!(vault.store.value(V2), Some("t2".into()));
    assert_eq!(vault.store.value(V3), None);
    assert_eq!(relaunch(vault).load(), Ok(Some("t2".into())));
}

#[test]
fn signing_out_clears_every_name_and_remembers_it() {
    let store = FakeStore::with(V2, "t1");
    for account in [V3, V4, OLD] {
        store
            .items
            .borrow_mut()
            .insert(account.into(), "stale".into());
    }
    let mut vault = vault(store);
    vault.load().unwrap();
    vault.clear().unwrap();
    assert_eq!(vault.load(), Ok(None));
    for account in [V2, V3, V4, OLD] {
        assert_eq!(vault.store.value(account), None, "{account}");
    }
    assert_eq!(count(&vault, "get"), 1);
    // Clearing an empty store is not an error.
    vault.clear().unwrap();
}

#[test]
fn signing_out_leaves_an_unreachable_legacy_item_alone() {
    let mut vault = vault(FakeStore::with(OLD, "old").guard(OLD));
    vault.clear().unwrap();
    assert_eq!(vault.store.value(OLD), Some("old".into()));
}

#[test]
fn readable_legacy_tokens_move_to_the_first_name() {
    let mut vault = vault(FakeStore::with(OLD, "t1"));
    assert_eq!(vault.load(), Ok(Some("t1".into())));
    assert_eq!(vault.store.value(V2), Some("t1".into()));
    assert_eq!(vault.store.value(OLD), None);
    // Moved tokens are not written again when the web side saves them back.
    vault.save("t1").unwrap();
    assert_eq!(count(&vault, "set"), 1);
}

#[test]
fn an_unreadable_legacy_item_is_signed_out_and_never_written_over() {
    let mut vault = vault(FakeStore::with(OLD, "old").guard(OLD));
    assert_eq!(vault.load(), Ok(None));
    vault.save("new").unwrap();
    assert_eq!(vault.store.value(V2), Some("new".into()));
    assert_eq!(vault.store.value(OLD), Some("old".into()));
    assert!(!vault.store.calls().contains(&format!("set {OLD}")));
}

#[test]
fn a_local_build_never_touches_a_releases_items() {
    let store = FakeStore::with(V2, "release");
    store.items.borrow_mut().insert(OLD.into(), "legacy".into());
    let mut vault = Vault::new(store, LOCAL);
    assert_eq!(vault.load(), Ok(None));
    vault.save("local").unwrap();
    vault.clear().unwrap();
    assert_eq!(vault.store.value(V2), Some("release".into()));
    assert_eq!(vault.store.value(OLD), Some("legacy".into()));
    assert!(vault
        .store
        .calls()
        .iter()
        .all(|call| call.ends_with("app-tokens-local") || call.contains("app-tokens-local-")));
}

#[test]
fn only_a_mac_release_build_uses_the_release_names() {
    assert_eq!(accounts_for(true, "release", false), RELEASE);
    assert_eq!(accounts_for(true, "release", true), LOCAL);
    assert_eq!(accounts_for(true, "local", false), LOCAL);
    assert_eq!(accounts_for(true, "", false), LOCAL);
    assert_eq!(accounts_for(true, "releases", false), LOCAL);
    assert_eq!(accounts_for(true, "relaase", false), LOCAL);
    // Windows and Linux keep the account they had, so nobody is signed out.
    assert_eq!(accounts_for(false, "release", false), UNPROMPTED);
    assert_eq!(UNPROMPTED.slots, &[OLD]);
    assert!(LOCAL
        .slots
        .iter()
        .all(|local| !RELEASE.slots.contains(local) && *local != OLD));
    assert_eq!(LOCAL.legacy, None);
    assert_eq!(
        ACCOUNTS,
        accounts_for(cfg!(target_os = "macos"), BUILD, cfg!(debug_assertions))
    );
}

/// The Keychain's refusal to prompt reads as `NeedsPrompt`, and only that.
#[cfg(target_os = "macos")]
#[test]
fn the_keychains_refusal_to_prompt_reads_as_needs_prompt() {
    use security_framework::base::Error;
    let failure = |code| keyring::Error::PlatformFailure(Box::new(Error::from_code(code)));
    assert_eq!(
        decode(failure(INTERACTION_NOT_ALLOWED)),
        StoreError::NeedsPrompt
    );
    assert!(matches!(decode(failure(-25293)), StoreError::Other(_)));
    assert_eq!(decode(keyring::Error::NoEntry), StoreError::NoEntry);
}

/// Prompts are off while a call runs and back on after it.
#[cfg(target_os = "macos")]
#[test]
fn prompts_are_off_only_during_a_call() {
    use security_framework::os::macos::keychain::SecKeychain;
    assert!(SecKeychain::user_interaction_allowed().unwrap());
    {
        let _quiet = quiet().unwrap();
        assert!(!SecKeychain::user_interaction_allowed().unwrap());
    }
    assert!(SecKeychain::user_interaction_allowed().unwrap());
}
