package codingagent

// An AI's to-do list of its own steps comes with its other lines, and only where the
// Relay asks for it as a session starts (taskListArg):
//
//   - Claude Code gives its newest models no tool for one. CLAUDE_CODE_ENABLE_TODO_TOOLS
//     brings it back, and CLAUDE_CODE_ENABLE_TASKS=0 makes it TodoWrite, which says the
//     whole list each time, instead of a tool for each change (checked from 2.1.83 to
//     2.1.358: no other tool comes or goes). They are in the settings of this one session,
//     which go before the person's own.
//   - Codex 0.180.0 has its update_plan only with this setting. Older versions have it
//     anyway and take the setting as well (checked with 0.99.0 and 0.135.0).
const taskListArg = "task_list"

func claudeTaskList() map[string]string {
	return map[string]string{"CLAUDE_CODE_ENABLE_TODO_TOOLS": "1", "CLAUDE_CODE_ENABLE_TASKS": "0"}
}

const codexTaskList = "tools.update_plan.enabled"
