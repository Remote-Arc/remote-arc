package systempower

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"
)

// fakeLinux lays out files under a folder standing for "/".
func fakeLinux(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for path, body := range files {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const (
	unitLink  = "/home/sam/.config/systemd/user/default.target.wants/" + agentUnit
	lingering = "/var/lib/systemd/linger/sam"
)

// The Agent starts at sign-in when its user unit is enabled, and comes back
// to Remote Arc after a restart by itself when its user's systemd also starts
// at boot: lingering, or a display manager that signs them in. Neither is
// read without sudo rights or a shutdown program.
func TestLinuxFactsReadWhetherTheAgentComesBack(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		admin bool
		want  linuxFacts
	}{
		{"lingering", map[string]string{"/sbin/shutdown": "", unitLink: "", lingering: ""}, true, linuxFacts{admin: true, atSignIn: true, comesBack: true, shutdown: "/sbin/shutdown"}},
		{"gdm signs in", map[string]string{"/usr/sbin/shutdown": "", unitLink: "", "/etc/gdm3/custom.conf": "[daemon]\nAutomaticLoginEnable=true\nAutomaticLogin=sam\n"}, true, linuxFacts{admin: true, atSignIn: true, comesBack: true, shutdown: "/usr/sbin/shutdown"}},
		{"lightdm drop-in", map[string]string{"/usr/sbin/shutdown": "", unitLink: "", "/etc/lightdm/lightdm.conf.d/50-auto.conf": "[Seat:*]\nautologin-user=sam\n"}, true, linuxFacts{admin: true, atSignIn: true, comesBack: true, shutdown: "/usr/sbin/shutdown"}},
		{"someone else signs in", map[string]string{"/usr/sbin/shutdown": "", unitLink: "", "/etc/sddm.conf": "[Autologin]\nUser=jo\n"}, true, linuxFacts{admin: true, atSignIn: true, shutdown: "/usr/sbin/shutdown"}},
		{"unit not enabled", map[string]string{"/usr/sbin/shutdown": "", lingering: ""}, true, linuxFacts{admin: true, shutdown: "/usr/sbin/shutdown"}},
		{"no shutdown", map[string]string{unitLink: "", lingering: ""}, true, linuxFacts{admin: true}},
		{"not an administrator", map[string]string{"/usr/sbin/shutdown": "", unitLink: "", lingering: ""}, false, linuxFacts{shutdown: "/usr/sbin/shutdown"}},
	}
	for _, c := range cases {
		root := fakeLinux(t, c.files)
		got := readLinuxFacts(linuxSystem{root: root, name: "sam", home: "/home/sam", admin: func() bool { return c.admin }})
		if got != c.want {
			t.Fatalf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	// A folder where a program should be is not one.
	root := fakeLinux(t, map[string]string{"/usr/sbin/shutdown/x": ""})
	if found(root, "/usr/sbin/shutdown") != "" {
		t.Fatal("a folder is not a program")
	}
}

// On this computer: the controller is made, and an account in none of the
// administrator groups is not one.
func TestLinuxControllerReadsThisComputer(t *testing.T) {
	if _, ok := New().(*linuxPower); !ok {
		t.Fatal("Linux gets the sudo controller")
	}
	if inGroup(&user.User{Uid: "4242", Gid: "4242", Username: "nobody-here"}, []string{"no-such-group-here"}) {
		t.Fatal("no group, no rights")
	}
}
