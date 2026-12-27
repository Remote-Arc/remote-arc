package netway

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winHTTP             = windows.NewLazySystemDLL("winhttp.dll")
	winHTTPUserProxy    = winHTTP.NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	winHTTPOpen         = winHTTP.NewProc("WinHttpOpen")
	winHTTPClose        = winHTTP.NewProc("WinHttpCloseHandle")
	winHTTPOnStatus     = winHTTP.NewProc("WinHttpSetStatusCallback")
	winHTTPNewResolver  = winHTTP.NewProc("WinHttpCreateProxyResolver")
	winHTTPProxyForURL  = winHTTP.NewProc("WinHttpGetProxyForUrlEx")
	winHTTPProxyResult  = winHTTP.NewProc("WinHttpGetProxyResult")
	winHTTPFreeResult   = winHTTP.NewProc("WinHttpFreeProxyResult")
	kernel32GlobalFree  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
	errNoWord           = errors.New("the configuration script gave no answer")
	errResolverNotReady = errors.New("Windows could not ask the configuration script")
)

// From winhttp.h.
const (
	accessNoProxy        = 1
	flagAsync            = 0x10000000
	statusRequestError   = 0x00200000
	statusProxyComplete  = 0x01000000
	autoProxyConfigURL   = 2
	schemeHTTP           = 1
	invalidStatusHandler = ^uintptr(0)
)

// userProxyConfig is WINHTTP_CURRENT_USER_IE_PROXY_CONFIG.
type userProxyConfig struct {
	autoDetect    int32
	autoConfigURL *uint16
	proxy         *uint16
	bypass        *uint16
}

// readSystem is the user's setting, for whichever connection is in use. That
// Windows should look for a proxy by itself (autoDetect) is left alone: every
// computer would search its network before each connection, and on a public one
// anybody can answer.
func readSystem() (Setting, error) {
	if err := winHTTPUserProxy.Find(); err != nil {
		return Setting{}, err
	}
	var config userProxyConfig
	if ok, _, err := winHTTPUserProxy.Call(uintptr(unsafe.Pointer(&config))); ok == 0 {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return Setting{}, nil // nothing was ever entered
		}
		return Setting{}, err
	}
	take := func(text *uint16) string {
		if text == nil {
			return ""
		}
		defer kernel32GlobalFree.Call(uintptr(unsafe.Pointer(text)))
		return windows.UTF16PtrToString(text)
	}
	return Setting{Proxy: take(config.proxy), Bypass: take(config.bypass), Script: take(config.autoConfigURL)}, nil
}

// autoProxyOptions is WINHTTP_AUTOPROXY_OPTIONS. Without autoLogon, Windows does
// not sign in to the server that has the script.
type autoProxyOptions struct {
	flags, detect uint32
	configURL     *uint16
	reserved      uintptr
	reserved2     uint32
	autoLogon     int32
}

// proxyResult is WINHTTP_PROXY_RESULT, and proxyResultEntry an entry of it.
type proxyResult struct {
	count   uint32
	entries *proxyResultEntry
}

type proxyResultEntry struct {
	isProxy, bypass int32
	scheme          int32
	proxy           *uint16
	port            uint16
}

// question is one that Windows still has to answer. Windows may read its texts
// until then, so it stays in questions until the answer comes, also when nobody
// waits for that any more.
type question struct {
	target  *uint16
	options autoProxyOptions
	done    chan bool // whether there is a result
}

var (
	questions    sync.Map // id → *question
	questionID   atomic.Uintptr
	onStatusOnce = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(func(_, id, status, _, _ uintptr) uintptr {
			if status == statusProxyComplete || status == statusRequestError {
				if asked, ok := questions.LoadAndDelete(id); ok {
					asked.(*question).done <- status == statusProxyComplete
				}
			}
			return 0
		})
	})
)

// askWindows has the script run by Windows' own service. Of the functions for
// it, WinHttpGetProxyForUrlEx is the one that "always executes out-of-process";
// the older WinHttpGetProxyForUrl can fall back to running it in here.
func askWindows(ctx context.Context, script, target string) ([]string, error) {
	if err := winHTTPProxyForURL.Find(); err != nil {
		return nil, err
	}
	scriptText, err := windows.UTF16PtrFromString(script)
	if err != nil {
		return nil, err
	}
	targetText, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return nil, err
	}
	session, _, err := winHTTPOpen.Call(0, accessNoProxy, 0, 0, flagAsync)
	if session == 0 {
		return nil, err
	}
	defer winHTTPClose.Call(session)
	if before, _, err := winHTTPOnStatus.Call(session, onStatusOnce(), statusRequestError|statusProxyComplete, 0); before == invalidStatusHandler {
		return nil, err
	}
	var resolver uintptr
	if code, _, _ := winHTTPNewResolver.Call(session, uintptr(unsafe.Pointer(&resolver))); code != 0 {
		return nil, errResolverNotReady
	}
	// Closing it is also how a question that takes too long is taken back.
	defer winHTTPClose.Call(resolver)

	asked := &question{target: targetText, options: autoProxyOptions{flags: autoProxyConfigURL, configURL: scriptText}, done: make(chan bool, 1)}
	id := questionID.Add(1)
	questions.Store(id, asked)
	if code, _, _ := winHTTPProxyForURL.Call(resolver, uintptr(unsafe.Pointer(asked.target)), uintptr(unsafe.Pointer(&asked.options)), id); syscall.Errno(code) != windows.ERROR_IO_PENDING {
		questions.Delete(id)
		return nil, errNoWord
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case ok := <-asked.done:
		if !ok {
			return nil, errNoWord
		}
	}
	var result proxyResult
	if code, _, _ := winHTTPProxyResult.Call(resolver, uintptr(unsafe.Pointer(&result))); code != 0 {
		return nil, errNoWord
	}
	defer winHTTPFreeResult.Call(uintptr(unsafe.Pointer(&result)))
	var proxies []string
	for _, entry := range unsafe.Slice(result.entries, result.count) {
		if entry.isProxy == 0 {
			break // from here on it says to go straight
		}
		if entry.scheme != schemeHTTP || entry.proxy == nil {
			continue
		}
		host := net.JoinHostPort(windows.UTF16PtrToString(entry.proxy), strconv.Itoa(int(entry.port)))
		if host = proxyAddress(host); host != "" && len(proxies) < 2 {
			proxies = append(proxies, host)
		}
	}
	return proxies, nil
}
