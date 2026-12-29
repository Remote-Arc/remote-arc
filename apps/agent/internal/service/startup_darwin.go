package service

import (
	"errors"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// macOS says what the person chose through SMAppService (ServiceManagement, macOS 13),
// without administrator rights. `launchctl print-disabled` does not: it is another list.

// What SMAppService.status answers. Not registered (0) and not found (3) say nothing
// about the switch.
const (
	loginItemEnabled          = 1
	loginItemRequiresApproval = 2
)

// nativeStartup is nil before macOS 13, which keeps no such switch that it tells of.
func nativeStartup(plist string) *Startup {
	if appService() == 0 {
		return nil
	}
	return &Startup{Off: func() *bool { return loginItemOff(plist) }, Open: openLoginItems}
}

// appService is the SMAppService class, or 0 before macOS 13.
var appService = sync.OnceValue(func() (class objc.ID) {
	defer func() {
		if recover() != nil {
			class = 0
		}
	}()
	for _, name := range []string{"Foundation", "ServiceManagement"} {
		path := "/System/Library/Frameworks/" + name + ".framework/" + name
		if _, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return 0
		}
	}
	return objc.ID(objc.GetClass("SMAppService"))
})

// withAppService calls do with the class, if it answers message. An Objective-C message
// that a class does not know would end the Agent, so it is asked first.
func withAppService(message string, do func(service objc.ID, selector objc.SEL)) (done bool) {
	defer func() {
		if recover() != nil {
			done = false
		}
	}()
	service, selector := appService(), objc.RegisterName(message)
	if service == 0 || !objc.Send[bool](service, objc.RegisterName("respondsToSelector:"), selector) {
		return false
	}
	// What the calls make is released with the pool, which belongs to one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	do(service, selector)
	return true
}

func loginItemOff(plist string) *bool {
	status := 0
	withAppService("statusForLegacyURL:", func(service objc.ID, selector objc.SEL) {
		path := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), plist)
		url := objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("fileURLWithPath:"), path)
		status = objc.Send[int](service, selector, url)
	})
	switch status {
	case loginItemEnabled, loginItemRequiresApproval:
		off := status == loginItemRequiresApproval
		return &off
	}
	return nil
}

func openLoginItems() error {
	if !withAppService("openSystemSettingsLoginItems", func(service objc.ID, selector objc.SEL) {
		service.Send(selector)
	}) {
		return errors.New("STARTUP_SETTINGS_UNSUPPORTED: this macOS has no such setting")
	}
	return nil
}
