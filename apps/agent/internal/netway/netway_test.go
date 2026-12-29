package netway

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

const fine = "200 OK service GET "

// expect makes a request and then the main connection, and checks what was
// dialled for each and which way the main one went.
func (w *world) expect(r *Router, asked string, way Way) {
	w.t.Helper()
	w.asked()
	if got, err := w.get(r, "GET", nil); got != fine {
		w.t.Fatalf("the request: %q, %v", got, err)
	}
	if got := w.asked(); got != asked {
		w.t.Fatalf("the request dialled %q, want %q", got, asked)
	}
	line, err := w.line(r)
	if err != nil {
		w.t.Fatal(err)
	}
	if line.Way() != way {
		w.t.Fatalf("the main connection went %q, want %q", line.Way(), way)
	}
}

func quicker(t *testing.T, limit time.Duration) {
	usual, script := patience, scriptLimit
	t.Cleanup(func() { patience, scriptLimit = usual, script })
	patience, scriptLimit = limit, limit
}

// quickerScripts shortens only how long a script may take: a way that works
// keeps its usual time, however slow the computer.
func quickerScripts(t *testing.T, limit time.Duration) {
	usual := scriptLimit
	t.Cleanup(func() { scriptLimit = usual })
	scriptLimit = limit
}

func TestTheProxyInTheSettingsIsUsed(t *testing.T) {
	w := newWorld(t)
	w.setting.Proxy = proxy
	w.serve(proxy, w.passesOn)
	r := w.router()
	w.expect(r, proxy, System)
	if got := w.asked(); got != proxy {
		t.Fatalf("the main connection dialled %q", got)
	}
	if got := strings.Join(w.logged, "\n"); !strings.Contains(got, "through the proxy") || strings.Contains(got, "proxy.test") {
		t.Fatalf("logged %q", got)
	}
}

// Without a setting nothing here has a hand in the connection, which is how it
// is on every Mac and on Linux.
func TestWithoutASettingNothingChanges(t *testing.T) {
	w := newWorld(t)
	other := w.router()
	other.Read = nil
	for name, r := range map[string]*Router{"empty": w.router(), "another system": other, "none": nil} {
		if line := r.Line(context.Background(), service); line.DialTLS(w.dial) != nil || line.Way() != Direct {
			t.Fatalf("%s: the main connection is changed", name)
		}
		if got, err := w.get(r, "GET", nil); got != fine {
			t.Fatalf("%s: %q, %v", name, got, err)
		}
	}
	if len(w.logged) > 0 {
		t.Fatalf("logged %q", w.logged)
	}
}

func TestAProxyThatDoesNotHelpIsLeftAtOnce(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(*world)
		says   string
	}{
		"refuses the connection": {func(*world) {}, "did not answer"},
		"asks for a sign-in":     {func(w *world) { w.serve(proxy, says("407 Proxy Authentication Required")) }, "sign-in"},
		"refuses the address":    {func(w *world) { w.serve(proxy, says("403 Forbidden")) }, "refused"},
		"is no proxy":            {func(w *world) { w.serve(proxy, says("200 OK\r\nContent-Length: 5\r\n\r\nhello")) }, "did not answer"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.setting.Proxy = proxy
			c.answer(w)
			r := w.router()
			began := time.Now()
			w.expect(r, proxy+" "+service, Direct)
			if took := time.Since(began); took > 2*time.Second {
				t.Fatalf("it took %v", took)
			}
			// So does the main connection when it is the one that finds out.
			w.asked()
			if line, err := w.line(w.router()); err != nil || line.Way() != Direct || w.asked() != proxy+" "+service {
				t.Fatalf("the main connection went %q, %v", line.Way(), err)
			}
			w.set(func() { w.logged = nil })
			r = w.router()
			w.expect(r, proxy+" "+service, Direct)
			// The way that worked is the first from then on.
			w.expect(r, service, Direct)
			if got := strings.Join(w.logged, "\n"); strings.Count(got, "\n") != 0 || !strings.Contains(got, c.says) || strings.Contains(got, ".test") {
				t.Fatalf("logged %q", got)
			}
		})
	}
}

func TestAProxyThatSaysNothingCostsAFewSeconds(t *testing.T) {
	if patience > 5*time.Second || scriptLimit > 3*time.Second {
		t.Fatalf("a proxy may cost %v and a script %v", patience, scriptLimit)
	}
	quicker(t, 200*time.Millisecond)
	for name, silence := range map[string]func(*world){
		"no answer to CONNECT": func(w *world) { w.silent[proxy] = true },
		"nothing after it": func(w *world) {
			w.serve(proxy, func(conn net.Conn, _ string) {
				_, _ = io.WriteString(conn, connected)
				_, _ = io.Copy(io.Discard, conn)
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.setting.Proxy = proxy
			silence(w)
			began := time.Now()
			w.expect(w.router(), proxy+" "+service, Direct)
			if took := time.Since(began); took < patience || took > 2*time.Second {
				t.Fatalf("it took %v", took)
			}
		})
	}
}

// A company's proxy may answer in our place. The Agent takes a 401 or 403 from
// the service as the end of this computer's pairing, so it must know who spoke.
func TestAnAnswerOfTheProxysOwnDoesNotCount(t *testing.T) {
	for _, status := range []int{0, 401, 403, 451, 502} {
		w := newWorld(t)
		w.setting.Proxy = proxy
		w.serve(proxy, w.inspects(status))
		if got, err := w.get(w.router(), "GET", nil); got != fine {
			t.Fatalf("%d: %q, %v", status, got, err)
		}
		// When there is no other way, it is a failed request and no answer.
		w.set(func() { delete(w.names, service) })
		if got, err := w.get(w.router(), "GET", nil); err == nil {
			t.Fatalf("%d: the proxy's words were taken for the service's: %q", status, got)
		}
	}
	w := newWorld(t)
	w.setting.Proxy = proxy
	w.serve(proxy, w.passesOn)
	r := w.router()
	line, err := w.line(r)
	if err != nil {
		t.Fatal(err)
	}
	own, other := &http.Response{StatusCode: 403, Header: http.Header{"Cf-Ray": {"1"}}}, &http.Response{StatusCode: 403}
	if !line.Believe(own) || line.Believe(other) {
		t.Fatal("the main connection cannot tell who refused it")
	}
	// It goes the other way next, and there everything is the service's word.
	w.asked()
	if line, err = w.line(r); err != nil || line.Way() != Direct || !line.Believe(other) {
		t.Fatalf("then it went %q, %v", line.Way(), err)
	}
}

// A request is never made twice when it may have arrived the first time.
func TestWhatMayHaveArrivedIsNotSentAgain(t *testing.T) {
	w := newWorld(t)
	w.setting.Proxy = proxy
	if got, err := w.get(w.router(), "POST", strings.NewReader("once")); got != "200 OK service POST once" {
		t.Fatalf("a proxy that is not there: %q, %v", got, err)
	}
	w.serve(proxy, w.inspects(403)) // answered before it was passed on
	if got, err := w.get(w.router(), "POST", strings.NewReader("once")); got != "200 OK service POST once" {
		t.Fatalf("a proxy that forbids it: %q, %v", got, err)
	}
	r := w.router()
	for _, status := range []int{0, 504} { // it may have been passed on
		w.serve(proxy, w.inspects(status))
		r = w.router()
		w.asked()
		if got, err := w.get(r, "POST", strings.NewReader("once")); err == nil || w.asked() != proxy {
			t.Fatalf("a proxy that gave up on it, %d: %q", status, got)
		}
		w.expect(r, service, Direct)
	}
	// A file that is read as it goes out cannot be read again. The next try,
	// which the transfer makes itself, goes the other way.
	w = newWorld(t)
	w.setting.Proxy = proxy
	r = w.router()
	stream := func() io.Reader { return io.MultiReader(strings.NewReader("fi"), strings.NewReader("le")) }
	if got, err := w.get(r, "PUT", stream()); err == nil {
		t.Fatalf("a body that was half read went out: %q", got)
	}
	if got, err := w.get(r, "PUT", stream()); got != "200 OK service PUT file" {
		t.Fatalf("the next try: %q, %v", got, err)
	}
}

// lines makes main connections one after another. Each step is the way that one
// should go and how it is lost.
type lost struct {
	way Way
	end End
}

const held End = -1 // for the tests: it holds, and then breaks off

func (w *world) lines(r *Router, steps ...lost) {
	w.t.Helper()
	for i, step := range steps {
		line, err := w.line(r)
		if err != nil || line.Way() != step.way {
			w.t.Fatalf("connection %d went %q, want %q, %v", i+1, line.Way(), step.way, err)
		}
		if step.end == held {
			line.Held()
			line.Ended(Explained)
			continue
		}
		line.Ended(step.end)
	}
}

func TestAWayThatKeepsBreakingIsLeft(t *testing.T) {
	const s, d = System, Direct
	for name, steps := range map[string][]lost{
		"soon, twice in a row":                {{s, BrokeSoon}, {s, BrokeSoon}, {d, BrokeSoon}, {d, BrokeSoon}, {s, BrokeOff}},
		"soon, but not in a row":              {{s, BrokeSoon}, {s, BrokeOff}, {s, BrokeSoon}, {s, BrokeOff}, {d, BrokeOff}},
		"before it held, four times":          {{s, BrokeOff}, {s, BrokeOff}, {s, BrokeOff}, {s, BrokeOff}, {d, BrokeOff}},
		"what is explained says nothing":      {{s, BrokeOff}, {s, Explained}, {s, BrokeOff}, {s, Explained}, {s, BrokeOff}, {s, BrokeOff}, {d, BrokeOff}},
		"one that held starts the count anew": {{s, BrokeOff}, {s, BrokeOff}, {s, BrokeOff}, {s, held}, {s, BrokeOff}, {s, BrokeOff}, {s, BrokeOff}, {s, BrokeOff}, {d, BrokeOff}},
		// The way that has held is the better one until the other has held too.
		"back to the one that held":   {{s, held}, {s, BrokeSoon}, {s, BrokeSoon}, {d, BrokeOff}, {s, BrokeOff}, {s, BrokeOff}},
		"neither is better any more":  {{s, held}, {s, BrokeSoon}, {s, BrokeSoon}, {d, held}, {d, BrokeOff}, {d, BrokeOff}, {d, BrokeOff}, {d, BrokeOff}, {s, BrokeOff}, {s, BrokeOff}},
		"the straight one is no less": {{s, BrokeSoon}, {s, BrokeSoon}, {d, held}, {d, BrokeSoon}, {d, BrokeSoon}, {s, BrokeOff}, {d, BrokeOff}},
		// Left for the second time, it is no longer the better one.
		"held long ago, and dead since": {{s, held}, {s, BrokeSoon}, {s, BrokeSoon}, {d, BrokeOff}, {s, BrokeSoon}, {s, BrokeSoon}, {d, BrokeOff}, {d, BrokeOff}, {d, BrokeOff}, {d, BrokeOff}, {s, BrokeOff}},
		"held again, so it counts anew": {{s, held}, {s, BrokeSoon}, {s, BrokeSoon}, {d, BrokeOff}, {s, held}, {s, BrokeSoon}, {s, BrokeSoon}, {d, BrokeOff}, {s, BrokeOff}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.setting.Proxy = proxy
			w.serve(proxy, w.passesOn)
			w.lines(w.router(), steps...)
			if got := strings.Join(w.logged, "\n"); !strings.Contains(got, "broke off, so") && !strings.Contains(got, "kept breaking off, so") || strings.Contains(got, ".test") {
				t.Errorf("logged %q", got)
			}
		})
	}
}

func TestTheWayThatHeldIsKeptOverARestart(t *testing.T) {
	w := newWorld(t)
	w.setting.Proxy = proxy
	line, _ := w.line(w.router())
	if line.Way() != Direct {
		t.Fatal("it did not go straight")
	}
	w.serve(proxy, w.passesOn) // the proxy is there again
	w.expect(w.router(), proxy, System)
	line.Held()
	w.expect(w.router(), service, Direct)
	note, err := os.ReadFile(w.file)
	if err != nil || strings.Contains(string(note), "proxy.test") {
		t.Fatalf("the note says %q, %v", note, err)
	}
	// Another setting is another matter.
	w.set(func() { w.setting.Bypass = "*.example.com" })
	w.expect(w.router(), proxy, System)
	if _, err := os.Stat(w.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the note is still there: %v", err)
	}
	// A proxy that has held is as good after a restart as before it.
	w.lines(w.router(), lost{System, held})
	delete(w.names, proxy) // away for a moment
	r := w.router()
	line, _ = w.line(r)
	w.serve(proxy, w.passesOn)
	if line.Way() != Direct {
		t.Fatal("it did not go straight")
	}
	line.Ended(BrokeOff)
	w.lines(r, lost{System, BrokeOff}, lost{System, BrokeOff})
	if err := os.WriteFile(w.file, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.expect(w.router(), proxy, System)
}

func TestAChangedSettingCountsWithoutARestart(t *testing.T) {
	w := newWorld(t)
	w.serve(proxy, w.passesOn)
	r := w.router()
	w.expect(r, service, Direct)
	w.set(func() { w.setting.Proxy = proxy })
	w.expect(r, proxy, System)
	w.set(func() { w.setting.Proxy = "gone.test:1" })
	w.expect(r, "gone.test:1 "+service, Direct)
	w.expect(r, service, Direct)
	w.set(func() { w.setting.Proxy = proxy })
	w.expect(r, proxy, System)
	w.set(func() { w.setting = Setting{} })
	w.expect(r, service, Direct)
}

func TestAnExceptionInTheSettingsGoesStraight(t *testing.T) {
	w := newWorld(t)
	w.serve(proxy, w.passesOn)
	r := w.router()
	w.setting = Setting{Proxy: proxy, Bypass: "localhost;*.test"}
	w.expect(r, service, Direct)
	w.set(func() { w.setting.Bypass = "localhost;*.other" })
	w.expect(r, proxy, System)
}

func TestWhenNothingWorksTheProxyStaysFirst(t *testing.T) {
	// The slow proxy below takes half as long again as a way may: too slow
	// without more time, and with twice the time, room to spare on a slow
	// computer for the rest of the connection.
	quicker(t, time.Second)
	w := newWorld(t)
	w.setting.Proxy = proxy
	w.behind[service] = w.names[service] // only a proxy gets out of here
	delete(w.names, service)
	r := w.router()
	for range 3 {
		w.asked()
		if _, err := w.line(r); err == nil || w.asked() != proxy+" "+service {
			t.Fatal("both ways are tried each time")
		}
	}
	// A proxy that is only slow gets more time once nothing has worked.
	w.serve(proxy, func(conn net.Conn, target string) {
		time.Sleep(patience * 3 / 2)
		w.passesOn(conn, target)
	})
	for range 2 {
		if line, err := w.line(r); err == nil && line.Way() == System {
			return
		}
	}
	t.Fatal("a slow proxy never gets the time it needs")
}

// While the network is away, both ways fail at once and nothing is slow. More time
// for a way that says nothing would then only make the Agent late for the calls
// that the Relay holds.
func TestOnlyASlowNetworkGetsMoreTime(t *testing.T) {
	// Long enough that a way refused at once is never taken for one that
	// ran out of time on a slow computer.
	quicker(t, 250*time.Millisecond)
	longer := longest
	longest = 250 * time.Millisecond
	t.Cleanup(func() { longest = longer })
	for name, fails := range map[string]func(w *world, r *Router) error{
		"the main connection": func(w *world, r *Router) error { _, err := w.line(r); return err },
		"a request":           func(w *world, r *Router) error { _, err := w.get(r, "GET", nil); return err },
	} {
		w := newWorld(t)
		w.setting.Proxy = proxy
		delete(w.names, service)
		r := w.router()
		if err := fails(w, r); err == nil || r.widened {
			t.Errorf("%s: the network is away, %v, and taken for slow: %v", name, err, r.widened)
		}
		w.set(func() { w.silent[service] = true })
		if err := fails(w, r); err == nil || !r.widened {
			t.Errorf("%s: the network says nothing, %v, and taken for slow: %v", name, err, r.widened)
		}
	}
}

func TestWhatTheEnvironmentSaysComesFirst(t *testing.T) {
	for name, value := range map[string]string{"HTTPS_PROXY": "http://env.test:1", "https_proxy": "env.test:1", "NO_PROXY": "other.test,service.test", "no_proxy": "*"} {
		w := newWorld(t)
		w.setting.Proxy = proxy
		w.env[name] = value
		line := w.router().Line(context.Background(), service)
		if line.DialTLS(w.dial) != nil {
			t.Fatalf("%s=%s: the proxy in the settings has a say", name, value)
		}
		if want := map[bool]Way{true: Environment, false: Direct}[strings.EqualFold(name, "HTTPS_PROXY")]; line.Way() != want {
			t.Fatalf("%s: the way is %q", name, line.Way())
		}
	}
	for list, want := range map[string]bool{"a.test": true, ".test": true, "*.test": true, "x.test, a.test:443": true, "test": true, "b.test": false, "aa.test": false, "": false, ",": false} {
		if excepted(list, "a.test") != want {
			t.Errorf("NO_PROXY=%q makes an exception of a.test: %v", list, !want)
		}
	}
	w := newWorld(t)
	w.setting.Proxy = proxy
	w.serve(proxy, w.passesOn)
	w.env["NO_PROXY"], w.env["HTTP_PROXY"] = "other.test", "http://env.test:1"
	w.expect(w.router(), proxy, System)
}

func TestThisComputerIsNeverBehindAProxy(t *testing.T) {
	w := newWorld(t)
	w.setting.Proxy = proxy
	for _, host := range []string{"localhost:443", "127.0.0.1:8787", "[::1]:443", "relay.localhost:443"} {
		if w.router().Line(context.Background(), host).DialTLS(w.dial) != nil {
			t.Fatalf("%s goes to the proxy", host)
		}
	}
}

func TestAScriptSaysWhichProxy(t *testing.T) {
	// Only a script that never answers needs a short limit. A proxy given
	// 200 ms was left for the way straight out on a slow Windows.
	quickerScripts(t, 200*time.Millisecond)
	const script = "http://company.test/proxy.pac"
	for _, c := range []struct {
		name, manual string
		says         func(ctx context.Context) ([]string, error)
		asked        string
		way          Way
	}{
		{"a proxy", "", func(context.Context) ([]string, error) { return []string{proxy}, nil }, proxy, System},
		{"two, and the first is gone", "", func(context.Context) ([]string, error) { return []string{"gone.test:1", proxy}, nil }, "gone.test:1 " + proxy, System},
		{"to go straight", proxy, func(context.Context) ([]string, error) { return nil, nil }, service, Direct},
		{"nothing, and there is a proxy", proxy, func(context.Context) ([]string, error) { return nil, errors.New("404") }, proxy, System},
		{"nothing", "", func(context.Context) ([]string, error) { return nil, errors.New("404") }, service, Direct},
		{"nothing for ever", "", func(context.Context) ([]string, error) { select {} }, service, Direct},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.serve(proxy, w.passesOn)
			w.setting = Setting{Script: script, Proxy: c.manual}
			r, runs := w.router(), 0
			r.Script = func(ctx context.Context, address, target string) ([]string, error) {
				w.set(func() { runs++ })
				if address != script || target != "https://service.test/" {
					t.Errorf("the script %q is asked about %q", address, target)
				}
				return c.says(ctx)
			}
			began := time.Now()
			w.expect(r, c.asked, c.way)
			if took := time.Since(began); took > 2*time.Second {
				t.Fatalf("it took %v", took)
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			if runs != 1 {
				t.Fatalf("the script ran %d times for two connections", runs)
			}
		})
	}
}
