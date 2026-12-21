//! The app's sign-in tokens: kept in the system credential store, never
//! with a password prompt (token-vault/src/lib.rs).

pub use remote_arc_token_vault::{clear, load, save};
