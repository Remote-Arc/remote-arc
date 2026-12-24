package execution

import (
	"errors"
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
// judged once. written is cwd as policy.EnforceWritten expanded it, in the same
// step that resolved it, so the guard, the policy and the shell see one place.
func guardCwds(raw, written, resolved string, resolvedOK bool, home string) []string {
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
	if written != "" {
		spellings = append(spellings, written)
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

// approvedCwd lets a start_process call that the owner allowed outside the
// trusted folders go on only when its cwd, resolved now, is the folder they
// allowed. A folder that resolves elsewhere since is refused as outside the
// trusted folders, so the owner is asked about where it leads now. The guard
// still judges the command afterwards, in that folder.
func approvedCwd(cwd, enforced string, enforceErr error, approved string) error {
	if cwd == "" {
		return errors.New("Blocked by Remote Arc Trusted Write Locations: an approved command needs the cwd it was approved for.")
	}
	if enforceErr != nil {
		return enforceErr
	}
	if !policy.Same(enforced, approved) {
		return errors.New("Blocked by Remote Arc Trusted Write Locations: the cwd no longer resolves to the folder the owner allowed.")
	}
	return nil
}
