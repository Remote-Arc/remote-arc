package codingagent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// What this Agent knows of a message ends with it. Whether one was read before
// the Agent stopped is in the conversation's own file, which the coding agent
// writes: Claude Code with the id of what began a turn (`uuid`) or joined it
// (`source_uuid`), Codex with `client_id` in newer versions. What only waited is
// not there (checked against Claude Code 2.1.83 to 2.1.358 and Codex 0.135.0 to
// 0.180.0, which has no ids).

// readMessages answers which of these messages a conversation has. Nothing else
// of the file leaves the computer.
func readMessages(args map[string]any) (any, error) {
	ref := str(args, "session_ref")
	list, _ := args["message_ids"].([]any)
	if !uuid.MatchString(ref) || len(list) == 0 || len(list) > 100 {
		return nil, errors.New("agent_session_read needs the conversation's id, a UUID, and 1 to 100 message_ids")
	}
	asked := map[string]bool{}
	for _, value := range list {
		id, _ := value.(string)
		if !uuid.MatchString(id) {
			return nil, errors.New("message_ids must be UUIDs in lower case")
		}
		asked[id] = true
	}
	agent := str(args, "agent")
	files, err := conversationFiles(agent, str(args, "account"), ref)
	if err != nil {
		return nil, err
	}
	read := []string{}
	for _, file := range files {
		in, err := os.Open(file)
		if err != nil {
			return nil, err
		}
		err = eachLine(in, func(line []byte) {
			// Most lines name none of them, and one can hold megabytes.
			for id := range asked {
				if bytes.Contains(line, []byte(id)) && recorded(line, id) {
					read = append(read, id)
					delete(asked, id)
				}
			}
		})
		in.Close()
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{"read": read, "found": len(files) > 0}, nil
}

// conversationFiles finds the file, of whichever folder the agent worked in.
func conversationFiles(agent, account, ref string) ([]string, error) {
	home, variable, pattern := ".claude", "CLAUDE_CONFIG_DIR", filepath.Join("projects", "*", ref+".jsonl")
	switch agent {
	case "", "claude":
		agent = "claude"
	case "codex":
		home, variable, pattern = ".codex", "CODEX_HOME", filepath.Join("sessions", "*", "*", "*", "rollout-*-"+ref+".jsonl")
	default:
		return nil, errors.New("agent_session_read knows the conversations of Claude Code and Codex")
	}
	dir, err := accountPath(agent, account)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		dir = os.Getenv(variable)
	}
	if dir == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(user, home)
	}
	return filepath.Glob(filepath.Join(dir, pattern))
}

// recorded reports whether the line is that message, and not one that only
// names it, such as the answer after it.
func recorded(line []byte, id string) bool {
	var entry struct {
		Type       string `json:"type"`
		UUID       string `json:"uuid"`
		Attachment struct {
			Source string `json:"source_uuid"`
		} `json:"attachment"`
		Payload struct {
			Item struct {
				Type   string `json:"type"`
				Client string `json:"client_id"`
			} `json:"item"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &entry) != nil {
		return false
	}
	return (entry.Type == "user" && entry.UUID == id) || entry.Attachment.Source == id ||
		(entry.Payload.Item.Type == "UserMessage" && entry.Payload.Item.Client == id)
}

func eachLine(in io.Reader, do func([]byte)) error {
	reader := bufio.NewReaderSize(in, 1<<20)
	for {
		line, err := reader.ReadBytes('\n')
		do(line)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
