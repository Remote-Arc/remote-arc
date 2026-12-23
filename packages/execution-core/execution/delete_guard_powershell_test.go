package execution

import (
	"math/rand"
	"strings"
	"testing"
	"time"
)

// What each short form of a switch means, as PowerShell 7.5.5's own parser says,
// and for the two that only Windows PowerShell has, as its help says.
func TestPowerShellSwitches(t *testing.T) {
	for _, c := range []struct {
		full, shortest, means string
	}{
		{"command", "c", "text"}, {"commandwithargs", "commandwithargs", "text"}, {"cwa", "cwa", "text"},
		{"encodedcommand", "e", "encoded"}, {"ec", "ec", "encoded"}, {"file", "f", "file"},
		{"executionpolicy", "ex", "value"}, {"ep", "ep", "value"}, {"windowstyle", "w", "value"},
		{"inputformat", "inp", "value"}, {"if", "if", "value"}, {"outputformat", "o", "value"}, {"of", "o", "value"},
		{"configurationname", "config", "value"}, {"workingdirectory", "wo", "value"}, {"wd", "wd", "value"},
		{"settingsfile", "settings", "value"}, {"custompipename", "cus", "value"},
		{"encodedarguments", "encodeda", "value"}, {"ea", "ea", "value"},
		{"version", "v", "value"}, {"psconsolefile", "psc", "value"},
		{"noprofile", "nop", "nothing"}, {"nologo", "nol", "nothing"}, {"noninteractive", "noni", "nothing"},
		{"noexit", "noe", "nothing"}, {"interactive", "i", "nothing"}, {"login", "l", "nothing"},
		{"sta", "s", "nothing"}, {"mta", "mta", "nothing"}, {"help", "h", "nothing"},
	} {
		for size := len(c.shortest); size <= len(c.full); size++ {
			for _, start := range []string{"-", "--", "/", "–", "—", "―"} {
				name, ok := psSwitch(start + strings.ToUpper(c.full[:size]))
				means := "nothing"
				switch {
				case psRunsText(name):
					means = "text"
				case psRunsEncoded(name):
					means = "encoded"
				case psRunsFile(name):
					means = "file"
				case psTakesValue(name):
					means = "value"
				}
				if !ok || !psKnownSwitch(name) || means != c.means {
					t.Errorf("%s%s: switch %v, means %s, want %s", start, c.full[:size], ok, means, c.means)
				}
			}
		}
	}
	for _, text := range []string{"/home/ann/clean.ps1", "Remove-Item", "/x", ""} {
		if name, ok := psSwitch(text); ok {
			t.Errorf("%q is no switch, got %q", text, name)
		}
	}
}

func TestPowerShellParameters(t *testing.T) {
	for name, want := range map[string]psParameterKind{
		"path": psPathParameter, "pa": psPathParameter, "lit": psPathParameter, "lp": psPathParameter, "ps": psPathParameter,
		"erroraction": psValueParameter, "ea": psValueParameter, "errora": psValueParameter, "filter": psValueParameter,
		"fi": psSwitchParameter, "inc": psValueParameter, "exc": psValueParameter, "ov": psValueParameter, "depth": psValueParameter,
		"recurse": psSwitchParameter, "r": psSwitchParameter, "rec": psSwitchParameter, "fo": psSwitchParameter,
		// Remove-Item -d is -Debug, which takes nothing: the next word is a path.
		"d": psSwitchParameter, "c": psSwitchParameter, "w": psSwitchParameter,
	} {
		if kind, known := psParameterOf(name); kind != want || !known {
			t.Errorf("-%s: kind %d, known %v, want kind %d", name, kind, known, want)
		}
	}
	for _, name := range []string{"rf", "recursive", "", "pathk", "nope"} {
		if kind, known := psParameterOf(name); known {
			t.Errorf("-%s is no parameter, got kind %d", name, kind)
		}
	}
}

func TestPlainShellText(t *testing.T) {
	for _, c := range []struct {
		shell    shellKind
		src, out string
	}{
		{shellPS, "ri “C:\\a b” –Recurse", "ri \"C:\\a b\" -Recurse"},
		{shellPS, "ri ‘C:\\a b’\u00a0—Force", "ri 'C:\\a b' -Force"},
		// Inside a string or a name they are only themselves.
		{shellPS, "ri \"it’s – x\" C:\\a–b", "ri \"it’s – x\" C:\\a–b"},
		{shellPS, "ri 'a” b'", "ri 'a” b'"},
		{shellPS, "ri a`”b", "ri a`”b"},
		{shellPS, "x # don’t\nri “a”", "x # don’t\nri \"a\""},
		{shellPS, "x <# “ #> ‘a’", "x <# “ #> 'a'"},
		{shellPS, "\"a $(ri “b”) ’c\"", "\"a $(ri \"b\") ’c\""},
		{shellPS, "“a”” b”", "\"a\"\" b\""},
		// A continued line, a here-string, and a parameter right after a string.
		{shellPS, "ri `\n  -Path x `\r\n  -Force", "ri    -Path x    -Force"},
		{shellPS, "ri a,\n  b", "ri a,   b"},
		{shellPS, "gci x\n  | ri", "gci x   | ri"},
		{shellPS, "a\n|| b", "a\n|| b"},
		{shellPS, "ri @\"\na \"b\" c\n\"@ -r", "ri \"a \"\"b\"\" c\" -r"},
		{shellPS, "ri @'\r\nit's\r\n'@", "ri 'it''s'"},
		{shellPS, "ri @\"\n\"@", "ri \"\""},
		{shellPS, "ri @\"\na `\" $(ri “x y”) b\n\"@-r", "ri \"a `\" $(ri \"x y\") b\" -r"},
		{shellPS, "ri a,`\n b", "ri a,  b"},
		{shellPS, "ri 'x'-Recurse", "ri 'x' -Recurse"},
		{shellPS, "ri \"$HOME/x\" -r; $a = (1 - 2) # -", "ri \"$HOME/x\" -r; $a = (1 - 2) # -"},
		{shellCmd, "rd /s /q\u00a0x \"a\u00a0b\"", "rd /s /q x \"a\u00a0b\""},
		{shellCmd, "echo “a”", "echo “a”"},
		{shellSh, "rm “a”\u00a0-r", "rm “a”\u00a0-r"},
	} {
		out := plainShellText(c.src, c.shell)
		if out != c.out {
			t.Errorf("%q\n gives %q\n  want %q", c.src, out, c.out)
		}
		if again := plainShellText(out, c.shell); again != out {
			t.Errorf("%q changes when read again: %q", out, again)
		}
	}
}

// Random text made of what the reading above looks for.
func TestPlainShellTextReadsTheSameTwice(t *testing.T) {
	parts := []string{"\n", "\r\n", "\r", "\v", "\f", " ", "\t", "`", "`\n", "`\r\n", "|", "||", "&&", ",", ";", "\"", "'", "“", "”", "‘", "’", "–", "-", "—",
		"@\"\n", "\n\"@", "@'\n", "\n'@", "@“\n", "\n”@", "@", "#", "<#", "#>", "${", "}", "{", "$(", "(", ")", "$", "a", "\u00a0", "\u0085", "\u2028", "\xff", "é", "<", ">", "[", "]", "="}
	random := rand.New(rand.NewSource(1))
	for n := 0; n < 200000; n++ {
		var text strings.Builder
		for size := random.Intn(9) + 1; size > 0; size-- {
			text.WriteString(parts[random.Intn(len(parts))])
		}
		readsTheSameTwice(t, text.String())
	}
}

// Windows takes the quotes off before powershell.exe joins its arguments.
func TestProgramArguments(t *testing.T) {
	for raw, want := range map[string]string{
		` "ri C:\x -r"`:             `ri C:\x -r`,
		` "ri" "C:\x" -r`:           `ri C:\x -r`,
		` "ri ""C:\a b"" -r"`:       `ri "C:\a b" -r`,
		` "ri \"C:\a b\" -r"`:       `ri "C:\a b" -r`,
		` ri 'C:\a b'`:              `ri 'C:\a b'`,
		` Write-Host "a; ri C:\x" `: `Write-Host a; ri C:\x`,
	} {
		if got := programArguments(raw); got != want {
			t.Errorf("%s\n gives %s\n  want %s", raw, got, want)
		}
	}
}

// A value that names itself is read once, not for ever.
func TestDeleteGuardEndsOnValuesThatNameThemselves(t *testing.T) {
	posix := DeleteGuardContext{Platform: "linux", Cwd: "/home/ann/app", Home: "/home/ann", Env: map[string]string{"HOME": "/home/ann"}}
	windows := DeleteGuardContext{Platform: "win32", Cwd: `D:\work`, Home: `C:\Users\Ann`}
	for _, c := range []struct {
		ctx     DeleteGuardContext
		command string
		refused bool
	}{
		{posix, "find '$f' -name x | while read -r f; do $f; done", false},
		{posix, "find '$f' -name x | while read -r f; do \"$f\" x; \"$f\"; done", false},
		{posix, "for f in '$f x' '$f y'; do $f; done", false},
		{posix, "for f in '$f' rm; do $f -rf /; done", true},
		{windows, "powershell -Command \"foreach ($c in '$c x','Remove-Item') { & $c C:\\ }\"", true},
		{windows, "for %f in (%f a) do %f x", false},
	} {
		started := time.Now()
		reason, failure := findDangerousDelete(c.command, c.ctx)
		if failure != nil || (reason != "") != c.refused {
			t.Errorf("%q: refused %q, failure %v, want refused %v", c.command, reason, failure, c.refused)
		}
		if took := time.Since(started); took > 10*time.Second {
			t.Errorf("%q took %s", c.command, took)
		}
	}
}
