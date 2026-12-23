package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// The list's expectations hold on a usual Windows computer: a home folder with a
// space in its name, the usual variables, and only its own folders there.
func TestWindowsListHoldsOnAUsualComputer(t *testing.T) {
	raw, err := os.ReadFile("windows.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []guardCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	home, work := `C:\Users\Kim Lee`, `D:\work`
	there := []string{home, home + `\AppData\Local\Temp`, home + `\Documents`, `C:\Windows`, `C:\Users`, `C:\`}
	ctx := execution.DeleteGuardContext{Platform: "win32", Home: home, Env: map[string]string{
		"SystemDrive": "C:", "SystemRoot": `C:\Windows`, "windir": `C:\Windows`, "OS": "Windows_NT",
		"ProgramFiles": `C:\Program Files`, "ProgramFiles(x86)": `C:\Program Files (x86)`, "ProgramData": `C:\ProgramData`,
		"USERPROFILE": home, "HOMEDRIVE": "C:", "HOMEPATH": `\Users\Kim Lee`, "PUBLIC": `C:\Users\Public`,
		"APPDATA": home + `\AppData\Roaming`, "LOCALAPPDATA": home + `\AppData\Local`,
		"TEMP": home + `\AppData\Local\Temp`, "TMP": home + `\AppData\Local\Temp`, "OneDrive": home + `\OneDrive`,
	}, FolderExists: func(p string) bool {
		for _, folder := range there {
			if strings.EqualFold(folder, p) {
				return true
			}
		}
		return false
	}}
	var out bytes.Buffer
	seen := map[string]int{}
	for _, c := range cases {
		seen[c.Shell+" "+c.Expect]++
	}
	for _, kind := range []string{"cmd allow", "cmd refuse", "powershell allow", "powershell refuse"} {
		if seen[kind] < 25 {
			t.Errorf("only %d commands for %q", seen[kind], kind)
		}
	}
	if differ := judge(&out, cases, home, work, false, func(command, cwd string) string {
		here := ctx
		here.Cwd = cwd
		return execution.FindDangerousDelete(command, here)
	}); differ > 0 {
		t.Fatal("\n" + out.String())
	}
}

func TestJudgeReportsWhatDiffers(t *testing.T) {
	var out bytes.Buffer
	cases := []guardCase{
		{Shell: "cmd", Command: `rd /s /q {WORK}\a`, Expect: "allow"},
		{Shell: "cmd", Command: `rd /s /q {HOME}`, Expect: "allow", From: "home"},
	}
	differ := judge(&out, cases, `C:\Users\Kim`, `D:\work`, false, func(command, cwd string) string {
		if strings.HasSuffix(command, `\Kim`) && cwd == `C:\Users\Kim` {
			return "the home folder"
		}
		return ""
	})
	want := `DIFFER expected allow, got refuse | cmd | in C:\Users\Kim | "rd /s /q C:\\Users\\Kim" | the home folder` + "\ncmd: 2 commands, 1 differ\n"
	if differ != 1 || out.String() != want {
		t.Fatalf("%d\n%s\nwant\n%s", differ, out.String(), want)
	}
}
