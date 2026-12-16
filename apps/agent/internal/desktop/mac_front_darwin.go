//go:build darwin

package desktop

import (
	"sync"

	"github.com/ebitengine/purego"
)

// What typing from Live Desktop needs to know on a Mac, read in-process so
// a key press never waits for a script: where the keys go (for the
// protected-app check, which windows.js answered in 100 to 160 ms), and
// whether an input method such as Chinese Pinyin is the input source, which
// decides whether the owner's text is typed or pasted. Each falls back to
// the old way, or to pasting, when it cannot be read.
//
// The Accessibility API's focused application was tried for the first and
// left out: on a Mac mini with macOS 27 it answered kAXErrorCannotComplete
// for the Agent's processes whichever app was in front, though they are
// trusted.

var prefs struct {
	once sync.Once
	err  error

	sync      func(app uintptr) bool
	value     func(key, app uintptr) uintptr
	arrayType func() uintptr

	hiToolbox, enabledSources, selectedSources, sourceKind uintptr
}

func loadPrefs() error {
	prefs.once.Do(func() { prefs.err = loadPrefsOnce() })
	return prefs.err
}

func loadPrefsOnce() (err error) {
	if err := loadCG(); err != nil {
		return err
	}
	defer func() {
		// purego panics on a malformed function type; never let that reach the Agent.
		if recover() != nil {
			err = errCG
		}
	}()
	foundation, e := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if e != nil {
		return errCG
	}
	fn := func(target any, name string) {
		addr, e := purego.Dlsym(foundation, name)
		if e != nil || addr == 0 {
			err = errCG
			return
		}
		purego.RegisterFunc(target, addr)
	}
	fn(&prefs.sync, "CFPreferencesAppSynchronize")
	fn(&prefs.value, "CFPreferencesCopyAppValue")
	fn(&prefs.arrayType, "CFArrayGetTypeID")
	if err != nil {
		return err
	}
	for target, name := range map[*uintptr]string{
		&prefs.hiToolbox: "com.apple.HIToolbox", &prefs.enabledSources: "AppleEnabledInputSources",
		&prefs.selectedSources: "AppleSelectedInputSources", &prefs.sourceKind: "InputSourceKind",
	} {
		text := append([]byte(name), 0)
		if *target = cg.newString(0, &text[0], cfUTF8); *target == 0 {
			return errCG
		}
	}
	return nil
}

// KeyboardWindows is the window list with the window keys go to marked in
// front (macKeyboardWindows), read in-process for remoteKeyboardTarget; an
// error sends the caller to Windows, which runs windows.js.
func (p *macPlatform) KeyboardWindows() ([]Window, error) {
	raw, err := cgWindows()
	if err != nil {
		return nil, err
	}
	return macKeyboardWindows(raw), nil
}

// macKeysGoStraight reports whether keys typed now reach the app as they
// are: no input method is enabled, or none is the Mac's input source
// (macKeysGoStraightFrom). The sources are read fresh from the user's
// preferences, which the system keeps up to date as they change. Anything
// it cannot read counts as an input method, so the text is pasted.
func macKeysGoStraight() bool {
	if loadPrefs() != nil {
		return false
	}
	prefs.sync(prefs.hiToolbox)
	return macKeysGoStraightFrom(macSourceKinds(prefs.enabledSources), macSourceKinds(prefs.selectedSources))
}

// macSourceKinds reads the kinds of a list of input sources in
// com.apple.HIToolbox, or nil when it is missing or cannot be read.
func macSourceKinds(key uintptr) []string {
	sources := prefs.value(key, prefs.hiToolbox)
	if sources == 0 {
		return nil
	}
	defer cg.release(sources)
	if cg.typeOf(sources) != prefs.arrayType() {
		return nil
	}
	kinds := []string{}
	for i := range cg.arrayCount(sources) {
		source := cg.arrayAt(sources, i)
		if source == 0 || cg.typeOf(source) != cg.dictType {
			return nil
		}
		value := cg.dictValue(source, prefs.sourceKind)
		if value == 0 || cg.typeOf(value) != cg.stringType {
			return nil
		}
		kind, ok := cgString(value)
		if !ok {
			return nil
		}
		kinds = append(kinds, kind)
	}
	return kinds
}
