//go:build darwin

package loginwindow

import (
	"bufio"
	"bytes"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

// The login window's accounts are found through its accessibility tree
// (CoreFoundation and HIServices through purego): the helper presses the
// owner's account, which shows its password field. Only names, roles and
// labels are read, never a field's value.

const (
	utf8Encoding = 0x08000100 // kCFStringEncodingUTF8
	axSuccess    = 0
	// axLimit bounds a walk of the tree.
	axLimit = 600
	axDepth = 12
)

var ax struct {
	once sync.Once
	err  error

	systemWide func() uintptr
	createApp  func(pid int32) uintptr
	copyAttr   func(element, attribute uintptr, value *uintptr) int32
	perform    func(element, action uintptr) int32
	setAttr    func(element, attribute, value uintptr) int32
	trusted    func() bool
	newString  func(alloc uintptr, text *byte, encoding uint32) uintptr
	length     func(text uintptr) int64
	maxSize    func(length int64, encoding uint32) int64
	getString  func(text uintptr, buffer *byte, size int64, encoding uint32) bool
	typeID     func(ref uintptr) uint64
	stringType func() uint64
	arrayType  func() uint64
	count      func(array uintptr) int64
	at         func(array uintptr, index int64) uintptr
	release    func(ref uintptr)
	retain     func(ref uintptr) uintptr
	equal      func(a, b uintptr) bool

	names map[string]uintptr // CFStrings made once
}

func loadAX() error {
	ax.once.Do(func() { ax.err = loadAXOnce() })
	return ax.err
}

func loadAXOnce() (err error) {
	unavailable := errors.New("the accessibility API is unavailable on this Mac")
	defer func() {
		if recover() != nil {
			err = unavailable
		}
	}()
	libs := map[string]uintptr{}
	for name, path := range map[string]string{
		"cf": "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation",
		"as": "/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices",
	} {
		handle, e := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if e != nil {
			return unavailable
		}
		libs[name] = handle
	}
	fn := func(target any, lib, name string) {
		addr, e := purego.Dlsym(libs[lib], name)
		if e != nil || addr == 0 {
			err = unavailable
			return
		}
		purego.RegisterFunc(target, addr)
	}
	fn(&ax.systemWide, "as", "AXUIElementCreateSystemWide")
	fn(&ax.createApp, "as", "AXUIElementCreateApplication")
	fn(&ax.copyAttr, "as", "AXUIElementCopyAttributeValue")
	fn(&ax.perform, "as", "AXUIElementPerformAction")
	fn(&ax.setAttr, "as", "AXUIElementSetAttributeValue")
	fn(&ax.trusted, "as", "AXIsProcessTrusted")
	fn(&ax.newString, "cf", "CFStringCreateWithCString")
	fn(&ax.length, "cf", "CFStringGetLength")
	fn(&ax.maxSize, "cf", "CFStringGetMaximumSizeForEncoding")
	fn(&ax.getString, "cf", "CFStringGetCString")
	fn(&ax.typeID, "cf", "CFGetTypeID")
	fn(&ax.stringType, "cf", "CFStringGetTypeID")
	fn(&ax.arrayType, "cf", "CFArrayGetTypeID")
	fn(&ax.count, "cf", "CFArrayGetCount")
	fn(&ax.at, "cf", "CFArrayGetValueAtIndex")
	fn(&ax.release, "cf", "CFRelease")
	fn(&ax.retain, "cf", "CFRetain")
	fn(&ax.equal, "cf", "CFEqual")
	ax.names = map[string]uintptr{}
	return err
}

// cfName is a CFString kept for the life of the helper.
func cfName(name string) uintptr {
	if ref, ok := ax.names[name]; ok {
		return ref
	}
	text := append([]byte(name), 0)
	ref := ax.newString(0, &text[0], utf8Encoding)
	ax.names[name] = ref
	return ref
}

func goString(ref uintptr) string {
	if ref == 0 || ax.typeID(ref) != ax.stringType() {
		return ""
	}
	size := ax.maxSize(ax.length(ref), utf8Encoding) + 1
	if size <= 1 || size > 1<<16 {
		return ""
	}
	buffer := make([]byte, size)
	if !ax.getString(ref, &buffer[0], size, utf8Encoding) {
		return ""
	}
	return string(bytes.TrimRight(buffer, "\x00"))
}

// text reads a string attribute.
func text(element uintptr, attribute string) string {
	var value uintptr
	if ax.copyAttr(element, cfName(attribute), &value) != axSuccess || value == 0 {
		return ""
	}
	defer ax.release(value)
	return goString(value)
}

// axNode is what the helper reads of one element.
type axNode struct {
	Depth       int    `json:"depth"`
	Role        string `json:"role,omitempty"`
	Subrole     string `json:"subrole,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Identifier  string `json:"identifier,omitempty"`
}

func readNode(element uintptr, depth int) axNode {
	return axNode{
		Depth:       depth,
		Role:        text(element, "AXRole"),
		Subrole:     text(element, "AXSubrole"),
		Title:       text(element, "AXTitle"),
		Description: text(element, "AXDescription"),
		Identifier:  text(element, "AXIdentifier"),
	}
}

// walk visits element and its descendants, depth first, until visit returns
// true or the limits are reached. It returns whether visit stopped it.
func walk(element uintptr, depth int, seen *int, visit func(uintptr, axNode) bool) bool {
	*seen++
	if *seen > axLimit || depth > axDepth {
		return false
	}
	if visit(element, readNode(element, depth)) {
		return true
	}
	var children uintptr
	if ax.copyAttr(element, cfName("AXChildren"), &children) != axSuccess || children == 0 {
		return false
	}
	defer ax.release(children)
	if ax.typeID(children) != ax.arrayType() {
		return false
	}
	for i := range ax.count(children) {
		child := ax.at(children, i)
		if ax.equal(child, element) {
			continue // SecurityAgent lists itself as its own child
		}
		if walk(child, depth+1, seen, visit) {
			return true
		}
	}
	return false
}

// walkApp walks an application element, its windows and its focused
// element: SecurityAgent reaches its windows only through AXWindows.
func walkApp(app uintptr, visit func(uintptr, axNode) bool) bool {
	seen := 0
	if walk(app, 0, &seen, visit) {
		return true
	}
	var windows uintptr
	if ax.copyAttr(app, cfName("AXWindows"), &windows) == axSuccess && windows != 0 {
		defer ax.release(windows)
		if ax.typeID(windows) == ax.arrayType() {
			for i := range ax.count(windows) {
				if walk(ax.at(windows, i), 1, &seen, visit) {
					return true
				}
			}
		}
	}
	var focused uintptr
	if ax.copyAttr(app, cfName("AXFocusedUIElement"), &focused) == axSuccess && focused != 0 {
		defer ax.release(focused)
		return walk(focused, 1, &seen, visit)
	}
	return false
}

// useFocusedApp is false when this runs in a signed-in session (probe
// commands), where the focused application is that session's, not the
// login window's.
var useFocusedApp = true

// securityAgentUID is the account SecurityAgent runs as. On recent macOS it,
// not loginwindow, draws the login window's accounts and password field.
const securityAgentUID = "92"

// loginWindowApps are the login window's application elements: the focused
// application, every loginwindow process root runs, and SecurityAgent while
// exactly one runs (with more, one may be another session's dialog).
func loginWindowApps() ([]uintptr, error) {
	apps := []uintptr{}
	system := uintptr(0)
	if useFocusedApp {
		system = ax.systemWide()
	}
	if system != 0 {
		var focused uintptr
		if ax.copyAttr(system, cfName("AXFocusedApplication"), &focused) == axSuccess && focused != 0 {
			apps = append(apps, focused)
		}
		ax.release(system)
	}
	out, err := exec.Command("/bin/ps", "-axo", "pid=,uid=,comm=").Output()
	if err != nil && len(apps) == 0 {
		return nil, err
	}
	agents := []int{}
	lines := bufio.NewScanner(bytes.NewReader(out))
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) < 3 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		switch {
		case fields[1] == "0" && strings.HasSuffix(fields[2], "/loginwindow"):
			if app := ax.createApp(int32(pid)); app != 0 {
				apps = append(apps, app)
			}
		case fields[1] == securityAgentUID && strings.HasSuffix(fields[2], "/SecurityAgent"):
			agents = append(agents, pid)
		}
	}
	if len(agents) == 1 {
		if app := ax.createApp(int32(agents[0])); app != 0 {
			apps = append(apps, app)
		}
	}
	if len(apps) == 0 {
		return nil, errors.New("the login window is not running")
	}
	return apps, nil
}

func releaseAll(refs []uintptr) {
	for _, ref := range refs {
		ax.release(ref)
	}
}

// chooseAccount presses the owner's account (isAccount) and returns once
// a password field shows. It fails, and nothing may be typed, when it finds
// no such account or no password field appears.
func chooseAccount(names []string) error {
	if err := loadAX(); err != nil {
		return err
	}
	if !ax.trusted() {
		return errors.New("macOS has not allowed Remote Arc to use Accessibility at the login window")
	}
	apps, err := loginWindowApps()
	if err != nil {
		return err
	}
	defer releaseAll(apps)
	pressed := false
	for _, app := range apps {
		walkApp(app, func(element uintptr, node axNode) bool {
			if !isAccount(node.Title, names) && !isAccount(node.Description, names) {
				return false
			}
			pressed = ax.perform(element, cfName("AXPress")) == axSuccess
			return pressed
		})
		if pressed {
			break
		}
	}
	if !pressed {
		return errors.New("could not find the owner's account on the login window")
	}
	time.Sleep(selectSettle)
	for _, app := range apps {
		if walkApp(app, func(_ uintptr, node axNode) bool {
			return isPasswordField(node.Role, node.Subrole)
		}) {
			return nil
		}
	}
	return errors.New("the owner's password field did not appear on the login window")
}

// dumpLoginWindow lists the login window's elements (probe builds).
func dumpLoginWindow() ([]axNode, bool, error) {
	if err := loadAX(); err != nil {
		return nil, false, err
	}
	apps, err := loginWindowApps()
	if err != nil {
		return nil, ax.trusted(), err
	}
	defer releaseAll(apps)
	nodes := []axNode{}
	for _, app := range apps {
		walkApp(app, func(_ uintptr, node axNode) bool {
			nodes = append(nodes, node)
			return false
		})
	}
	return nodes, ax.trusted(), nil
}

// enterPassword puts password into the login window's password field and
// confirms it, through accessibility: before anyone signs in macOS does not
// let the helper post key events. It fails, entering nothing, unless there
// is exactly one password field.
func enterPassword(password string) error {
	if err := loadAX(); err != nil {
		return err
	}
	if !ax.trusted() {
		return errors.New("macOS has not allowed Remote Arc to use Accessibility at the login window")
	}
	apps, err := loginWindowApps()
	if err != nil {
		return err
	}
	defer releaseAll(apps)
	fields := []uintptr{}
	for _, app := range apps {
		walkApp(app, func(element uintptr, node axNode) bool {
			if !isPasswordField(node.Role, node.Subrole) {
				return false
			}
			for _, known := range fields {
				if ax.equal(known, element) {
					return false // the focused element is also in a window
				}
			}
			fields = append(fields, ax.retain(element))
			return false
		})
	}
	defer releaseAll(fields)
	if len(fields) != 1 {
		return errors.New("the login window does not show exactly one password field")
	}
	raw := append([]byte(password), 0)
	value := ax.newString(0, &raw[0], utf8Encoding)
	clear(raw)
	if value == 0 {
		return errors.New("could not hand the password to the login window")
	}
	defer ax.release(value)
	if ax.setAttr(fields[0], cfName("AXValue"), value) != axSuccess {
		return errors.New("the login window did not take the password")
	}
	if ax.perform(fields[0], cfName("AXConfirm")) != axSuccess {
		return errors.New("the login window did not accept the password")
	}
	return nil
}
