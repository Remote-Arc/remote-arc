package power

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeHelper struct{ stopped int }

func (h *fakeHelper) Stop() { h.stopped++ }
func TestOSHelpersLeaseExpiryRenewalAndDisconnectCleanup(t *testing.T) {
	for _, platform := range []string{"windows", "darwin", "linux"} {
		t.Run(platform, func(t *testing.T) {
			m := New()
			defer m.Close()
			m.Platform = platform
			now := time.Now()
			m.Now = func() time.Time { return now }
			h := &fakeHelper{}
			launches := 0
			m.Launch = func(command string, args []string) (Helper, error) {
				launches++
				if platform == "windows" && (!strings.Contains(strings.Join(args, " "), "SetThreadExecutionState") || command != "powershell.exe") {
					t.Fatal("windows helper missing")
				}
				return h, nil
			}
			if s, e := m.Set("task", 180); e != nil || s["active"] != true {
				t.Fatal(e)
			}
			if _, e := m.Set("task", 181); e == nil {
				t.Fatal("overlong lease accepted")
			}
			now = now.Add(130 * time.Second)
			if _, e := m.Set("task", 180); e != nil || launches != 2 || h.stopped != 1 {
				t.Fatal("helper did not renew", e)
			}
			now = now.Add(181 * time.Second)
			if s := m.Status(); s["active"] != false || s["leased_tasks"] != 0 {
				t.Fatal("expired lease remained")
			}
			m.Set("task", 1)
			m.Close()
			if h.stopped != 3 {
				t.Fatal("disconnect left helper alive")
			}
		})
	}
}
func TestHelperFailureAndUnsupportedPlatform(t *testing.T) {
	m := New()
	defer m.Close()
	m.Platform = "linux"
	m.Launch = func(string, []string) (Helper, error) { return nil, errors.New("unavailable") }
	if _, e := m.Set("task", 120); e == nil {
		t.Fatal("failure swallowed")
	}
	if m.Status()["active"] != false {
		t.Fatal("failed helper marked active")
	}
	m.Platform = "unsupported"
	if s, e := m.Set("task", 0); e != nil || s["supported"] != false {
		t.Fatal("unsupported status", e)
	}
}
func TestDarwinAuthorizedLeaseRequestsSystemProtectionAndReleasesIt(t *testing.T) {
	m := New()
	defer m.Close()
	m.Platform = "darwin"
	h := &fakeHelper{}
	launches := 0
	m.Launch = func(command string, args []string) (Helper, error) {
		launches++
		if command != "caffeinate" {
			t.Fatalf("unexpected power helper %q", command)
		}
		flags := " " + strings.Join(args, " ") + " "
		if !strings.Contains(flags, " -s ") {
			t.Fatal("Darwin task lease did not request system sleep protection on AC")
		}
		if !strings.Contains(flags, " -i ") || !strings.Contains(flags, " -t ") {
			t.Fatal("task protection must retain a bounded idle-sleep lease")
		}
		if strings.Contains(flags, " -d ") || strings.Contains(flags, " -u ") {
			t.Fatal("task protection must not force the display awake")
		}
		return h, nil
	}
	if launches != 0 {
		t.Fatal("power helper started without a task lease")
	}
	if status, err := m.Set("authorized-task", 120); err != nil || status["active"] != true || launches != 1 {
		t.Fatal("authorized task did not acquire protection", status, err)
	}
	if _, err := m.Set("authorized-task", 120); err != nil || launches != 1 {
		t.Fatal("duplicate renewal launched another helper", err)
	}
	if status, err := m.Set("authorized-task", 0); err != nil || status["active"] != false || status["leased_tasks"] != 0 || h.stopped != 1 {
		t.Fatal("ending the task left sleep protection enabled", status, err)
	}
}

func TestReleaseEndsEveryLeaseAndTakesNewOnes(t *testing.T) {
	m := New()
	defer m.Close()
	helper := &recorder{}
	m.Platform, m.Launch = "linux", func(string, []string) (Helper, error) { return helper, nil }
	for _, id := range []string{"one", "two"} {
		if _, err := m.Set(id, 120); err != nil {
			t.Fatal(err)
		}
	}
	m.Release()
	if s := m.Status(); s["active"] != false || s["leased_tasks"] != 0 || helper.stops != 1 {
		t.Fatal(s, helper.stops)
	}
	if s, err := m.Set("three", 120); err != nil || s["active"] != true {
		t.Fatal(s, err)
	}
}

type recorder struct{ stops int }

func (r *recorder) Stop() { r.stops++ }
