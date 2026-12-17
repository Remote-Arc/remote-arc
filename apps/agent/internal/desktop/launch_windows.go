//go:build windows && (amd64 || arm64)

package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Opening and quitting apps on Windows (launch.go). The installed apps are
// the Start menu's, as Get-StartApps lists them, with the name Windows shows
// in the person's language and the short name its ID carries (Photos for
// 照片). The shell starts them as Start does, through shell:AppsFolder, and
// opens web addresses in the default browser. Quit sends each window the
// close message its own close button sends.

var (
	shell32           = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
	procPostMessageW  = user32.NewProc("PostMessageW")
)

const (
	wmClose      = 0x0010
	swShowNormal = 1
	// COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE, as ShellExecute asks.
	coinitShell = 0x2 | 0x4
)

const startAppsScript = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; Get-StartApps | Select-Object Name, AppID | ConvertTo-Json -Compress`

type startApp struct {
	Name  string
	AppID string
}

func (p *windowsPlatform) InstalledApps() ([]App, error) {
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", startAppsScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("Get-StartApps: %v", err)
	}
	return parseStartApps(out)
}

// parseStartApps reads Get-StartApps' JSON: an array, or one object when
// there is one app.
func parseStartApps(out []byte) ([]App, error) {
	out = []byte(strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff")))
	var list []startApp
	if len(out) > 0 && out[0] == '{' {
		var one startApp
		if err := json.Unmarshal(out, &one); err != nil {
			return nil, err
		}
		list = []startApp{one}
	} else if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	apps := []App{}
	for _, s := range list {
		if s.Name == "" || s.AppID == "" || strings.HasPrefix(strings.ToLower(s.AppID), "http") {
			continue
		}
		app := App{Name: s.Name, ID: s.AppID}
		if short := startAppShortName(s.AppID); short != "" && appKey(short) != appKey(s.Name) {
			app.Aliases = []string{short}
		}
		apps = append(apps, app)
	}
	if len(apps) == 0 {
		return nil, errors.New("the Start menu lists no apps")
	}
	return apps, nil
}

// startAppShortName is the name an app's ID carries: Photos for
// Microsoft.Windows.Photos_8wekyb3d8bbwe!App, notepad++ for a path to
// notepad++.exe, the ID itself when it is one word (Chrome, MSEdge).
func startAppShortName(id string) string {
	if i := strings.Index(id, "!"); i > 0 {
		family := id[:i]
		if j := strings.Index(family, "_"); j > 0 {
			family = family[:j]
		}
		return family[strings.LastIndex(family, ".")+1:]
	}
	if strings.HasSuffix(strings.ToLower(id), ".exe") {
		return strings.TrimSuffix(filepath.Base(strings.ReplaceAll(id, `\`, "/")), filepath.Ext(id))
	}
	if !strings.ContainsAny(id, `\/{}. `) {
		return id
	}
	return ""
}

func (p *windowsPlatform) Launch(app App) error {
	return shellOpen(`shell:AppsFolder\` + app.ID)
}

func (p *windowsPlatform) OpenURL(address string) error {
	return shellOpen(address)
}

// shellOpen asks the shell to open file, as double-clicking it would, on a
// thread of its own set up as ShellExecute needs. The thread ends with it.
func shellOpen(file string) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the goroutine
		procCoInitializeEx.Call(0, coinitShell)
		verb, _ := syscall.UTF16PtrFromString("open")
		target, err := syscall.UTF16PtrFromString(file)
		if err != nil {
			done <- err
			return
		}
		r, _, callErr := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShowNormal)
		if r <= 32 {
			done <- fmt.Errorf("Windows could not open it (code %d): %v", r, callErr)
			return
		}
		done <- nil
	}()
	return <-done
}

// Quit asks each window to close, as its close button does.
func (p *windowsPlatform) Quit(windows []Window) error {
	return p.w.do(func() error {
		for _, w := range windows {
			if ok, _, err := procPostMessageW.Call(w.Handle, wmClose, 0, 0); ok == 0 {
				return fmt.Errorf("Windows did not let Remote Arc close %q (it may run as administrator): %v", w.Title, err)
			}
		}
		return nil
	})
}
