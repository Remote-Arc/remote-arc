package browserrunner

// worldJS sets up the Runner's own world in each new document of the page:
// it watches sign-ins (passwords.js) and starts quiet.js's watch at once, so
// that how long a new page has been still counts from its load, not from the
// first time the Runner asks.
var worldJS = passwordsJS + pageJS + `("watch_logins", {});` + helperScript("quiet") + `("quiet", {});`
