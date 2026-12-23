// Command guardcheck asks Safety Guard about each command in a list and compares
// its answers with the expected ones. It judges and prints, nothing else: it never
// starts a command and never writes or deletes a file. The answers are the ones the
// Agent would give on this computer, with its folders and environment.
//
//	GOOS=windows GOARCH=amd64 go build -o guardcheck.exe ./cmd/guardcheck
//	guardcheck.exe [-all] [-work D:\work] cmd/guardcheck/windows.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

type guardCase struct {
	Shell   string `json:"shell"`
	Command string `json:"command"`
	// Expect is "allow" or "refuse".
	Expect string `json:"expect"`
	// From is where the command starts: "work" or "home".
	From string `json:"from"`
}

// judge writes every answer that differs, or all of them, then a count for each
// shell. {HOME} and {WORK} in a command stand for this computer's folders. reason
// gives why a command is refused, or "".
func judge(out io.Writer, cases []guardCase, home, work string, all bool, reason func(command, cwd string) string) (differ int) {
	places := strings.NewReplacer("{HOME}", home, "{WORK}", work)
	total, wrong, shells := map[string]int{}, map[string]int{}, []string{}
	for _, c := range cases {
		command, cwd := places.Replace(c.Command), work
		if c.From == "home" {
			cwd = home
		}
		why := reason(command, cwd)
		answer, mark := "allow", "same  "
		if why != "" {
			answer = "refuse"
		}
		if total[c.Shell] == 0 {
			shells = append(shells, c.Shell)
		}
		total[c.Shell]++
		if answer != c.Expect {
			wrong[c.Shell]++
			differ++
			mark = "DIFFER"
		}
		if all || answer != c.Expect {
			fmt.Fprintf(out, "%s expected %s, got %s | %s | in %s | %q | %s\n", mark, c.Expect, answer, c.Shell, cwd, command, why)
		}
	}
	for _, shell := range shells {
		fmt.Fprintf(out, "%s: %d commands, %d differ\n", shell, total[shell], wrong[shell])
	}
	return differ
}

func main() {
	all := flag.Bool("all", false, "print every command, not only those that differ")
	work := flag.String("work", `D:\work`, "the folder commands start in; it need not exist")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: guardcheck [-all] [-work folder] list.json")
		os.Exit(2)
	}
	raw, err := os.ReadFile(flag.Arg(0))
	var cases []guardCase
	if err == nil {
		err = json.Unmarshal(raw, &cases)
	}
	home, homeErr := os.UserHomeDir()
	if err == nil {
		err = homeErr
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	// With this set the Agent allows everything, and the answers would say nothing.
	os.Unsetenv("REMOTEARC_ALLOW_DESTRUCTIVE")
	fmt.Println("Judging only. No command is run.")
	if runtime.GOOS != "windows" {
		fmt.Println("The list is for Windows, so many answers differ on " + runtime.GOOS + ".")
	}
	differ := judge(os.Stdout, cases, home, *work, *all, func(command, cwd string) string {
		if err := execution.AssertCommandAllowedIn(command, cwd); err != nil {
			return err.Error()
		}
		return ""
	})
	if differ > 0 {
		os.Exit(1)
	}
}
