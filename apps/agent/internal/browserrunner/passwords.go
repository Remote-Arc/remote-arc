package browserrunner

import (
	_ "embed"
	"strings"
)

// passwords.js tells page.js which boxes hold a password. It runs in the
// Runner's isolated world before every page operation and from the start of
// each document and frame, so a box the page turns from a password box into
// a text box stays a password box.
//
//go:embed passwords.js
var passwordsSource string

var passwordsJS = strings.TrimSpace(passwordsSource) + "\n"
