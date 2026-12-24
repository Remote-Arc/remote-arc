package policy

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Expand turns the ways people and AI spell a path into the one this computer
// opens: ~, $HOME and %USERPROFILE% everywhere, and on Windows a quoted path,
// %APPDATA%-style and $env: folders and Git Bash or WSL drive paths
// (expandFor). The policy checks what it returns.
func Expand(value string) string {
	return expandFor(value, config.Home(), runtime.GOOS, os.Getenv, driveRootHas)
}

// Canonical names a place: links and junctions are resolved and, on Windows,
// letter case is dropped, so two paths to one place are the same text. Compare,
// store and hash it. To open a file use Enforce's result, which keeps the
// capital letters.
func Canonical(value string) (string, error) {
	real, e := resolve(value)
	if e != nil {
		return "", e
	}
	return key(real), nil
}

// key drops letter case where the file system ignores it.
func key(path string) string { return keyOn(runtime.GOOS, path) }

func keyOn(goos, path string) string {
	if goos == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// Same reports whether two resolved paths are one place, however either is
// spelled: on Windows earlier releases saved paths in lower case.
func Same(a, b string) bool { return key(a) == key(b) }

// Respell gives a saved path the spelling Enforce found for it on disk. A path
// that now leads somewhere else stays as it is.
func Respell(saved, enforced string) string {
	if Same(saved, enforced) {
		return enforced
	}
	return saved
}

// resolve follows links and junctions. What exists is spelled as it is on disk,
// what does not exist yet as the caller spelled it.
func resolve(value string) (string, error) {
	p, e := filepath.Abs(Expand(value))
	if e != nil {
		return "", e
	}
	return resolveAbs(p)
}

// resolveAbs is resolve for a path already expanded and made absolute.
func resolveAbs(p string) (string, error) {
	cursor := p
	missing := []string{}
	for {
		real, e := canonicalExisting(cursor)
		if e == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				real = filepath.Join(real, missing[i])
			}
			return filepath.Clean(real), nil
		}
		if !errors.Is(e, os.ErrNotExist) {
			return "", e
		}
		parent := filepath.Dir(cursor)
		if parent == cursor {
			return "", e
		}
		missing = append(missing, filepath.Base(cursor))
		cursor = parent
	}
}
func Inside(target, root string) bool {
	rel, e := filepath.Rel(root, target)
	return e == nil && (rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// allows reports whether one of the roots gives access to real, a resolved
// path. Windows paths are compared without letter case, but a folder there can
// tell case apart (letter_case.go). lookalike is true when only that kept the
// path out of every root.
func allows(real string, roots []string, goos string) (allowed, lookalike bool) {
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		r, e := resolve(root)
		if e != nil || !Inside(keyOn(goos, real), keyOn(goos, r)) {
			continue
		}
		if leadsThrough(real, r) {
			return true, false
		}
		lookalike = true
	}
	return false, lookalike
}

// protects reports whether one of the roots holds target, in any letter case
// where the platform may ignore it. Only the comparison is folded: the path a
// tool opens keeps its spelling. A look-alike folder is protected too.
func protects(target string, roots []string, goos string) bool {
	fold := func(path string) string { return path }
	if ignoresCase(goos) {
		fold = foldCase
	}
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		r, e := resolve(root)
		if e == nil && Inside(fold(target), fold(keyOn(goos, r))) {
			return true
		}
	}
	return false
}

// ignoresCase reports whether protected paths match whatever their letter
// case. A Mac's default volume opens ~/.SSH as ~/.ssh, and Canonical keeps
// the spelling it was given there, so protection compares folded paths. On a
// case-sensitive Mac volume a folder that differs only in case is protected
// too. Windows paths are already in lower case here (keyOn).
func ignoresCase(goos string) bool { return goos == "darwin" }

// foldCase gives each letter one spelling shared by all of its case variants
// (Unicode simple case folding): ".SSH" and ".ssh" compare equal, and so do
// "s" and the long s (U+017F).
func foldCase(s string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, s)
}
func Sensitive(target string) bool {
	base := strings.ToLower(filepath.Base(target))
	for _, s := range []string{".npmrc", ".pypirc", ".netrc", ".git-credentials", "id_rsa", "id_ed25519", "credentials", ".credentials.json"} {
		if base == s {
			return true
		}
	}
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	n := strings.ToLower(filepath.ToSlash(target))
	return strings.HasSuffix(n, "/.docker/config.json") || strings.HasSuffix(n, "/.kube/config")
}
func defaultRootsFor(home, goos string, getenv func(string) string) []string {
	r := []string{}
	for _, p := range []string{".ssh", ".aws", ".gnupg", ".azure", ".kube", ".docker", ".config/gcloud", ".config/gh/hosts.yml", ".claude.json"} {
		r = append(r, filepath.Join(home, filepath.FromSlash(p)))
	}
	r = append(r, agentStateRoots(home)...)
	r = append(r, agentCredentialRootsFor(home, goos, getenv)...)
	if goos == "darwin" {
		for _, p := range []string{"Google/Chrome", "Microsoft Edge", "Firefox"} {
			r = append(r, filepath.Join(home, "Library", "Application Support", filepath.FromSlash(p)))
		}
	}
	if goos == "windows" {
		if a := getenv("APPDATA"); a != "" {
			r = append(r, filepath.Join(a, "Mozilla", "Firefox"))
		}
		if a := getenv("LOCALAPPDATA"); a != "" {
			r = append(r, filepath.Join(a, "Google", "Chrome", "User Data"), filepath.Join(a, "Microsoft", "Edge", "User Data"))
		}
	}
	return r
}

// agentStateRoots protects Remote Arc's own data folder (config.Dir()): the
// device credential, saved site passwords, browser runner profiles, Undo
// copies, transfer records and the files that let local apps and agent
// sessions reach this Agent. The Agent reads and writes them itself, never
// through its file tools. The folder an older release kept its credential in
// is protected too. ~/.remote-arc is not: Agent Orchestration writes its run
// files and sign-in codes there through the file tools.
func agentStateRoots(home string) []string {
	return []string{filepath.Join(home, ".remotearc"), filepath.Join(home, ".remote-link")}
}

// agentCredentialRootsFor protects the sign-in state of local AI coding agents.
// Their session logs stay readable (task discovery needs them), but tokens and
// secret stores do not. Roots are canonicalized at match time, so a home
// folder that is a junction or symlink (e.g. ~/.codex -> E:\AI\codexdata)
// is protected at its real location too.
func agentCredentialRootsFor(home, goos string, getenv func(string) string) []string {
	codex := []string{filepath.Join(home, ".codex")}
	if s := strings.TrimSpace(getenv("CODEX_HOME")); s != "" {
		codex = append(codex, s)
	}
	claude := []string{filepath.Join(home, ".claude")}
	if s := strings.TrimSpace(getenv("CLAUDE_CONFIG_DIR")); s != "" {
		claude = append(claude, s)
	}
	r := []string{}
	for _, dir := range codex {
		for _, name := range []string{"auth.json", ".credentials.json", "secrets", ".sandbox-secrets"} {
			r = append(r, filepath.Join(dir, name))
		}
	}
	for _, dir := range claude {
		r = append(r, filepath.Join(dir, ".credentials.json"))
	}
	if a := getenv("APPDATA"); goos == "windows" && a != "" {
		r = append(r, filepath.Join(a, "GitHub CLI", "hosts.yml"))
	}
	return r
}

// Enforce checks a path against the policy and returns the one to open. It is
// not a name to compare or save as an identity: see Canonical and Same.
func Enforce(value string, p protocol.Policy, workspace bool) (string, error) {
	return enforce(value, p, workspace, runtime.GOOS, os.Getenv)
}

// EnforceWritten is Enforce for a caller that also judges the path as it was
// written, such as start_process's delete guard. The path is expanded once:
// written is that spelling, made absolute, and target is what the policy
// checked from it, so the two cannot name different places. written is
// returned when the policy refuses, too; it is "" only when value cannot be
// made absolute.
func EnforceWritten(value string, p protocol.Policy, workspace bool) (written, target string, err error) {
	written, err = filepath.Abs(Expand(value))
	if err != nil {
		return "", "", err
	}
	target, err = enforceAbs(written, p, workspace, runtime.GOOS, os.Getenv)
	return written, target, err
}

// enforce is Enforce with the platform's rules named, so tests can check
// another platform's protected roots and letter-case matching.
func enforce(value string, p protocol.Policy, workspace bool, goos string, getenv func(string) string) (string, error) {
	abs, e := filepath.Abs(Expand(value))
	if e != nil {
		return "", e
	}
	return enforceAbs(abs, p, workspace, goos, getenv)
}

// enforceAbs is enforce for a path already expanded and made absolute.
func enforceAbs(abs string, p protocol.Policy, workspace bool, goos string, getenv func(string) string) (string, error) {
	clean := func(roots []string) []string {
		out := []string{}
		for _, root := range roots {
			if root = strings.TrimSpace(root); root != "" {
				out = append(out, root)
			}
		}
		return out
	}
	p.WorkspaceRoots = clean(p.WorkspaceRoots)
	// Resolved once: the path that is checked is the one that is opened, but
	// for its letter case.
	real, e := resolveAbs(abs)
	if e != nil {
		return "", e
	}
	target := keyOn(goos, real)
	if workspace && len(p.WorkspaceRoots) > 0 {
		if allowed, lookalike := allows(real, p.WorkspaceRoots, goos); !allowed {
			reason := "Blocked by Remote Arc Trusted Write Locations: path is outside the allowed write roots."
			if lookalike {
				reason += " It differs from a trusted folder in letter case, and this disk may tell the two apart. If it is the folder that was meant, choose it again as a trusted folder."
			}
			return "", errors.New(reason)
		}
	}
	if p.TaskWorkspaceRoot != "" {
		if allowed, _ := allows(real, []string{p.TaskWorkspaceRoot}, goos); !allowed {
			return "", errors.New("Blocked by Remote Arc Task Workspace: path escapes the owned candidate.")
		}
	}
	if protocol.Enabled(p.ProtectSensitivePaths) {
		excepted, _ := allows(real, p.SensitiveAllowPaths, goos)
		if !excepted && (Sensitive(target) || protects(target, append(defaultRootsFor(config.Home(), goos, getenv), p.SensitivePaths...), goos)) {
			return "", errors.New("Blocked by Remote Arc Sensitive Path Policy. Add a narrow sensitive-path exception for this device if you intentionally need access.")
		}
	}
	return spelled(real, target), nil
}
