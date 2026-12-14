package loginwindow

import "strings"

// isAccount says whether a login window label names the owner's account:
// one of names exactly, or followed by a comma and a state ("Sam, logged
// in"), ignoring case. A longer name that only starts with it ("Samantha",
// "Sam Lee") is another person's account.
func isAccount(label string, names []string) bool {
	label = strings.ToLower(strings.TrimSpace(label))
	if label == "" {
		return false
	}
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "" && (label == name || strings.HasPrefix(label, name+",")) {
			return true
		}
	}
	return false
}

// isPasswordField says whether an element is a password field.
func isPasswordField(role, subrole string) bool {
	return role == "AXSecureTextField" || subrole == "AXSecureTextField"
}
