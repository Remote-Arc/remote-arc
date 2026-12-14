// Package mackeys types on a Mac from this process: CoreGraphics keyboard
// events through purego, one character at a time, so a password is never on
// the clipboard, in a command line or in another process. The desktop
// package types the owner's password into their own lock screen with it, and
// the login window helper (internal/loginwindow) into the login window.
// It is empty on other systems.
package mackeys
