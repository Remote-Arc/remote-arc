package codingagent

// rules reads a list of Claude Code permission rules, at most 200 of up to
// 1000 characters each.
func rules(args map[string]any, key string) []string {
	out := []string{}
	if list, ok := args[key].([]any); ok {
		for _, item := range list {
			if rule, ok := item.(string); ok && rule != "" && len(rule) <= 1000 && len(out) < 200 {
				out = append(out, rule)
			}
		}
	}
	return out
}
