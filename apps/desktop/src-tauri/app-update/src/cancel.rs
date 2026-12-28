//! Stopping an update that runs on another thread.

use crate::Failure;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;
use tokio::sync::Notify;

#[derive(Clone, Default)]
pub struct Cancel(Arc<State>);

#[derive(Default)]
struct State {
    cancelled: AtomicBool,
    told: Notify,
}

impl Cancel {
    pub fn cancel(&self) {
        self.0.cancelled.store(true, Ordering::SeqCst);
        self.0.told.notify_waiters();
    }

    /// Fails once it is cancelled; for between two steps.
    pub fn check(&self) -> Result<(), Failure> {
        if self.0.cancelled.load(Ordering::SeqCst) {
            Err(Failure::Cancelled)
        } else {
            Ok(())
        }
    }

    /// Ends once it is cancelled; for beside something that takes long.
    pub(crate) async fn cancelled(&self) {
        let told = self.0.told.notified();
        tokio::pin!(told);
        // From here on a cancel is heard, so looking after this misses none.
        told.as_mut().enable();
        if self.check().is_ok() {
            told.await;
        }
    }
}
