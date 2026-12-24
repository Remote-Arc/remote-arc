package execution

import (
	"encoding/base64"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func encodedCommand(script string) string {
	b := []byte{}
	for _, unit := range utf16.Encode([]rune(script)) {
		b = append(b, byte(unit), byte(unit>>8))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// The guard marks its own values with control characters. The same ones in a
// file, a variable or an encoded command are only text: a self-extracting
// installer is a script with an archive after `exit 0`.
func TestDeleteGuardTakesControlCharactersAsText(t *testing.T) {
	dir := tempDir(t)
	write := func(name, body string) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	posix := DeleteGuardContext{Platform: "linux", Cwd: "/home/ann/app", Home: "/home/ann", Env: map[string]string{"HOME": "/home/ann", "ODD": "\x000\x00/x\x01"}}
	windows := DeleteGuardContext{Platform: "win32", Cwd: `D:\work`, Home: `C:\Users\Ann`, Env: map[string]string{"ODD": "\x000\x00"}}
	// A script is a file on this computer, so its path is read by this
	// computer's rules: C:\x is no path to a POSIX shell.
	here := posix
	if runtime.GOOS == "windows" {
		here = windows
	}
	here.Cwd = dir
	installer := write("installer.run", "#!/bin/sh\necho hi\nexit 0\n\x7fELF\x02\x01\x01\x00\x00\x00\x00\x03\x00>\x00\x01")
	numbered := write("numbered", "a\x008\x00b\x000\x00 \x001\x00\n")
	split := write("split.sh", "r\x00m -rf /\n")
	for _, c := range []struct {
		ctx     DeleteGuardContext
		command string
		refused bool
	}{
		{here, "sh " + installer, false},
		{here, "bash " + numbered, false},
		{here, "cat " + installer + " | sh", false},
		{here, "bash " + split, true},
		{posix, "echo \x000\x00", false},
		{posix, "rm -rf dist/\x000\x00", false},
		{posix, "for d in a b; do rm -rf \"$d/\x009\x00\"; done", false},
		{posix, "rm -rf /\x00", true},
		{posix, "cat <<EOF\n\x000\x00\x01\nEOF", false},
		{posix, "echo $ODD; cd \"$ODD\"; ls", false},
		{windows, "powershell -E " + encodedCommand("Get-Item x\x00\x000\x00"), false},
		{windows, "powershell -E " + encodedCommand("Remove-Item\x00 C:\\ -Recurse"), true},
		{windows, "echo %ODD% \x001\x00", false},
		// Letters whose lower case takes more bytes, and bytes that are no letter.
		// No parameter is written with such a letter, so the command is refused.
		{windows, "powershell -Command \"Remove-Item -Ⱥ:\"", true},
		{windows, "powershell -Command \"Remove-Item -\xff:\"", true},
		{windows, "powershell -Command \"Remove-Item -ȺȺȺ:x\"", true},
		{windows, "powershell -Command \"Remove-Item -Recurse -Path\u212a:C:\\Users\"", true},
		{windows, "powershell -Command \"Remove-Item -Ⱥ:x C:\\ -Recurse\"", true},
		{windows, "powershell -Command \"Remove-Item -\xff\xfe:x C:\\ -Recurse\"", true},
		{windows, "powershell -Command \"Remove-Item -Path:C:\\ -Recurse\"", true},
		{windows, "powershell -Command \"Remove-Item -LITERALPATH:C:\\Users\\Ann -Recurse\"", true},
		{windows, "powershell -Command \"Remove-Item -Path:D:\\work\\dist -Recurse\"", false},
	} {
		reason, failure := findDangerousDelete(c.command, c.ctx)
		if failure != nil || (reason != "") != c.refused {
			t.Errorf("%q: refused %q, failure %v, want refused %v", c.command, reason, failure, c.refused)
		}
	}
}

func TestDeleteGuardRefusesWhatItFailsOn(t *testing.T) {
	ctx := DeleteGuardContext{Platform: "linux", Cwd: "/home/ann/app", Home: "/home/ann", FolderExists: func(string) bool { panic("broken") }}
	if reason := FindDangerousDelete("cd web; ls", ctx); !strings.Contains(reason, "could not read this command") {
		t.Fatalf("a fault in the guard should refuse the command, got %q", reason)
	}
}

type guardSeeds struct {
	Contexts map[string]DeleteGuardContext `json:"contexts"`
	Cases    []struct {
		Command string `json:"command"`
	} `json:"cases"`
}

func readGuardSeeds(t testing.TB) (seeds guardSeeds) {
	b, err := os.ReadFile("testdata/delete_guard_cases.json")
	if err == nil {
		err = json.Unmarshal(b, &seeds)
	}
	if err != nil {
		t.Fatal(err)
	}
	return seeds
}

// judgeDamaged wants an answer within limit. An answer that takes longer is
// asked for twice more: a computer that stands still makes one of them late, a
// guard that is slow all three.
func judgeDamaged(t testing.TB, seeds guardSeeds, command string, limit time.Duration) {
	for _, name := range []string{"linux", "win"} {
		var took []time.Duration
		for len(took) == 0 || took[len(took)-1] > limit {
			if len(took) == 3 {
				t.Fatalf("%s: %q took %v", name, command, took)
			}
			started := time.Now()
			if _, failure := findDangerousDelete(command, seeds.Contexts[name]); failure != nil {
				t.Fatalf("%s: %q failed: %v", name, command, failure)
			}
			took = append(took, time.Since(started))
		}
	}
	readsTheSameTwice(t, command)
}

// A part of a line is read again on its own, and must mean the same then. Only
// a $( in a here-string is left out: where it never closes, PowerShell runs
// nothing of the script.
func readsTheSameTwice(t testing.TB, command string) {
	for _, shell := range []shellKind{shellPS, shellCmd} {
		if shell == shellPS && strings.Contains(command, "@") && strings.Contains(command, "$(") {
			continue
		}
		plain := plainShellText(command, shell)
		if again := plainShellText(plain, shell); again != plain {
			t.Fatalf("%q reads as %q, and that as %q", command, plain, again)
		}
	}
}

// Whatever the text, the guard answers: it does not fail and does not run on.
//
// Without -fuzzminimizetime Go can spend the time left on shortening an input it
// failed on and then report a pass. A run that ends at 0/sec has not passed.
//
//	go test -run '^$' -fuzz FuzzDeleteGuard -fuzzminimizetime 1x -fuzztime 20m ./execution
func FuzzDeleteGuard(f *testing.F) {
	seeds := readGuardSeeds(f)
	for _, c := range seeds.Cases {
		f.Add(c.Command)
	}
	f.Fuzz(func(t *testing.T, command string) {
		judgeDamaged(t, seeds, command, time.Second)
	})
}

// The same in every test run, with the shared commands cut, joined, repeated
// and sprinkled with symbols, always in the same way.
func TestDeleteGuardAnswersDamagedCommands(t *testing.T) {
	seeds := readGuardSeeds(t)
	random := rand.New(rand.NewSource(1))
	pick := func() string { return seeds.Cases[random.Intn(len(seeds.Cases))].Command }
	symbols := []string{"\"", "'", "`", "$", "$(", "${", "(", ")", "{", "}", "|", "||", "&&", ";", "\n", "<<E\n", "\\", "\x00", "\x01", "\x000\x00", "*", "~", "%", "^", "do ", "done", "fi ", "@(", "é", "Ⱥ", "\xff", "\u212a", "ſ", " -Ⱥ:", "/\u212a", "“", "”", "’", "–", "\u00a0", "`\n", "@\"\n", "\n\"@", "<#", "[0]", ".Name", " -Path:", "$f", ","}
	// Where the guard compares without regard to case, with letters whose other
	// case has another length.
	for _, command := range []string{
		"cmd /\u212a rd /s /q C:\\", "cmd \"/c\"", "cmd /c", "eraſe/q x", "@Ⱥ", "powershell -Ⱥ", "powershell -\xffile x",
		"pwsh -c \"ri -\xff\"", "powershell -Command \"Remove-Item -Ⱥ:\"", "for /\xff %ſ in (a) do del %ſ", "ſh -c x", "bash <Ⱥ", "bash <<<Ⱥ", "bash 0<\xff",
		"\\\\?\\ſ:\\x", "rd \\\\?\\\u212a:\\x", "powershell -Command \"ri FileSyſtem::C:\\x\"", "Ⱥ=1 rm -rf \"$Ⱥ\"", "${Ⱥ:-x}", "env -Ⱥ rm", "xargs -IȺ rm x/Ⱥ",
	} {
		judgeDamaged(t, seeds, command, 20*time.Second)
	}
	for n := 0; n < 20000; n++ {
		command := pick()
		for step := random.Intn(4) + 1; step > 0; step-- {
			at := random.Intn(len(command) + 1)
			switch random.Intn(5) {
			case 0:
				command = command[:at]
			case 1:
				command = command[at:]
			case 2:
				command = command[:at] + symbols[random.Intn(len(symbols))] + command[at:]
			case 3:
				command += []string{" ", "; ", " && ", " | ", "\n"}[random.Intn(5)] + pick()
			case 4:
				command = strings.Repeat(command+"; ", random.Intn(6)+1)
			}
		}
		// Far above what it takes, so that a busy machine does not fail this.
		judgeDamaged(t, seeds, command, 20*time.Second)
	}
}

// The time grows with the length of a command, not with its square.
func TestDeleteGuardReadsLongCommandsInTime(t *testing.T) {
	seeds := readGuardSeeds(t)
	for _, part := range []string{
		"<", ">", "<<", "&", "|", ";", "(", ")", "$(", "${", "{", "}", "[", "\"", "'", "`", "\\", "\n", "$a", "$_", "@(", "*", "~", "/..", "a ", "-", "%", "^", ",", "<#", "“", "@\"\n", "`\n",
		"$a=", "$a,", "if ", "for i in a; do ", "done;", "cd a;", "cd ..;", "rm ", "ls|", "sh -c '", "foreach ($a in 1,2) { ", "{a,b}", "$(ls) ", ".Delete(", "a>b ",
	} {
		long := strings.Repeat(part, 6000/len(part))
		for _, command := range []string{"rm -rf " + long, "sh -c \"" + long + "\"", "powershell -Command \"" + long + "\""} {
			// Each takes some hundredths of a second; a square one takes seconds.
			judgeDamaged(t, seeds, command, 10*time.Second)
		}
	}
}
