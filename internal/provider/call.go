package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"woody/internal/agent"
	"woody/internal/redact"
)

type Usage struct {
	// Window is runtime capacity, when reported. Used is the last request's
	// token footprint, not a sum across overlapping conversation turns.
	Window, Used  int
	cached        int
	Reported      bool
	Input, Output int
	Cost          float64
	Priced        bool
}

func (u Usage) Label() string {
	if u.Input+u.Output == 0 {
		return "未返回用量"
	}
	s := fmt.Sprintf("输入 %d · 输出 %d tokens", u.Input, u.Output)
	if u.Priced {
		s += fmt.Sprintf(" · 约 $%.5f", u.Cost)
	}
	return s
}

type CallResult struct {
	Summary               string // Public provider summary, separate from text and subsequent prompts.
	Actions               []Action
	workspace             bool
	Text, Model, Endpoint string
	DurationMs            int64
	Usage                 Usage
	Edits                 []Edit
}
type Edit struct{ Path, Old, New string }
type obj = map[string]any

func Complete(ctx context.Context, model, system, user string) (CallResult, error) {
	return Generate(ctx, ConfiguredAgent{ModelID: model}, system, user, false, nil)
}

// Can only be requested by an explicitly confirmed execution. The app
// validates every proposed replacement against its approved file set.
func toolSchema() obj {
	return obj{"type": "object", "properties": obj{"path": obj{"type": "string"}, "old": obj{"type": "string"}, "new": obj{"type": "string"}}, "required": []string{"path", "old", "new"}, "additionalProperties": false}
}

const toolName = "replace_text"
const toolHelp = "Replace a unique exact nonempty passage in one approved existing file. Multiple edits must not overlap and must match the original snapshot."

func baseRequest(r Route, model, system, user string, stream, tools bool) (string, obj) {
	base := r.Base
	fn := obj{"name": toolName, "description": toolHelp, "parameters": toolSchema()}
	switch r.Protocol {
	case Messages:
		if !strings.HasSuffix(base, "/v1") {
			base += "/v1"
		}
		body := obj{"model": model, "system": system, "max_tokens": r.MaxOutput, "messages": []obj{{"role": "user", "content": user}}, "stream": stream}
		if tools {
			body["tools"] = []obj{{"name": toolName, "description": toolHelp, "input_schema": toolSchema()}}
		}
		return base + "/messages", body
	case Gemini:
		action := ":generateContent"
		if stream {
			action = ":streamGenerateContent?alt=sse"
		}
		body := obj{"systemInstruction": obj{"parts": []obj{{"text": system}}}, "contents": []obj{{"role": "user", "parts": []obj{{"text": user}}}}, "generationConfig": obj{"maxOutputTokens": r.MaxOutput}}
		if tools {
			delete(fn["parameters"].(obj), "additionalProperties")
			body["tools"] = []obj{{"functionDeclarations": []obj{fn}}}
		}
		return base + "/models/" + url.PathEscape(strings.TrimPrefix(model, "models/")) + action, body
	case Responses:
		body := obj{"model": model, "instructions": system, "input": user, "max_output_tokens": r.MaxOutput, "store": false, "stream": stream}
		if tools {
			fn["type"] = "function"
			body["tools"] = []obj{fn}
		}
		return base + "/responses", body
	default:
		body := obj{"model": model, "messages": []obj{{"role": "system", "content": system}, {"role": "user", "content": user}}, "stream": stream}
		if strings.HasPrefix(base, "https://api.openai.com/") {
			body["max_completion_tokens"] = r.MaxOutput
		} else {
			body["max_tokens"] = r.MaxOutput
		}
		if stream {
			body["stream_options"] = obj{"include_usage": true}
		}
		if tools {
			body["tools"] = []obj{{"type": "function", "function": fn}}
		}
		return base + "/chat/completions", body
	}
}

func Generate(ctx context.Context, a ConfiguredAgent, system, user string, tools bool, delta func(string)) (CallResult, error) {
	return generate(ctx, a, system, user, tools, delta, false, nil)
}
func generate(ctx context.Context, a ConfiguredAgent, system, user string, tools bool, delta func(string), workspace bool, image []byte) (CallResult, error) {
	return generateRequest(ctx, a, system, user, tools, delta, workspace, image, nil)
}

// A non-nil token identifies a pre-validated, frozen, non-streaming probe.
// In particular, no metadata request may consume an extra trial call.
func generateRequest(ctx context.Context, a ConfiguredAgent, system, user string, tools bool, delta func(string), workspace bool, image []byte, probeToken *string) (CallResult, error) {
	var result CallResult
	result.workspace = workspace
	probe := probeToken != nil
	if !probe {
		if err := a.Ready(); err != nil {
			return result, err
		}
	}
	if tools && !a.Route.Edit {
		return result, errors.New("此成员未启用文件工具")
	}
	r := a.Connection()
	var token string
	if probe {
		token = *probeToken
	} else {
		token = os.Getenv(r.KeyEnv)
	}
	rd := redact.New([]string{token}, r.Base)
	if utf8.RuneCountInString(system+user) > r.Context-r.MaxOutput {
		return result, errors.New("超过上下文限制，请缩短消息或引用")
	}
	if r.Engine == "pi" {
		return generatePi(ctx, a, system, user, tools, delta)
	}
	stream := delta != nil && !r.NoStream && !tools
	endpoint, payload := request(r, a.ModelID, system, user, stream, tools)
	if workspace {
		addWorkspaceTools(r.Protocol, payload)
	}
	// The OpenAI-compatible Ollama endpoint ignores num_ctx. Use its native
	// chat protocol only for an explicit, validated local read-only request.
	native := r.Window != 0
	if native {
		if tools || !a.LocalOllama() || r.Window != r.Context {
			return result, errors.New("请检查接入设置")
		}
		endpoint = strings.TrimSuffix(r.Base, "/v1") + "/api/chat"
		options := obj{"num_ctx": r.Window, "num_predict": r.MaxOutput}
		if temp, ok := payload["temperature"]; ok {
			options["temperature"] = temp
		}
		payload = obj{"model": a.ModelID, "stream": stream, "messages": payload["messages"], "options": options}
		if r.Reasoning != "" {
			payload["think"] = r.Reasoning
		}
	}
	if image != nil {
		attachJPEG(payload, r.Protocol, native, user, image)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return result, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return result, errors.New("接口地址无效")
	}
	if probe {
		// Do not make a charged POST replayable.
		req.GetBody = nil
	}
	req.Header.Set("Content-Type", "application/json")
	authorize(req, r, token)
	start := time.Now()
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if fn, _ := ctx.Value(usageKey{}).(func(Usage)); fn != nil {
		defer func() { fn(result.Usage) }()
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, agent.Unavailable.Wrap(fmt.Errorf("连接失败 · %s", rd.URL(err.Error())))
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		kind := agent.ClassifyCall(resp.StatusCode, string(raw))
		return result, kind.Wrap(fmt.Errorf("接口返回 HTTP %d，请核对协议、模型、授权及配额", resp.StatusCode))
	}
	var lastDelta time.Time
	var sent int
	var text strings.Builder
	parseFrame := decode
	if native {
		parseFrame = decodeOllama
	}
	parse := func(b []byte) error {
		part, end, err := parseFrame(b, &result)
		if err != nil {
			return err
		}
		if part != "" {
			text.WriteString(part)
			if delta != nil && (sent == 0 || time.Since(lastDelta) >= 40*time.Millisecond) {
				lastDelta = time.Now()
				sent = text.Len()
				delta(rd.String(text.String()))
			}
		}
		if end {
			return io.EOF
		}
		return nil
	}
	limit := int64(8 << 20)
	if probe {
		// Reject oversized replies even when the prefix is valid JSON.
		limit = probeResponseBytes + 1
	}
	body := io.LimitReader(resp.Body, limit)
	if native && stream || !probe && strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		sc := bufio.NewScanner(body)
		sc.Buffer(make([]byte, 4096), 2<<20)
		ended := false
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			if !native {
				if !strings.HasPrefix(line, "data:") {
					continue
				}
				line = strings.TrimSpace(line[5:])
				if line == "[DONE]" {
					ended = true
					break
				}
			}
			if err := parse([]byte(line)); err == io.EOF {
				ended = true
				break
			} else if err != nil {
				return CallResult{}, err
			}
		}
		if sc.Err() != nil || !ended {
			return CallResult{}, agent.Unavailable.Wrap(errors.New("流式响应中断，未保存不完整回答"))
		}
	} else {
		raw, err := io.ReadAll(body)
		if err != nil || probe && len(raw) > probeResponseBytes {
			return result, agent.Unavailable.Wrap(errors.New("读取响应失败"))
		}
		if err = parse(raw); native && err == nil {
			return result, agent.Unavailable.Wrap(errors.New("读取响应失败"))
		} else if err != nil && err != io.EOF {
			return CallResult{}, err
		}
	}
	if probe && (len(result.Actions) > 0 || result.Usage.Output > r.MaxOutput) {
		return CallResult{}, errors.New("响应格式无法识别，请检查接口协议")
	}
	if !tools && len(result.Edits) > 0 {
		return CallResult{}, errors.New("只读请求不允许工具调用")
	}
	result.Text = rd.String(strings.TrimSpace(text.String()))
	if result.Text == "" && len(result.Edits) == 0 && len(result.Actions) == 0 {
		return result, agent.Unavailable.Wrap(errors.New("模型没有返回文本或工具操作"))
	}
	// Always flush the final complete answer after a burst of tokens.
	if delta != nil && sent < text.Len() {
		delta(result.Text)
	}
	result.Summary = rd.String(strings.TrimSpace(result.Summary))
	result.Model = a.ModelID
	result.Endpoint = r.Protocol
	result.DurationMs = time.Since(start).Milliseconds()
	if !probe && result.Usage.Window == 0 {
		result.Usage.Window = localWindow(ctx, a)
	}
	u := &result.Usage
	u.Priced = r.InputRate != 0 || r.OutputRate != 0
	u.Cost = (float64(u.Input)*r.InputRate + float64(u.Output)*r.OutputRate) / 1e6
	return result, nil
}

func authorize(req *http.Request, r Route, token string) {
	if r.Protocol == Messages {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	if token != "" {
		switch {
		case r.Protocol == Gemini:
			req.Header.Set("x-goog-api-key", token)
		case r.Protocol == Messages && !strings.HasSuffix(r.KeyEnv, "TOKEN"):
			req.Header.Set("x-api-key", token)
		default:
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
}

// Omit optional settings unless the user requested them. A provider may
// further restrict options by model. Never retry with different parameters.
func request(r Route, model, system, user string, stream, tools bool) (string, obj) {
	endpoint, body := baseRequest(r, model, system, user, stream, tools)
	options := body
	if r.Protocol == Gemini {
		options = body["generationConfig"].(obj)
	}
	if r.Temperature != "" {
		options["temperature"], _ = strconv.ParseFloat(r.Temperature, 64)
	}
	if e := r.Reasoning; e != "" {
		switch r.Protocol {
		case Responses:
			body["reasoning"] = obj{"effort": e}
			if !tools && e != "none" && strings.TrimRight(r.Base, "/") == "https://api.openai.com/v1" {
				body["reasoning"].(obj)["summary"] = "auto"
			}
		case Messages:
			body["output_config"] = obj{"effort": e}
		case Gemini:
			options["thinkingConfig"] = obj{"thinkingLevel": strings.ToUpper(e)}
		case Chat:
			body["reasoning_effort"] = e
		}
	}
	return endpoint, body
}

type usageKey struct{}

// ObserveUsage reports request counts and billing metadata without retaining
// prompts, results, or credentials. Parallel workers may call fn concurrently.
func ObserveUsage(ctx context.Context, fn func(Usage)) context.Context {
	return context.WithValue(ctx, usageKey{}, fn)
}
