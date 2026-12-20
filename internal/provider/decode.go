package provider

import (
	"encoding/json"
	"errors"
	"strings"

	"woody/internal/agent"
)

type metrics struct {
	Total      int `json:"total_tokens"`
	CacheRead  int `json:"cache_read_input_tokens"`
	CacheWrite int `json:"cache_creation_input_tokens"`
	Window     int `json:"context_window"`

	In          int `json:"input_tokens"`
	Out         int `json:"output_tokens"`
	Prompt      int `json:"prompt_tokens"`
	Completion  int `json:"completion_tokens"`
	PromptCount int `json:"promptTokenCount"`
	TotalCount  int `json:"totalTokenCount"`
}
type block struct {
	Type, Text, Name, Arguments string
	Input                       json.RawMessage
	FunctionCall                *struct {
		Name string
		Args json.RawMessage
	}
	Content, Summary []block
	Thought          bool
}
type message struct {
	Content   string
	Refusal   string
	ToolCalls []struct{ Function block } `json:"tool_calls"`
}
type packet struct {
	Window               int `json:"context_window"`
	Type, Status         string
	Error                json.RawMessage
	Usage, UsageMetadata metrics
	Message, Response    struct{ Usage metrics }
	Delta                json.RawMessage
	Content, Output      []block
	Choices              []struct {
		Message, Delta message
		Finish         string `json:"finish_reason"`
	}
	Candidates []struct {
		Content      struct{ Parts []block }
		FinishReason string
	}
	PromptFeedback struct{ BlockReason string }
	Stop           string `json:"stop_reason"`
}

// Never surface raw reasoning, tool input or provider-private thought blocks.
func (r *CallResult) addSummary(s string) {
	const limit = 4096
	if len(r.Summary) >= limit {
		return
	}
	if n := limit - len(r.Summary); len(s) > n {
		s = strings.ToValidUTF8(s[:n], "") + "…"
	}
	r.Summary += s
}

func decode(b []byte, r *CallResult) (string, bool, error) {
	var p packet
	if json.Unmarshal(b, &p) != nil {
		return "", false, errors.New("响应格式无法识别，请检查接口协议")
	}
	if p.Type == "error" || p.Type == "response.failed" || p.Status == "failed" || len(p.Error) > 0 && string(p.Error) != "null" {
		return "", false, agent.ClassifyCall(0, string(b)).Wrap(errors.New("模型服务返回错误"))
	}
	blocked := errors.New("服务拒绝了此请求，请检查内容和权限")
	if p.PromptFeedback.BlockReason != "" || p.Stop == "refusal" {
		return "", false, blocked
	}
	truncated := errors.New("回答达到输出上限，请调高上限或缩小任务")
	if p.Status == "incomplete" || p.Type == "response.incomplete" || p.Stop == "max_tokens" {
		return "", false, truncated
	}
	if p.Window > 0 {
		r.Usage.Window = p.Window
	}
	for _, u := range []metrics{p.Usage, p.UsageMetadata, p.Message.Usage, p.Response.Usage} {
		if u.Window > 0 {
			r.Usage.Window = u.Window
		}
		r.Usage.Input = max(r.Usage.Input, u.PromptCount, u.In, u.Prompt)
		r.Usage.Output = max(r.Usage.Output, u.TotalCount-u.PromptCount, u.Out, u.Completion)
		// Messages reports cached input separately, including in message_start.
		// Keep it out of the existing uncached pricing calculation.
		r.Usage.cached = max(r.Usage.cached, max(0, u.CacheRead)+max(0, u.CacheWrite))
		r.Usage.Used = max(r.Usage.Used, u.Total, u.TotalCount, r.Usage.Input+r.Usage.cached+r.Usage.Output)
		r.Usage.Reported = r.Usage.Input+r.Usage.cached > 0 || u.Total > 0 || u.TotalCount > 0 || r.Usage.Reported
	}
	var text strings.Builder
	add := func(name string, args []byte) error {
		var e Edit
		if name != toolName {
			return r.action(name, args)
		}
		if len(r.Edits) >= 64 || json.Unmarshal(args, &e) != nil || e.Path == "" || e.Old == "" {
			return errors.New("无效的替换工具参数")
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(args, &fields) != nil || len(fields["new"]) == 0 || fields["new"][0] != '"' {
			return errors.New("工具未提供替换内容")
		}
		r.Edits = append(r.Edits, e)
		return nil
	}
	switch p.Type {
	case "content_block_delta", "message_delta":
		var d struct {
			Text           string
			PromptFeedback struct{ BlockReason string }
			Stop           string `json:"stop_reason"`
		}
		if len(p.Delta) > 0 && json.Unmarshal(p.Delta, &d) != nil {
			return "", false, errors.New("消息片段无效")
		}
		if d.Stop == "max_tokens" {
			return "", false, truncated
		}
		text.WriteString(d.Text)
	case "response.reasoning_summary_text.delta":
		var summary string
		if json.Unmarshal(p.Delta, &summary) == nil {
			r.addSummary(summary)
		}
	case "response.output_text.delta":
		var t string
		if json.Unmarshal(p.Delta, &t) != nil {
			return "", false, errors.New("消息片段无效")
		}
		text.WriteString(t)
	}
	blocks := append(p.Content, p.Output...)
	if len(p.Candidates) > 0 {
		switch p.Candidates[0].FinishReason {
		case "SAFETY", "BLOCKLIST", "PROHIBITED_CONTENT", "RECITATION":
			return "", false, blocked
		case "MAX_TOKENS":
			return "", false, truncated
		}
		blocks = append(blocks, p.Candidates[0].Content.Parts...)
	}
	for _, part := range blocks {
		switch {
		case part.Thought || part.Type == "thinking" || part.Type == "redacted_thinking":
			continue
		case part.Type == "reasoning":
			for _, s := range part.Summary {
				if s.Type == "summary_text" {
					r.addSummary(s.Text + "\n")
				}
			}
		case part.Type == "tool_use":
			if err := add(part.Name, part.Input); err != nil {
				return "", false, err
			}
		case part.Type == "function_call":
			if err := add(part.Name, []byte(part.Arguments)); err != nil {
				return "", false, err
			}
		case part.FunctionCall != nil:
			if err := add(part.FunctionCall.Name, part.FunctionCall.Args); err != nil {
				return "", false, err
			}
		case part.Type == "message":
			for _, c := range part.Content {
				if c.Type == "refusal" {
					return "", false, blocked
				}
				if c.Type == "output_text" {
					text.WriteString(c.Text)
				}
			}
		default:
			text.WriteString(part.Text)
		}
	}
	if len(p.Choices) > 0 {
		c := p.Choices[0]
		if c.Finish == "content_filter" || c.Message.Refusal != "" || c.Delta.Refusal != "" {
			return "", false, blocked
		}
		if c.Finish == "length" {
			return "", false, truncated
		}
		text.WriteString(c.Delta.Content + c.Message.Content)
		for _, tool := range c.Message.ToolCalls {
			if err := add(tool.Function.Name, []byte(tool.Function.Arguments)); err != nil {
				return "", false, err
			}
		}
	}
	return text.String(), p.Type == "response.completed" || p.Type == "message_stop" || len(p.Candidates) > 0 && p.Candidates[0].FinishReason == "STOP", nil
}

func decodeOllama(data []byte, r *CallResult) (string, bool, error) {
	var p struct {
		Done    bool
		Reason  string `json:"done_reason"`
		Error   string
		Message struct {
			Content string
			Calls   []json.RawMessage `json:"tool_calls"`
		}
		Input  int `json:"prompt_eval_count"`
		Output int `json:"eval_count"`
	}
	if json.Unmarshal(data, &p) != nil {
		return "", false, errors.New("响应格式无法识别，请检查接口协议")
	}
	if p.Error != "" {
		return "", false, agent.ClassifyCall(0, p.Error).Wrap(errors.New("模型服务返回错误"))
	}
	if len(p.Message.Calls) > 0 {
		return "", false, errors.New("只读请求不允许工具调用")
	}
	if p.Reason == "length" {
		return "", false, errors.New("回答达到输出上限，请调高上限或缩小任务")
	}
	if p.Done && p.Input > 0 && p.Output >= 0 {
		r.Usage = Usage{Input: p.Input, Output: p.Output, Used: p.Input + p.Output, Reported: true}
	}
	return p.Message.Content, p.Done, nil
}
