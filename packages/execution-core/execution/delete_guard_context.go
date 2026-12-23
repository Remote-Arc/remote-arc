package execution

import (
	"os"
	"runtime"
	"strings"
)

// DeleteGuardContext uses Node platform names (win32, darwin, linux) so the
// shared fixtures are identical for both ports.
type DeleteGuardContext struct {
	Platform string            `json:"platform"`
	Cwd      string            `json:"cwd"`
	Home     string            `json:"home"`
	Env      map[string]string `json:"env"`
	// FolderExists tells whether a folder is there now, so that a cd to it works.
	// Without it, a cd may fail.
	FolderExists func(string) bool `json:"-"`
}

// LocalDeleteGuardContext describes this device: platform, home, environment
// and the working directory a command will start in ("" = this process's).
func LocalDeleteGuardContext(cwd string) DeleteGuardContext {
	platform := runtime.GOOS
	if platform == "windows" {
		platform = "win32"
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	home, _ := os.UserHomeDir()
	env := map[string]string{}
	for _, kv := range os.Environ() {
		if eq := strings.Index(kv, "="); eq > 0 {
			env[kv[:eq]] = kv[eq+1:]
		}
	}
	return DeleteGuardContext{Platform: platform, Cwd: cwd, Home: home, Env: env, FolderExists: func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && info.IsDir()
	}}
}

// maxWork bounds what one command can make the guard judge, to well under a second.
const maxWork = 60000

func (st *guardState) spend() {
	if *st.work++; *st.work > maxWork {
		ambiguousTarget("a command too long to follow")
	}
}

// spendOn counts a line about to be read, so that reading a long one again and
// again is bounded too.
func (st *guardState) spendOn(line string) {
	*st.work += len(line) / 128
	st.spend()
}

// FindDangerousDelete returns why the command must not run, or "". Only deletion
// is judged here; the other catastrophic-command rules live in guards.json.
func FindDangerousDelete(command string, ctx DeleteGuardContext) string {
	reason, failure := findDangerousDelete(command, ctx)
	if failure != nil {
		// A fault of the guard's own refuses this one command. It must not end the Agent.
		return "the delete target could not be resolved unambiguously (the guard could not read this command)"
	}
	return reason
}

func findDangerousDelete(command string, ctx DeleteGuardContext) (reason string, failure any) {
	return followDeletes(command, ctx, nil)
}

// followDeletes reads the command as its shell would, and adds what it deletes
// to found.
func followDeletes(command string, ctx DeleteGuardContext, found *[]deletion) (reason string, failure any) {
	defer func() {
		if r := recover(); r != nil {
			if refusal, ok := r.(guardRefusal); ok {
				reason = refusal.msg
			} else {
				failure = r
			}
		}
	}()
	env := make(map[string]string, len(ctx.Env))
	for name, value := range ctx.Env {
		env[name] = plainText(value)
	}
	command, ctx.Cwd, ctx.Home, ctx.Env = plainText(command), plainText(ctx.Cwd), plainText(ctx.Home), env
	st := newGuardState(ctx)
	st.found = found
	st.ownMktemp = ownMktempRe.MatchString(command)
	shell := shellSh
	if st.rules.win {
		shell = shellCmd
	}
	analyzeShell(command, shell, st)
	return "", nil
}

func newGuardState(ctx DeleteGuardContext) *guardState {
	rules := rulesFor(ctx)
	st := &guardState{ctx: ctx, vars: map[string]*string{}, exported: map[string]bool{}, choices: &[][]string{}, loops: map[string]bool{}, rules: &rules, work: new(int)}
	if ctx.Cwd != "" {
		st.cwd, st.cwdKnown = normPosix(ctx.Cwd), true
		if rules.win {
			st.cwd = normWin(ctx.Cwd)
		}
	}
	return st
}
