package netway

import (
	"slices"
	"testing"
)

func TestReadsTheProxyAsWindowsWritesIt(t *testing.T) {
	for list, want := range map[string][]string{
		"127.0.0.1:7890":                       {"127.0.0.1:7890"},
		"proxy":                                {"proxy:80"},
		"http://proxy.corp:3128/":              {"proxy.corp:3128"},
		"http=a:1;https=b:2;ftp=c:3;socks=d:4": {"b:2"},
		"http=a:1 https=http://b:2":            {"b:2"},
		"HTTPS=b:2":                            {"b:2"},
		"http=a:1":                             nil,
		"socks=d:4":                            nil,
		"https=https://b:2":                    nil,
		"a:1;b:2;c:3":                          {"a:1", "b:2"},
		"[::1]:8080":                           {"[::1]:8080"},
		"user:secret@proxy:1":                  nil,
		"proxy:port":                           nil,
		" ; ":                                  nil,
		"":                                     nil,
	} {
		if got := parseProxies(list); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", list, got, want)
		}
	}
}

func TestReadsTheExceptionsAsWindowsWritesThem(t *testing.T) {
	for _, c := range []struct {
		list, host string
		want       bool
	}{
		{"*.remotearc.app", "mcp.remotearc.app", true},
		{"*.remotearc.app", "remotearc.app", false},
		{"remotearc.app", "remotearc.app", true},
		{"remotearc.app", "mcp.remotearc.app", false},
		{"localhost;127.*;<local>", "mcp.remotearc.app", false},
		{"localhost;127.*;<local>", "nas", true},
		{"10.*;192.168.*", "192.168.1.4", true},
		{"other.test MCP.RemoteArc.app", "mcp.remotearc.app", true},
		{"https://mcp.remotearc.app:443", "mcp.remotearc.app", true},
		{"*", "mcp.remotearc.app", true},
		{"mcp*app", "mcp.remotearc.app", true},
		{"mcp.*.com", "mcp.remotearc.app", false},
		{"", "mcp.remotearc.app", false},
		{"<-loopback>", "mcp.remotearc.app", false},
	} {
		if got := bypassed(c.list, c.host); got != c.want {
			t.Errorf("%q for %s: %v", c.list, c.host, got)
		}
	}
}
