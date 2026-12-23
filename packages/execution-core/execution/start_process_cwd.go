package execution

import (
	"path/filepath"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
)

// guardCwds are the ways of naming one cwd that the delete guard judges a
// command in; a refusal for any of them refuses the command.
//
// The guard's rules name the home folder and the folders in it as they are
// written, without following links, while the shell starts in the folder the
// policy resolved. So cwd is judged as written (expanded as the policy
// expands it) and as resolved, and each of those that passes through the home
// folder's real place is judged again under home as written. Each spelling is
// judged once.
func guardCwds(raw, resolved string, resolvedOK bool, home string) []string {
	out := []string{}
	add := func(p string) {
		if p == "" {
			return
		}
		for _, o := range out {
			if policy.Same(o, p) {
				return
			}
		}
		out = append(out, p)
	}
	spellings := []string{}
	if abs, err := filepath.Abs(policy.Expand(raw)); err == nil {
		spellings = append(spellings, abs)
	}
	if resolvedOK {
		spellings = append(spellings, resolved)
	}
	realHome := ""
	if home != "" {
		if c, err := policy.Canonical(home); err == nil {
			realHome = c
		}
	}
	for _, p := range spellings {
		add(p)
		if realHome != "" {
			add(underHome(p, home, realHome))
		}
	}
	if len(out) == 0 {
		add(raw)
	}
	return out
}

// underHome rewrites path under home as written when one of its folders,
// itself included, is the home folder's real place (realHome, from
// policy.Canonical); otherwise it is "".
func underHome(path, home, realHome string) string {
	rest := []string{}
	for dir := path; ; {
		if c, err := policy.Canonical(dir); err == nil && c == realHome {
			return filepath.Join(append([]string{home}, rest...)...)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		rest = append([]string{filepath.Base(dir)}, rest...)
		dir = parent
	}
}
