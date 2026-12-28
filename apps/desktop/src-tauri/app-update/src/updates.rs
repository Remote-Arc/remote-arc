//! The one update that an app may have on the way.

use crate::{Cancel, Failure};
use std::sync::{Mutex, MutexGuard, PoisonError};

/// `R` is a release that is ready to install.
pub struct Updates<R>(Mutex<State<R>>);

enum State<R> {
    Idle,
    Preparing(Cancel),
    Ready { version: String, release: R },
    Installing,
}

impl<R> Default for Updates<R> {
    fn default() -> Self {
        Updates(Mutex::new(State::Idle))
    }
}

impl<R> Updates<R> {
    fn state(&self) -> MutexGuard<'_, State<R>> {
        self.0.lock().unwrap_or_else(PoisonError::into_inner)
    }

    /// Makes `version` ready with `prepare`. One that is ready already is not
    /// prepared again, and one that is on its way is not disturbed.
    pub fn start(
        &self,
        version: &str,
        prepare: impl FnOnce(&Cancel) -> Result<R, Failure>,
    ) -> Result<(), Failure> {
        let cancel = Cancel::default();
        let replaced = {
            let mut state = self.state();
            match &*state {
                State::Preparing(_) | State::Installing => return Err(Failure::Failed),
                State::Ready { version: ready, .. } if ready == version => return Ok(()),
                State::Ready { .. } | State::Idle => {}
            }
            std::mem::replace(&mut *state, State::Preparing(cancel.clone()))
        };
        drop(replaced);
        // Whatever becomes of `prepare`, the next update can start.
        let ended = Ended(self);
        let release = prepare(&cancel)?;
        let mut state = self.state();
        // It may have been cancelled when nothing listened any more.
        cancel.check()?;
        *state = State::Ready {
            version: version.to_string(),
            release,
        };
        drop(state);
        std::mem::forget(ended);
        Ok(())
    }

    /// Stops what `start` does, or forgets the release that is ready. Dropping
    /// that release, which this answers with, may take a moment.
    pub fn cancel(&self) -> Option<R> {
        let mut state = self.state();
        match &*state {
            State::Preparing(cancel) => cancel.cancel(),
            State::Ready { .. } => {
                if let State::Ready { release, .. } = std::mem::replace(&mut *state, State::Idle) {
                    return Some(release);
                }
            }
            State::Idle | State::Installing => {}
        }
        None
    }

    /// Installs the release that is ready. After a success nothing else can
    /// start: the app is to quit.
    pub fn install(&self, install: impl FnOnce(R) -> Result<(), Failure>) -> Result<(), Failure> {
        let release = {
            let mut state = self.state();
            if !matches!(&*state, State::Ready { .. }) {
                return Err(Failure::Failed);
            }
            match std::mem::replace(&mut *state, State::Installing) {
                State::Ready { release, .. } => release,
                _ => return Err(Failure::Failed),
            }
        };
        let ended = Ended(self);
        install(release)?;
        std::mem::forget(ended);
        Ok(())
    }

    /// Does `work` while no update can start; nothing when one has.
    pub fn when_idle<T>(&self, work: impl FnOnce() -> T) -> Option<T> {
        let state = self.state();
        matches!(&*state, State::Idle).then(work)
    }
}

/// Lets the next update start when this one has come to nothing.
struct Ended<'a, R>(&'a Updates<R>);

impl<R> Drop for Ended<'_, R> {
    fn drop(&mut self) {
        *self.0.state() = State::Idle;
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ready(updates: &Updates<&'static str>) {
        assert_eq!(updates.start("2.0.0", |_| Ok("two")), Ok(()));
    }

    #[test]
    fn a_release_that_is_ready_is_installed_once() {
        let updates = Updates::default();
        assert_eq!(updates.install(|_| Ok(())), Err(Failure::Failed));
        ready(&updates);
        // Asked for again, it is still there; another takes its place.
        assert_eq!(updates.start("2.0.0", |_| panic!("prepared twice")), Ok(()));
        assert_eq!(updates.start("2.0.1", |_| Ok("three")), Ok(()));
        let installed = updates.install(|release| {
            assert_eq!(release, "three");
            assert_eq!(updates.start("2.0.2", |_| Ok("four")), Err(Failure::Failed));
            assert_eq!(updates.cancel(), None);
            Ok(())
        });
        assert_eq!(installed, Ok(()));
        assert_eq!(updates.start("2.0.2", |_| Ok("four")), Err(Failure::Failed));
    }

    #[test]
    fn after_a_failure_it_can_be_tried_again() {
        let updates = Updates::default();
        let failed = updates.start("2.0.0", |_| Err(Failure::Offline));
        assert_eq!(failed, Err(Failure::Offline));
        ready(&updates);
        let failed = updates.install(|_| Err(Failure::NotWritable));
        assert_eq!(failed, Err(Failure::NotWritable));
        assert_eq!(updates.install(|_| Ok(())), Err(Failure::Failed));
        ready(&updates);
        // Also when it ended in a way that nobody thought of.
        assert_eq!(updates.cancel(), Some("two"));
        let panics = std::panic::AssertUnwindSafe(|| updates.start("2.0.0", |_| panic!("oh")));
        assert!(std::panic::catch_unwind(panics).is_err());
        ready(&updates);
    }

    #[test]
    fn one_that_is_on_its_way_can_be_cancelled_but_not_doubled() {
        let updates = Updates::default();
        let ended = updates.start("2.0.0", |cancel| {
            assert_eq!(updates.start("2.0.0", |_| Ok("two")), Err(Failure::Failed));
            assert_eq!(updates.when_idle(|| ()), None);
            assert_eq!(cancel.check(), Ok(()));
            assert_eq!(updates.cancel(), None);
            assert_eq!(cancel.check(), Err(Failure::Cancelled));
            // Nothing listened to that any more.
            Ok("two")
        });
        assert_eq!(ended, Err(Failure::Cancelled));
        assert_eq!(updates.when_idle(|| 1), Some(1));
        ready(&updates);
        assert_eq!(updates.when_idle(|| ()), None);
    }
}
