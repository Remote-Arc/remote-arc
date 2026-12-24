package agent

import (
	"context"
	"errors"
	"strings"
)

// Never log request arguments or returned file contents. These may contain secrets.
func CleanMessage(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 && r != '\t' {
			return -1
		}
		return r
	}, s)
}
func failureClass(e error) string {
	s := e.Error()
	switch {
	case strings.Contains(s, "Safety Guard"):
		return "blocked by command safety guard"
	case strings.Contains(s, "Blocked by Remote Arc") || strings.Contains(s, "permission mode"):
		return "blocked by device policy"
	case strings.Contains(s, "FILE_CHANGED") || strings.Contains(s, "changed again") || strings.Contains(s, "checkpoint changed"):
		return "concurrent change detected"
	case errors.Is(e, errCallUnfinished):
		return "not finished when its answer was due; still going on"
	case errors.Is(e, context.Canceled):
		return "cancelled"
	case errors.Is(e, context.DeadlineExceeded):
		return "deadline exceeded"
	default:
		return "operation failed; see tool response"
	}
}
