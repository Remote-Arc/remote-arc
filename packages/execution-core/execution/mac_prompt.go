package execution

const macPromptNote = "The command printed nothing before its time limit and was stopped. On a Mac this can mean that a macOS permission window is waiting on its screen, for example to let Remote Arc open Documents, Desktop or Downloads. Ask the user to look at the Mac's screen and answer it; do not answer it for them. Run the command again only once the user says that there was a window and that they answered it. If there was none, the command was only slow and may have done part or all of its work: check what it did before you decide to run it with a longer timeout_ms or in the background."

// notePrompt tells the AI what a Mac may be waiting for. macOS holds a command
// that opens a protected folder until a person answers its window, and the
// command says nothing meanwhile. One that printed something was only slow.
func notePrompt(goos string, result map[string]any) map[string]any {
	if goos == "darwin" && result["timed_out"] == true && result["stdout"] == "" && result["stderr"] == "" {
		result["note"] = macPromptNote
	}
	return result
}
