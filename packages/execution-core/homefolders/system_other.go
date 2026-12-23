//go:build !windows && !linux

package homefolders

// systemFolder: a Mac shows these folders in the user's language but keeps
// them at their usual places, also when iCloud holds their files.
func systemFolder(string) string { return "" }
