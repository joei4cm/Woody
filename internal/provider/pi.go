package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/redact"
)

// Pi orchestrates the model loop. The only tool exposed by Woody records a
// proposal; apiEdit validates and publishes the complete batch after exit.
const proposalTool = `export default function (pi) {
  pi.registerTool({
    name: "replace_text", label: "Propose edit", description: %s,
    parameters: %s,
    async execute(id, args) {
      return {content:[{type:"text",text:"Proposal staged for host validation. Do not repeat."}],details:args}
    }
  })
}`

func generatePi(ctx context.Context, a ConfiguredAgent, system, user string, tools bool, delta func(string)) (CallResult, error) {
	r := a.Connection()
	if r.Window != 0 || r.Temperature != "" || !ValidModel(a.ModelID) {
		return CallResult{}, errors.New("请检查接入设置")
	}
	bin, err := exec.LookPath("pi")
	if err != nil {
		return CallResult{}, agent.Unavailable.Wrap(errors.New("找不到可执行文件"))
	}
	dir, err := os.MkdirTemp("", "woody-pi-")
	if err != nil {
		return CallResult{}, err
	}
	defer os.RemoveAll(dir)
	api := map[string]string{Chat: "openai-completions", Messages: "anthropic-messages", Responses: "openai-responses", Gemini: "google-generative-ai"}[r.Protocol]
	base := r.Base
	if r.Protocol == Messages {
		base = strings.TrimSuffix(base, "/v1")
	}
	profile := obj{"id": a.ModelID, "name": a.ModelID, "reasoning": r.Reasoning != "" && r.Reasoning != "off", "contextWindow": r.Context, "maxTokens": r.MaxOutput, "input": []string{"text"}}
	config := obj{"providers": obj{"woody": obj{"api": api, "baseUrl": base, "apiKey": "WOODY_PROVIDER_KEY", "models": []obj{profile}}}}
	data, err := json.Marshal(config)
	if err != nil {
		return CallResult{}, err
	}
	if err = os.WriteFile(filepath.Join(dir, "models.json"), data, 0600); err != nil {
		return CallResult{}, err
	}
	args := []string{"-p", "--mode", "json", "--no-session", "--offline", "--no-extensions", "--no-skills", "--no-context-files", "--no-prompt-templates", "--provider", "woody", "--model", a.ModelID}
	if system != "" {
		path := filepath.Join(dir, "system.md")
		if err = os.WriteFile(path, []byte(system), 0600); err != nil {
			return CallResult{}, err
		}
		args = append(args, "--system-prompt", path)
	}
	if tools {
		schema, _ := json.Marshal(toolSchema())
		description, _ := json.Marshal(toolHelp)
		path := filepath.Join(dir, "propose.ts")
		if err = os.WriteFile(path, []byte(fmt.Sprintf(proposalTool, description, schema)), 0600); err != nil {
			return CallResult{}, err
		}
		args = append(args, "--no-builtin-tools", "--extension", path)
	} else {
		args = append(args, "--no-tools")
	}
	if r.Reasoning != "" {
		args = append(args, "--thinking", r.Reasoning)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	key := os.Getenv(r.KeyEnv)
	rd := redact.New([]string{key}, r.Base)
	if key == "" {
		key = "local"
	}
	for _, name := range []string{"PATH", "HOME", "SystemRoot", "TEMP", "TMP", "LANG", "LC_ALL", "SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS"} {
		if v, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	cmd.Env = append(cmd.Env, "PI_CODING_AGENT_DIR="+dir, "WOODY_PROVIDER_KEY="+key)
	cmd.Stdin = strings.NewReader(user)
	cmd.WaitDelay = 2 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return CallResult{}, err
	}
	start := time.Now()
	if err = cmd.Start(); err != nil {
		return CallResult{}, err
	}
	stop := context.AfterFunc(ctx, func() { stdout.Close() })
	defer stop()
	res, parseErr := piEvents(stdout, tools, func(s string) {
		if delta != nil && !r.NoStream {
			delta(rd.String(s))
		}
	})
	if parseErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if parseErr != nil {
		return CallResult{}, parseErr
	}
	if ctx.Err() != nil {
		return CallResult{}, ctx.Err()
	}
	if waitErr != nil {
		return CallResult{}, errors.New("请检查 CLI 登录与版本")
	}
	if res.Text == "" && len(res.Edits) == 0 {
		return CallResult{}, errors.New("模型没有返回文本")
	}
	res.Text = rd.String(res.Text)
	res.Usage.Cost = (float64(res.Usage.Input)*r.InputRate + float64(res.Usage.Output)*r.OutputRate) / 1e6
	for _, edit := range res.Edits {
		if rd.String(edit.New) != edit.New {
			return CallResult{}, errors.New("替换越界、重复或无法唯一定位，未写入文件")
		}
	}
	res.Model, res.Endpoint, res.DurationMs = a.ModelID, "pi/"+api, time.Since(start).Milliseconds()
	return res, nil
}

func piEvents(r io.Reader, tools bool, delta func(string)) (CallResult, error) {
	var res CallResult
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 2<<20)
	var partial strings.Builder
	for sc.Scan() {
		var ev struct {
			Type, ToolName        string
			IsError               bool
			Result                struct{ Details Edit }
			AssistantMessageEvent struct{ Type, Delta string }
			Message               struct {
				Role, StopReason, ErrorMessage string
				Content                        []struct{ Type, Text string }
				Usage                          struct{ Input, Output, CacheRead, CacheWrite, TotalTokens int }
			}
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			return CallResult{}, errors.New("响应格式无法识别，请检查接口协议")
		}
		switch ev.Type {
		case "message_update":
			if ev.AssistantMessageEvent.Type == "text_delta" && !tools && delta != nil {
				partial.WriteString(ev.AssistantMessageEvent.Delta)
				if partial.Len() > 1<<20 {
					return CallResult{}, errors.New("读取响应失败")
				}
				delta(partial.String())
			}
		case "tool_execution_end":
			if !tools || ev.ToolName != toolName || ev.IsError || len(res.Edits) >= 64 {
				return CallResult{}, errors.New("替换越界、重复或无法唯一定位，未写入文件")
			}
			res.Edits = append(res.Edits, ev.Result.Details)
		case "message_end":
			m := ev.Message
			if m.Role != "assistant" {
				continue
			}
			if m.StopReason == "error" || m.StopReason == "aborted" || m.StopReason == "length" {
				return CallResult{}, agent.ClassifyCall(0, m.ErrorMessage).Wrap(errors.New("模型服务返回错误"))
			}
			var text strings.Builder
			for _, v := range m.Content {
				if v.Type == "text" {
					text.WriteString(v.Text)
				}
			}
			res.Text = text.String()
			u := m.Usage
			used := max(u.TotalTokens, u.Input+u.Output+u.CacheRead+u.CacheWrite)
			res.Usage = Usage{Used: used, Input: u.Input, Output: u.Output, Reported: used > 0}
		}
	}
	return res, sc.Err()
}
