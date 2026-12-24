package netway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// perConnOption is INTERNET_PER_CONN_OPTIONW and perConnList
// INTERNET_PER_CONN_OPTION_LISTW, with which Windows' own dialog writes the
// setting. A change of the registry alone does not reach every reader.
type perConnOption struct {
	option uint32
	value  uintptr
}
type perConnList struct {
	size       uint32
	connection *uint16
	count      uint32
	failed     uint32
	options    *perConnOption
}

var (
	wininet        = windows.NewLazySystemDLL("wininet.dll")
	internetSet    = wininet.NewProc("InternetSetOptionW")
	perConnection  = uintptr(75)
	settingChanged = uintptr(39)
	refresh        = uintptr(37)
)

// enter writes a setting as the person would.
func enter(t *testing.T, s Setting) {
	t.Helper()
	flags := uintptr(1) // PROXY_TYPE_DIRECT
	var texts []*uint16 // Go does not see that the options point to them
	text := func(s string) uintptr {
		p, err := windows.UTF16PtrFromString(s)
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, p)
		return uintptr(unsafe.Pointer(p))
	}
	if s.Proxy != "" {
		flags |= 2
	}
	if s.Script != "" {
		flags |= 4
	}
	options := []perConnOption{{1, flags}, {2, text(s.Proxy)}, {3, text(s.Bypass)}, {4, text(s.Script)}}
	list := perConnList{count: uint32(len(options)), options: &options[0]}
	list.size = uint32(unsafe.Sizeof(list))
	if ok, _, err := internetSet.Call(0, perConnection, uintptr(unsafe.Pointer(&list)), uintptr(list.size)); ok == 0 {
		t.Fatal("the setting could not be written: ", err)
	}
	runtime.KeepAlive(texts)
	internetSet.Call(0, settingChanged, 0, 0)
	internetSet.Call(0, refresh, 0, 0)
}

// ownSettings lets a test write the setting of this user, and puts it back.
func ownSettings(t *testing.T) {
	t.Helper()
	if os.Getenv("CI") == "" && os.Getenv("REMOTEARC_PROXY_SETTINGS_TEST") != "1" {
		t.Skip("changes this user's proxy settings for a moment; set REMOTEARC_PROXY_SETTINGS_TEST=1")
	}
	before, err := readSystem()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { enter(t, before) })
}

func TestReadsWhatWasEnteredInWindows(t *testing.T) {
	ownSettings(t)
	for _, want := range []Setting{
		{Proxy: "127.0.0.1:7890", Bypass: "localhost;127.*;<local>"},
		{Proxy: "http=a.test:1;https=b.test:2"},
		{Script: "http://company.test/proxy.pac"},
		{Proxy: "127.0.0.1:7890", Script: "http://company.test/proxy.pac"},
		{},
	} {
		enter(t, want)
		if got, err := readSystem(); err != nil || got != want {
			t.Errorf("entered %+v and read %+v, %v", want, got, err)
		}
	}
}

func TestWindowsRunsTheScript(t *testing.T) {
	var scripts sync.Map // path → script
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		script, ok := scripts.Load(r.URL.Path)
		if !ok {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		_, _ = io.WriteString(w, script.(string))
	}))
	defer server.Close()
	defer server.CloseClientConnections() // first, for whoever still waits
	ask := func(name, says string, limit time.Duration) ([]string, error) {
		if says != "" {
			scripts.Store("/"+name+".pac", says)
		}
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		// Windows keeps a script it has read, so each has its own address.
		return askWindows(ctx, server.URL+"/"+name+".pac", "https://mcp.remotearc.app/")
	}
	for name, c := range map[string]struct {
		returns string
		want    []string
	}{
		"proxy":    {`"PROXY proxy.test:8080"`, []string{"proxy.test:8080"}},
		"list":     {`"SOCKS s.test:1; PROXY a.test:1; PROXY b.test:2; DIRECT"`, []string{"a.test:1", "b.test:2"}},
		"straight": {`"DIRECT"`, nil},
		"host":     {`(host == "mcp.remotearc.app" && url.substring(0, 6) == "https:") ? "PROXY right.test:3" : "DIRECT"`, []string{"right.test:3"}},
	} {
		got, err := ask(name, "function FindProxyForURL(url, host) { return "+c.returns+"; }", 20*time.Second)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, %v, want %q", name, got, err, c.want)
		}
	}
	if got, err := ask("broken", "this is no script (", 20*time.Second); err == nil {
		t.Errorf("a broken script says %q", got)
	}
	began := time.Now()
	if got, err := ask("slow", "", time.Second); err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Errorf("a server that never answers: %q, %v", got, err)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("it was waited for %v", took)
	}
}
