//! The size the app's window opens at. The app does not remember a size, so
//! this is the size every time it opens: the size it wants (tauri.conf.json),
//! made smaller where the screen's usable area (without the taskbar, menu bar
//! or Dock) would not hold it with room to spare for the window's title bar
//! and edges, and never smaller than the smallest size the app allows.
//! All sizes are in logical pixels, as tauri.conf.json gives them.

/// A width and a height, in logical pixels.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Size {
    pub width: f64,
    pub height: f64,
}

/// How much of the usable area the window may take at most: the rest is left
/// for its title bar and edges, and around it.
pub const SHARE_OF_SCREEN: f64 = 0.9;

/// The size to open at: `wanted`, or less to fit within `SHARE_OF_SCREEN` of
/// `usable`, but at least `smallest`. With no screen known, `wanted`.
pub fn opening_size(wanted: Size, smallest: Size, usable: Option<Size>) -> Size {
    let Some(usable) = usable else {
        return wanted;
    };
    let fit =
        |want: f64, least: f64, room: f64| want.min((room * SHARE_OF_SCREEN).floor()).max(least);
    Size {
        width: fit(wanted.width, smallest.width, usable.width),
        height: fit(wanted.height, smallest.height, usable.height),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const WANTED: Size = Size {
        width: 1120.0,
        height: 760.0,
    };
    const SMALLEST: Size = Size {
        width: 680.0,
        height: 540.0,
    };
    const fn screen(width: f64, height: f64) -> Option<Size> {
        Some(Size { width, height })
    }

    #[test]
    fn a_large_screen_gets_the_size_the_app_wants() {
        // 1920×1080 at 100%, without a 48 px taskbar.
        assert_eq!(
            opening_size(WANTED, SMALLEST, screen(1920.0, 1032.0)),
            WANTED
        );
        // A 14" Mac: 1512×982, without the menu bar.
        assert_eq!(
            opening_size(WANTED, SMALLEST, screen(1512.0, 949.0)),
            WANTED
        );
    }

    #[test]
    fn a_small_screen_gets_a_window_that_fits_it() {
        // 1366×768 at 100%, without a 40 px taskbar: 728 high to use.
        let size = opening_size(WANTED, SMALLEST, screen(1366.0, 728.0));
        assert_eq!(
            size,
            Size {
                width: 1120.0,
                height: 655.0
            }
        );
        // 1280×800 at 100%, without the taskbar.
        let size = opening_size(WANTED, SMALLEST, screen(1280.0, 760.0));
        assert_eq!(
            size,
            Size {
                width: 1120.0,
                height: 684.0
            }
        );
        // 1920×1080 at 150% is 1280×720, without the taskbar 1280×688:
        // today's 900×680 and its title bar do not fit it.
        let size = opening_size(WANTED, SMALLEST, screen(1280.0, 688.0));
        assert_eq!(
            size,
            Size {
                width: 1120.0,
                height: 619.0
            }
        );
    }

    #[test]
    fn never_smaller_than_the_smallest_size() {
        let size = opening_size(WANTED, SMALLEST, screen(700.0, 560.0));
        assert_eq!(size, SMALLEST);
    }

    #[test]
    fn with_no_screen_known_the_size_the_app_wants() {
        assert_eq!(opening_size(WANTED, SMALLEST, None), WANTED);
    }
}
