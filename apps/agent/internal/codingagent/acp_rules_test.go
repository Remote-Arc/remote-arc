package codingagent

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

func TestAProgramIsHeldToTheRulesOfACommand(t *testing.T) {
	m := New()
	m.Command = someone
	for name, change := range map[string]func(run, words map[string]any){
		"a folder in the name":        func(run, _ map[string]any) { run["program"] = "../someone" },
		"no name":                     func(run, _ map[string]any) { run["program"] = "" },
		"its own PATH":                func(run, _ map[string]any) { run["env"] = map[string]any{"PATH": "/tmp"} },
		"code before the program":     func(run, _ map[string]any) { run["env"] = map[string]any{"LD_PRELOAD": "/tmp/x.so"} },
		"options for Node.js":         func(run, _ map[string]any) { run["env"] = map[string]any{"NODE_OPTIONS": "--require /tmp/x"} },
		"a name that is none":         func(run, _ map[string]any) { run["env"] = map[string]any{"a=b": "1"} },
		"a folder from here":          func(run, _ map[string]any) { run["look_in"] = []any{"bin"} },
		"a folder of the system":      func(run, _ map[string]any) { run["look_in"] = []any{"/usr/games"} },
		"a function of the shell":     func(run, _ map[string]any) { run["env"] = map[string]any{"BASH_FUNC_LS": "() { :; }"} },
		"a way to other computers":    func(run, _ map[string]any) { run["env"] = map[string]any{"SSH_AUTH_SOCK": "/tmp/x"} },
		"options for Java":            func(run, _ map[string]any) { run["env"] = map[string]any{"JAVA_TOOL_OPTIONS": "-javaagent:x"} },
		"a version that is none":      func(_, words map[string]any) { words["at_least"] = map[string]any{"agentInfo.version": "new"} },
		"a folder that leads outside": func(run, _ map[string]any) { run["look_in"] = []any{"~/../other/bin"} },
		"an argument it cannot have":  func(run, _ map[string]any) { run["args"] = []any{"a\x00b"} },
		"a command the guard refuses": func(run, _ map[string]any) {
			run["program"], run["args"] = "sh", []any{"-c", "rm -rf /"}
		},
		"nothing to say first":  func(_, words map[string]any) { delete(words, "initialize") },
		"no way to open it":     func(_, words map[string]any) { delete(words, "open") },
		"a call without a name": func(_, words map[string]any) { words["after"] = []any{map[string]any{}} },
		"a text of no kind":     func(_, words map[string]any) { words["text"] = map[string]any{"x": "song"} },
	} {
		args := acpArgs(nil)
		change(args["run"].(map[string]any), args["acp"].(map[string]any))
		if _, err := m.acpStart(args, "/work", protocol.Policy{}); err == nil {
			t.Errorf("%s: it would start", name)
		}
	}
	for _, missing := range []string{"run", "acp"} {
		args := acpArgs(nil)
		delete(args, missing)
		if _, err := m.acpStart(args, "/work", protocol.Policy{}); err == nil {
			t.Errorf("without %s it would start", missing)
		}
	}
}

// An old one may not know what the Relay tells it, such as what it has to ask about.
func TestAProgramThatIsTooOldGetsNoMessage(t *testing.T) {
	for version, wanted := range map[string]string{
		`{"agentInfo":{"version":"1.19.6"}}`:       "1.19.6",
		`{"agentInfo":{"version":"1.20"}}`:         "1.20",
		`{"agentInfo":{"version":"opencode"}}`:     "opencode",
		`{"agentInfo":{}}`:                         "none",
		`{}`:                                       "none",
		`{"agentInfo":{"version":"1.20.3"}}`:       "",
		`{"agentInfo":{"version":"v1.20.3-beta"}}`: "",
		`{"agentInfo":{"version":"1.100"}}`:        "",
		`{"agentInfo":{"version":"2.0"}}`:          "",
	} {
		c := newACPTalk(t, acpArgs(map[string]any{"at_least": map[string]any{"agentInfo.version": "1.20.3"}}))
		c.say(firstID, "hello")
		c.writes()
		c.hears(`{"jsonrpc":"2.0","id":"ra:initialize","result":` + version + `}`)
		if wanted == "" {
			if !strings.Contains(c.writes(), "session/new") || len(c.opened) != 0 {
				t.Errorf("%s is new enough", version)
			}
			continue
		}
		c.wrote()
		var failure *acpFailure
		if err := <-c.opened; !errors.As(err, &failure) || failure.Step != "version" || (wanted != "none" && failure.Version != wanted) {
			t.Errorf("%s: %v", version, err)
		}
	}
}

// On Windows npm's programs are batch files, and cmd.exe reads their arguments once more.
func TestABatchFileTakesNoSignsOfTheShell(t *testing.T) {
	for _, arg := range []string{`say "hi"`, "100%", "%PATH%", "a&calc", "a|b", "a>b", "!x!", "a^b", "a\nb"} {
		if batchTakes(`C:\Users\me\AppData\Roaming\npm\someone.CMD`, []string{"acp", arg}) {
			t.Errorf("a batch file got %q", arg)
		}
		if !batchTakes(`C:\Users\me\.local\bin\someone.exe`, []string{"acp", arg}) || !batchTakes("/usr/bin/someone", []string{arg}) {
			t.Errorf("a program did not get %q", arg)
		}
	}
	if !batchTakes(`C:\npm\someone.cmd`, []string{"acp", "--model", "who/model-1.5:free", `C:\my work`}) {
		t.Error("a batch file did not get plain arguments")
	}
}

// What it forgot as it shortened its conversation is for the turn at work alone.
func TestAProgramIsToldAgainWhatItForgot(t *testing.T) {
	steers := acpArgs(map[string]any{"join": map[string]any{"method": "_x/steer", "joined": map[string]any{"outcome": "injected"}}})
	joined := `{"jsonrpc":"2.0","id":"ra:join:%d","result":{"outcome":"injected"}}`
	late := `{"jsonrpc":"2.0","id":"ra:join:%d","result":{"outcome":"promptRequired"}}`
	c := newACPTalk(t, steers).open("1")
	again := func(id string, turn int) (string, error) {
		return c.m.say(c.s, incoming{id: id, text: "the rules", turn: turn, aside: true})
	}
	begin := func(id string, turn int) {
		t.Helper()
		if _, err := c.m.say(c.s, incoming{id: id, text: "go", turn: turn}); err != nil {
			t.Fatal(err)
		}
		c.hears(acpWrites("message", "Hm."))
		c.writes()
	}
	waits := func(id string, turn, number int) {
		t.Helper()
		if state, err := again(id, turn); err != nil || state != messageWaiting {
			t.Fatalf("%s %v", state, err)
		}
		c.wrote(acpJoins(number, "_x/steer", "the rules"))
	}
	begin(firstID, 1)
	waits(blueID, 1, 2)
	line := fmt.Sprintf(joined, 2)
	c.told(c.hears(line), acpWrites("message", "Hm."), relayTaken(blueID, "current"), line)
	if state, err := again(blueID, 1); err != nil || state != messageTaken {
		t.Fatalf("%s %v", state, err)
	}
	// It came too late: it begins no turn, and holds none open.
	waits(greenID, 1, 3)
	c.told(c.hears(fmt.Sprintf(late, 3)))
	c.told(c.hears(acpDone(1, "end_turn")), acpDone(1, "end_turn"))
	c.wrote()
	if _, err := again(lateID, 1); !errors.Is(err, errTurnOver) {
		t.Fatalf("a turn that is over took it: %v", err)
	}
	// Nor where the answer comes after the end of the turn, or never.
	begin(firstID[:35]+"a", 2)
	waits(firstID[:35]+"b", 2, 5)
	c.told(c.hears(acpDone(4, "end_turn")), acpWrites("message", "Hm."), acpDone(4, "end_turn"))
	if !c.s.activity.over {
		t.Fatal("the turn stays open for it")
	}
	c.told(c.hears(fmt.Sprintf(late, 5)))
	c.wrote()

	without := newACPTalk(t, acpArgs(nil)).open("1")
	without.say(firstID, "go")
	without.hears(acpWrites("message", "Hm."))
	without.writes()
	without.s.activity.turn = 1
	if _, err := without.m.say(without.s, incoming{id: blueID, text: "the rules", turn: 1, aside: true}); !errors.Is(err, errTurnOver) {
		t.Fatalf("a program without a way for it took it: %v", err)
	}
	without.wrote()
}

func TestAProgramMayHaveManyRulesAndWordsOfItsOwn(t *testing.T) {
	c := newACPTalk(t, acpArgs(map[string]any{"drop": []any{"_*", "plan"}})).open("1")
	c.say(firstID, "go")
	c.writes()
	own := `{"jsonrpc":"2.0","method":"_x.ai/queue/changed","params":{}}`
	c.told(c.hears(own, acpUpdated(`{"sessionUpdate":"plan"}`), acpWrites("message", "Hm.")), relayTaken(firstID, "next"))
	c.told(c.hears(`{"jsonrpc":"2.0","method":"x_","params":{}}`), acpWrites("message", "Hm."), `{"jsonrpc":"2.0","method":"x_","params":{}}`)

	m := New()
	m.Command = someone
	args := []any{}
	for range 501 {
		args = append(args, "--deny=Read(**/.ssh/**)")
	}
	for _, one := range []struct {
		count   int
		refused bool
	}{{500, false}, {501, true}} {
		given := acpArgs(nil)
		given["run"].(map[string]any)["args"] = args[:one.count]
		_, err := m.acpStart(given, t.TempDir(), protocol.Policy{})
		if refused := err != nil && strings.Contains(err.Error(), "at most 500 arguments"); refused != one.refused {
			t.Fatalf("%d arguments: %v", one.count, err)
		}
	}
}

func TestOurServerHasANameOfItsOwnInAProgram(t *testing.T) {
	for as, ok := range map[any]bool{"remote_arc_agents_0123abcd": true, "remote_arc_agents": false, "remote_arc_agents_0123ABCD": false, "github": false, 7: false} {
		offer := map[string]any{"name": agentsServerName, "as": as, "url": "https://mcp.example.com/mcp/agents", "token": testAgentsToken, "allow": []any{}}
		servers, err := offeredServers(map[string]any{"servers": []any{offer}})
		if ok != (err == nil) || ok && servers[0].as != as {
			t.Fatalf("%v: %v %v", as, servers, err)
		}
	}
}
