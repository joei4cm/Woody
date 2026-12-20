package app

import (
	"bytes"
	"encoding/json"
	"strings"

	"woody/internal/provider"
)

// Only surface assistant text from structured output. Tool, reasoning and
// session events can contain private details that do not belong in chat.
func cliReply(id string, data []byte) (provider.CallResult, error) {
	data = bytes.TrimSpace(data)
	if (id != "codex" && id != "claude") || !bytes.HasPrefix(data, []byte("{")) {
		// Plain-text CLI wrappers.
		return provider.CallResult{Text: scrub(string(data))}, nil
	}
	var result provider.CallResult
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var event struct {
			Type, Result string
			IsError      bool `json:"is_error"`
			Item         struct{ Type, Text string }
			Usage        struct {
				Input  int `json:"input_tokens"`
				Output int `json:"output_tokens"`
				Read   int `json:"cache_read_input_tokens"`
				Write  int `json:"cache_creation_input_tokens"`
			}
			ModelUsage map[string]struct{ ContextWindow int }
		}
		if err := dec.Decode(&event); err != nil {
			return provider.CallResult{}, err
		}
		switch event.Type {
		case "item.completed":
			if event.Item.Type == "agent_message" {
				result.Text = event.Item.Text
			}
		case "result", "turn.completed":
			if event.IsError {
				return provider.CallResult{}, errChatSource
			}
			u := event.Usage
			input := u.Input
			if id == "claude" {
				result.Text = event.Result
				// An aggregate across subagents is not an individual context window.
				if len(event.ModelUsage) > 1 {
					continue
				}
				for _, v := range event.ModelUsage {
					result.Usage.Window = max(0, v.ContextWindow)
				}
				input += max(0, u.Read) + max(0, u.Write)
			}
			// Codex already counts cached_input_tokens in input_tokens.
			if input > 0 && u.Output >= 0 {
				result.Usage.Input, result.Usage.Output = input, u.Output
				result.Usage.Used = input + u.Output
				result.Usage.Reported = true
			}
		}
	}
	result.Text = scrub(strings.TrimSpace(result.Text))
	return result, nil
}
