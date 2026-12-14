package loginwindow

import (
	"encoding/xml"
	"io"
	"slices"
	"strings"
	"testing"
)

// plistValues reads a flat launchd plist: each key with the text or element
// name of the value after it, and the strings of arrays and dicts in order.
func plistValues(t *testing.T, plist string) map[string][]string {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(plist))
	decoder.Strict = true
	values := map[string][]string{}
	var key, text string
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return values
		}
		if err != nil {
			t.Fatalf("not well-formed XML: %v\n%s", err, plist)
		}
		switch tok := token.(type) {
		case xml.StartElement:
			depth++
			text = ""
			if (tok.Name.Local == "true" || tok.Name.Local == "false") && key != "" {
				values[key] = append(values[key], tok.Name.Local)
			}
		case xml.CharData:
			text += string(tok)
		case xml.EndElement:
			depth--
			switch {
			case tok.Name.Local == "key" && depth == 2:
				key = text
			case tok.Name.Local == "key":
				values[key] = append(values[key], text+"=")
			case tok.Name.Local == "string" || tok.Name.Local == "integer":
				values[key] = append(values[key], text)
			}
		}
	}
}

func TestBeforeLoginDaemonRunsAsTheAccountNeverRoot(t *testing.T) {
	plist := BeforeLoginPlist("/Library/Application Support/RemoteArc/LoginWindow/Remote Arc.app/Contents/MacOS/remotelink", "o'brien & co", "/Users/example <home>", 501)
	values := plistValues(t, plist)
	want := map[string]string{
		"Label":            "app.remotearc.agent.before-login.501",
		"UserName":         "o'brien & co",
		"GroupName":        "staff",
		"SessionCreate":    "true",
		"WorkingDirectory": "/Users/example <home>",
		"RunAtLoad":        "true",
		"KeepAlive":        "true",
	}
	for key, value := range want {
		if got := strings.Join(values[key], ","); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
	if got := strings.Join(values["ProgramArguments"], " | "); got != "/Library/Application Support/RemoteArc/LoginWindow/Remote Arc.app/Contents/MacOS/remotelink | before-login" {
		t.Errorf("ProgramArguments = %q", got)
	}
	env := strings.Join(values["EnvironmentVariables"], ",")
	if !strings.Contains(env, "HOME=,/Users/example <home>") || !strings.Contains(env, "USER=,o'brien & co") {
		t.Errorf("EnvironmentVariables = %q", env)
	}
	// launchd, as root, never opens a file in the account's home for it.
	for _, key := range []string{"StandardOutPath", "StandardErrorPath"} {
		if _, ok := values[key]; ok {
			t.Errorf("%s is set: the command writes its own log as the account", key)
		}
	}
	if BeforeLoginPlistPath(501) != "/Library/LaunchDaemons/app.remotearc.agent.before-login.501.plist" {
		t.Errorf("path %q", BeforeLoginPlistPath(501))
	}
}

// Each account that shares the Mac installs the helper for itself; it
// serves exactly those accounts, and uninstall takes one away.
func TestTheHelperServesOnlyTheAccountsItWasInstalledFor(t *testing.T) {
	config := Config{OwnerUIDs: []int{501}}
	if !config.Serves(501) || config.Serves(502) || config.Serves(0) {
		t.Fatal("the helper serves its owner alone")
	}
	both := config.With(502).With(501)
	if !slices.Equal(both.Owners(), []int{501, 502}) || !both.Serves(502) || both.Serves(503) {
		t.Fatalf("a second account is added once: %v", both.Owners())
	}
	if rest := both.Without(501); rest.Serves(501) || !rest.Serves(502) || len(both.Without(501).Without(502).Owners()) != 0 {
		t.Fatalf("an account is taken away: %v", rest.Owners())
	}
	if (Config{}).Serves(0) || (Config{OwnerUIDs: []int{0, 499}}).Serves(0) || (Config{}).With(0).Serves(0) {
		t.Fatal("never root, nor a system account")
	}
}
