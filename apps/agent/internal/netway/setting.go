package netway

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"path"
	"strconv"
	"strings"
)

// Setting is what the person or their company entered in the system's settings,
// as the system writes it.
type Setting struct {
	Proxy  string // "host:port", or "https=host:port;http=…"
	Bypass string // hosts that go straight, "*" for any text
	Script string // the address of a configuration script
}

// mark tells one setting from another without saying what it is.
func (s Setting) mark() string {
	if s.Proxy == "" && s.Script == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s.Proxy + "\x00" + s.Bypass + "\x00" + s.Script))
	return hex.EncodeToString(sum[:8])
}

func entries(list string) []string {
	return strings.FieldsFunc(list, func(c rune) bool { return c == ';' || c == ' ' || c == '\t' || c == '\n' || c == '\r' })
}

// parseProxies returns the proxies for https in a setting, two at most. An entry
// for another protocol leads nowhere here, nor does one that is spoken to over
// TLS, or that has a password in it.
func parseProxies(list string) []string {
	var general, secure []string
	for _, entry := range entries(list) {
		scheme, address, only := strings.Cut(entry, "=")
		if !only {
			address = entry
		} else if !strings.EqualFold(scheme, "https") {
			continue
		}
		address = proxyAddress(address)
		switch {
		case address == "":
		case only:
			secure = append(secure, address)
		default:
			general = append(general, address)
		}
	}
	if len(secure) == 0 {
		secure = general
	}
	return secure[:min(len(secure), 2)]
}

// proxyAddress is host:port, or "" for what is no proxy that the Agent can use.
func proxyAddress(text string) string {
	if scheme, rest, ok := strings.Cut(text, "://"); ok {
		if !strings.EqualFold(scheme, "http") {
			return ""
		}
		text = rest
	}
	text = strings.TrimSuffix(text, "/")
	host, port, err := net.SplitHostPort(text)
	if err != nil {
		host, port = strings.Trim(text, "[]"), "80"
	}
	if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
		return ""
	}
	if host == "" || strings.ContainsAny(host, "@/\\?#") || strings.Contains(host, ":") && net.ParseIP(host) == nil {
		return ""
	}
	return net.JoinHostPort(host, port)
}

// bypassed reports whether a list of exceptions names host. "<local>" is every
// name without a dot.
func bypassed(list, host string) bool {
	host = strings.ToLower(host)
	for _, entry := range entries(strings.ToLower(list)) {
		if entry == "<local>" {
			if !strings.Contains(host, ".") && !strings.Contains(host, ":") {
				return true
			}
			continue
		}
		if _, rest, ok := strings.Cut(entry, "://"); ok {
			entry = rest
		}
		if name, _, err := net.SplitHostPort(entry); err == nil {
			entry = name
		}
		// "*" is the only sign with a meaning there.
		pattern := strings.NewReplacer(`\`, `\\`, "?", `\?`, "[", `\[`).Replace(entry)
		if match, err := path.Match(pattern, host); err == nil && match {
			return true
		}
	}
	return false
}
