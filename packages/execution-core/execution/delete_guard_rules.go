package execution

// Paths and protection rules for the delete guard: how a target path is
// normalized, and which roots, homes and folders it may not remove.

import "strings"

// ---------------------------------------------------------------- paths

func normWin(p string) string {
	s := strings.ReplaceAll(p, "/", `\`)
	prefix, rest := "", s
	if strings.HasPrefix(s, `\\`) {
		parts := nonEmpty(strings.Split(s[2:], `\`))
		if len(parts) < 2 {
			return `\\` + strings.Join(parts, `\`)
		}
		prefix = `\\` + strings.Join(parts[:2], `\`)
		rest = strings.Join(parts[2:], `\`)
	} else if driveRe.MatchString(s) {
		prefix = strings.ToUpper(s[:2])
		rest = s[2:]
	}
	out := []string{}
	for _, part := range strings.Split(rest, `\`) {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			continue
		}
		trimmed := strings.TrimRight(part, ". ")
		if trimmed == "" {
			trimmed = part
		}
		out = append(out, trimmed)
	}
	return prefix + `\` + strings.Join(out, `\`)
}

func normPosix(p string) string {
	out := []string{}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, part)
	}
	return "/" + strings.Join(out, "/")
}

func nonEmpty(parts []string) []string {
	out := []string{}
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func joinGuardPath(win bool, base, rel string) string {
	if win {
		return normWin(base + `\` + rel)
	}
	return normPosix(base + "/" + rel)
}

func parentOf(win bool, p string) string {
	sep := "/"
	if win {
		sep = `\`
	}
	cut := strings.LastIndex(p, sep)
	if cut <= 0 {
		if win {
			return p
		}
		return "/"
	}
	parent := p[:cut]
	if win && len(parent) == 2 && driveRe.MatchString(parent) {
		return parent + `\`
	}
	return parent
}

// ------------------------------------------------------- protection rules

type guardRules struct {
	win, insensitive                                   bool
	ancestor, inside, allow, homeParents, mountParents []string
}

func lookupGuardEnv(ctx DeleteGuardContext, name string) string {
	if ctx.Platform != "win32" {
		return ctx.Env[name]
	}
	wanted := strings.ToLower(name)
	for k, v := range ctx.Env {
		if strings.ToLower(k) == wanted {
			return v
		}
	}
	return ""
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func rulesFor(ctx DeleteGuardContext) guardRules {
	win := ctx.Platform == "win32"
	norm, sep := normPosix, "/"
	if win {
		norm, sep = normWin, `\`
	}
	// named is a folder under every name it may be given: Windows also has
	// short ones.
	named := func(folder string) []string {
		folder = norm(folder)
		if win {
			return append([]string{folder}, longForms(folder)...)
		}
		return []string{folder}
	}
	homes := named(ctx.Home)
	h := func(rels ...string) []string {
		out := []string{}
		for _, home := range homes {
			for _, rel := range rels {
				out = append(out, norm(home+sep+strings.ReplaceAll(rel, "/", sep)))
			}
		}
		return out
	}
	env := func(name string) string { return lookupGuardEnv(ctx, name) }
	mapNorm := func(list []string) []string {
		out := make([]string, len(list))
		for i, p := range list {
			out[i] = norm(p)
		}
		return out
	}
	if win {
		drive := orDefault(env("SystemDrive"), "C:")
		if len(drive) > 2 {
			drive = drive[:2]
		}
		ancestor := append(append(homes, drive+`\Users\Public`), h("Desktop", "Documents", "Downloads", "Pictures", "Music", "Videos", "Favorites", "Contacts", "Saved Games", "Searches", "Links", "OneDrive", "Dropbox", "Google Drive", "iCloudDrive", "AppData", "AppData/Local", "AppData/Roaming", "AppData/LocalLow", ".config", ".local", ".local/share", "source", "source/repos")...)
		for _, name := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
			if v := env(name); v != "" {
				ancestor = append(ancestor, named(v)...)
			}
		}
		inside := append([]string{drive + `\System Volume Information`, drive + `\Recovery`, drive + `\Boot`},
			h(".ssh", ".gnupg", ".aws", ".azure", ".kube", "AppData/Roaming/Microsoft/Credentials", "AppData/Roaming/Microsoft/Protect", "AppData/Local/Microsoft/Credentials", "AppData/Roaming/Microsoft/SystemCertificates")...)
		allow := []string{}
		for _, sys := range named(orDefault(env("SystemRoot"), drive+`\Windows`)) {
			inside = append(inside, sys)
			allow = append(allow, sys+`\Temp`, sys+`\SoftwareDistribution\Download`)
		}
		for _, programData := range named(orDefault(env("ProgramData"), drive+`\ProgramData`)) {
			inside = append(inside, programData)
			allow = append(allow, programData+`\Microsoft\Windows\WER`)
		}
		// An app's own folder under Program Files can be removed, as /Applications/App.app
		// can on macOS; the folders themselves and their shared system parts cannot.
		for _, programFiles := range named(orDefault(env("ProgramFiles"), drive+`\Program Files`)) {
			ancestor = append(ancestor, programFiles)
			inside = append(inside, programFiles+`\Common Files`, programFiles+`\WindowsApps`, programFiles+`\Windows Defender`)
		}
		for _, programFiles86 := range named(orDefault(env("ProgramFiles(x86)"), drive+`\Program Files (x86)`)) {
			ancestor = append(ancestor, programFiles86)
			inside = append(inside, programFiles86+`\Common Files`)
		}
		return guardRules{win: true, insensitive: true,
			ancestor:    mapNorm(ancestor),
			inside:      mapNorm(inside),
			allow:       mapNorm(allow),
			homeParents: []string{norm(drive + `\Users`)},
		}
	}
	return guardRules{win: false, insensitive: ctx.Platform == "darwin",
		// /root is a home folder (often the Agent's own on servers) and /srv holds
		// deployed sites: the folders themselves are protected, their contents are not.
		ancestor: append(append(homes, "/Users", "/home", "/Volumes", "/mnt", "/media", "/Applications", "/var", "/private", "/private/var", "/opt", "/usr/local", "/root", "/srv"),
			h("Desktop", "Documents", "Downloads", "Pictures", "Music", "Movies", "Videos", "Public", "Templates", "Library", "Library/Application Support", "Library/Mobile Documents", "Library/CloudStorage", "Library/Containers", "Library/Group Containers", "Library/Mail", "Library/Messages", "Dropbox", "OneDrive", "Google Drive", ".config", ".local", ".local/share")...),
		inside: append([]string{"/bin", "/sbin", "/usr", "/etc", "/boot", "/lib", "/lib32", "/lib64", "/libx32", "/root/.ssh", "/root/.gnupg", "/root/.aws", "/proc", "/sys", "/dev", "/run", "/snap", "/System", "/Library", "/private/etc", "/var/lib", "/var/db", "/private/var/db", "/cores"},
			h(".ssh", ".gnupg", ".aws", ".azure", ".kube", ".password-store", "Library/Keychains", ".local/share/keyrings")...),
		// apt builds its package lists again, and images remove them to stay small.
		allow:        []string{"/usr/local", "/Library/Caches", "/Library/Logs", "/var/lib/apt/lists"},
		homeParents:  []string{"/Users", "/home"},
		mountParents: []string{"/Volumes", "/mnt", "/media"},
	}
}

func (r guardRules) within(child, parent string) bool {
	sep := "/"
	if r.win {
		sep = `\`
	}
	c, p := child, parent
	if r.insensitive {
		c, p = strings.ToLower(c), strings.ToLower(p)
	}
	if c == p {
		return true
	}
	if !strings.HasSuffix(p, sep) {
		p += sep
	}
	return strings.HasPrefix(c, p)
}

func (r guardRules) isRoot(p string) bool {
	if !r.win {
		return p == "/"
	}
	if driveRootRe.MatchString(p) {
		return true
	}
	return strings.HasPrefix(p, `\\`) && len(nonEmpty(strings.Split(p[2:], `\`))) <= 2
}

// ProtectedDeleteReason explains why deleting abs (or its contents) is refused, or "".
func ProtectedDeleteReason(ctx DeleteGuardContext, abs string) string {
	return rulesFor(ctx).reason(abs)
}

func (r guardRules) reason(abs string) string {
	sep := "/"
	if r.win {
		sep = `\`
	}
	if r.isRoot(abs) {
		return "deleting a drive, share or filesystem root (" + abs + ")"
	}
	for _, part := range strings.Split(abs, sep) {
		if strings.ToLower(part) == ".remotearc" {
			return "deleting the Remote Arc Undo and configuration store"
		}
	}
	for _, d := range r.inside {
		if r.within(abs, d) {
			allowed := false
			for _, a := range r.allow {
				if r.within(abs, a) && r.within(a, d) {
					allowed = true
					break
				}
			}
			if !allowed {
				return "deleting inside protected location " + d
			}
		}
		if r.within(d, abs) {
			return "deleting " + abs + " would remove protected location " + d
		}
	}
	for _, d := range r.ancestor {
		if r.within(d, abs) {
			if r.within(abs, d) {
				return "deleting protected folder " + d
			}
			return "deleting " + abs + " would remove protected folder " + d
		}
	}
	parent := parentOf(r.win, abs)
	for _, d := range r.homeParents {
		if r.within(parent, d) && r.within(d, parent) {
			return "deleting a user's home folder (" + abs + ")"
		}
	}
	for _, d := range r.mountParents {
		if r.within(parent, d) && r.within(d, parent) {
			return "deleting a mounted volume (" + abs + ")"
		}
	}
	return ""
}
