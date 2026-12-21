package runner

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"woody/internal/agent"
)

// ACP starts one v1 stdio session per turn. Woody owns the conversation
// history. An adapter never inherits a session from another project or Pal.
type ACP struct {
	inspect       func([]string)
	Approval      string
	Ask           func(context.Context, Permission) bool
	Inputs        []Media // Validated PNG and PCM WAV bytes for this read-only turn only.
	OnMedia       func([]Media, int)
	OnUsage       func(used, size int)
	Binary        string
	Args          []string
	Model, Effort string
}

// Probe stops at initialization. It neither creates a session nor sends a prompt.
func (a ACP) Probe(ctx context.Context) error {
	_, err := a.exchange(ctx, nil, "", nil, true)
	return err
}

// Inspect opens a disposable session and selects the model without prompting.
func (a ACP) Inspect(ctx context.Context) (levels []string, err error) {
	a.Effort = ""
	a.inspect = func(opts []string) { levels = opts }
	_, err = a.exchange(ctx, nil, "", nil, false)
	return
}
func (a ACP) Run(ctx context.Context, task *agent.Request, prompt string, delta func(string)) (string, error) {
	return a.exchange(ctx, task, prompt, delta, false)
}
func (a ACP) exchange(ctx context.Context, task *agent.Request, prompt string, delta func(string), probe bool) (string, error) {
	if probe || a.inspect != nil {
		a.Inputs = nil
	} else if task != nil && len(a.Inputs) != 0 {
		return "", errors.New("仅只读对话支持附件")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var cmd *exec.Cmd
	var activate, finish, abandon func()
	var dir string
	if task == nil {
		var err error
		dir, err = os.MkdirTemp("", "woody-acp-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		cmd = exec.CommandContext(ctx, a.Binary, a.Args...)
		cmd.Dir = dir
	} else {
		var ok bool
		dir = task.Repo
		cmd, activate, finish, abandon, ok = straceCommand(ctx, a.Binary, a.Args, dir, task.TraceWrites)
		if !ok && task.Disposable {
			cmd = exec.CommandContext(ctx, a.Binary, a.Args...)
			cmd.Dir = dir
			activate, finish, abandon = func() {}, func() {}, func() {}
		} else if !ok {
			return "", errors.New("无法启用写入追踪，请检查 strace 与系统权限，未启动 CLI")
		}
		defer func() {
			if cmd.Process == nil {
				abandon()
			}
		}()
	}
	cmd.WaitDelay = 2 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	defer stdout.Close()
	// Do not echo login prompts, tokens or diagnostics from adapter stderr.
	var diag cappedLog
	cmd.Stderr = &diag
	if err = cmd.Start(); err != nil {
		return "", err
	}
	if task != nil {
		if task.OnTraceActive != nil {
			task.OnTraceActive()
		}
		activate()
	}
	// A child retaining the pipe after the server exits must not block cancellation.
	stop := context.AfterFunc(ctx, func() { stdout.Close(); stdin.Close() })
	defer stop()
	c := acpClient{in: bufio.NewScanner(stdout), out: json.NewEncoder(stdin), delta: delta, usage: a.OnUsage}
	if task != nil {
		c.permission = func(p acpPermission) string { return a.decide(ctx, task, p) }
	}
	limit := 4 << 20
	if task == nil && a.OnMedia != nil && !probe && a.inspect == nil {
		c.media = &mediaCollector{}
		limit = 12 << 20
	}
	c.in.Buffer(make([]byte, 4096), limit)
	err = c.initialize()
	if err == nil && !probe {
		err = c.run(a, dir, prompt, task == nil)
	}
	stdin.Close()
	stdout.Close()
	deadline := time.AfterFunc(2*time.Second, cancel)
	waitErr := cmd.Wait()
	deadline.Stop()
	if task != nil {
		finish()
		if reason := straceFailure(diag.String()); reason != "" && task.OnTraceLost != nil {
			task.OnTraceLost(reason)
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", err
	}
	if waitErr != nil {
		return "", errors.New("ACP 进程异常退出")
	}
	if c.media != nil {
		a.OnMedia(c.media.items, c.media.skipped)
	}
	return redactor().String(c.text.String()), nil
}

type cappedLog struct{ strings.Builder }

func (b *cappedLog) Write(p []byte) (int, error) {
	if rest := 65536 - b.Len(); rest > 0 {
		b.Builder.Write(p[:min(rest, len(p))])
	}
	return len(p), nil
}

type acpClient struct {
	prompts    object
	media      *mediaCollector
	permission func(acpPermission) string
	usage      func(used, size int)
	in         *bufio.Scanner
	out        *json.Encoder
	id         int
	session    string
	delta      func(string)
	text       strings.Builder
}
type object = map[string]any
type acpMessage struct {
	ID     json.RawMessage
	Method string
	Error  *struct {
		Code    int
		Message string
	}
	Result json.RawMessage
	Params struct {
		SessionID string
		acpPermission
		Update struct {
			SessionUpdate string
			Used, Size    *int
			Content       json.RawMessage
			Status        string
		}
	}
}

func (c *acpClient) call(method string, params object, dest any) error {
	c.id++
	if err := c.out.Encode(object{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params}); err != nil {
		return err
	}
	for c.in.Scan() {
		var m acpMessage
		if json.Unmarshal(c.in.Bytes(), &m) != nil {
			return errors.New("ACP 返回了无效数据")
		}
		if m.Method != "" {
			if len(m.ID) > 0 {
				// A permission belongs to this one prompt. No client filesystem or terminal RPCs.
				resp := object{"jsonrpc": "2.0", "id": m.ID}
				if m.Method == "session/request_permission" {
					outcome := object{"outcome": "cancelled"}
					if method == "session/prompt" && c.session != "" && m.Params.SessionID == c.session && c.permission != nil {
						if choice := c.permission(m.Params.acpPermission); choice != "" {
							outcome = object{"outcome": "selected", "optionId": choice}
						}
					}
					resp["result"] = object{"outcome": outcome}
				} else {
					resp["error"] = object{"code": -32601, "message": "Unsupported client method"}
				}
				if err := c.out.Encode(resp); err != nil {
					return err
				}
			} else if m.Method == "session/update" && method == "session/prompt" && m.Params.SessionID == c.session {
				u := m.Params.Update
				if u.SessionUpdate == "usage_update" && c.usage != nil && u.Used != nil && u.Size != nil && *u.Used >= 0 && *u.Size > 0 {
					c.usage(*u.Used, *u.Size)
				}
				if u.SessionUpdate == "tool_call" || u.SessionUpdate == "tool_call_update" {
					if c.media != nil && u.Status == "completed" {
						c.media.tool(u.Content)
					}
					continue
				}
				if u.SessionUpdate == "agent_message_chunk" {
					var block contentBlock
					if json.Unmarshal(u.Content, &block) != nil {
						return errors.New("ACP 返回了无效数据")
					}
					if block.Type != "text" {
						if c.media != nil {
							c.media.add(block)
						}
						continue
					}
					if c.text.Len()+len(block.Text) > 1<<20 {
						return errors.New("ACP 回复过长")
					}
					c.text.WriteString(block.Text)
					if c.delta != nil {
						c.delta(redactor().String(c.text.String()))
					}
				}
			}
			continue
		}
		if string(m.ID) != fmt.Sprint(c.id) {
			return errors.New("ACP 响应编号不匹配")
		}
		if m.Error != nil {
			e := fmt.Errorf("ACP %s (%d)", method, m.Error.Code)
			if method == "session/prompt" {
				return agent.ClassifyCall(0, m.Error.Message).Wrap(e)
			}
			return e
		}
		if len(m.Result) == 0 || dest != nil && json.Unmarshal(m.Result, dest) != nil {
			return errors.New("ACP 响应格式错误")
		}
		return nil
	}
	if errors.Is(c.in.Err(), bufio.ErrTooLong) {
		return errors.New("ACP 回复过长")
	}
	return errors.New("请检查 CLI 登录与版本")
}
func (c *acpClient) initialize() error {
	var hello map[string]json.RawMessage
	if err := c.call("initialize", object{"protocolVersion": 1, "clientCapabilities": object{}, "clientInfo": object{"name": "woody", "version": "1"}}, &hello); err != nil {
		return err
	}
	if string(hello["protocolVersion"]) != "1" {
		return errors.New("需要 ACP v1")
	}
	// Capability names are case-sensitive. Missing or malformed declarations
	// leave text available but grant no permission to send an attachment.
	c.prompts = nil
	var caps object
	if json.Unmarshal(hello["agentCapabilities"], &caps) == nil {
		c.prompts, _ = caps["promptCapabilities"].(object)
	}
	return nil
}

func (c *acpClient) promptBlocks(prompt string, inputs []Media) ([]object, error) {
	invalid := errors.New("对话附件无效或超出限制")
	if len(inputs) > 4 {
		return nil, invalid
	}
	blocks := []object{{"type": "text", "text": prompt}}
	total := 0
	for _, input := range inputs {
		if len(input.Data) == 0 || len(input.Data) > 8<<20 || total+len(input.Data) > 16<<20 {
			return nil, invalid
		}
		total += len(input.Data)
		var kind string
		switch input.MIME {
		case "image/png":
			if c.prompts["image"] != true {
				return nil, errors.New("此 ACP 未声明支持图片输入")
			}
			kind = "image"
		case "audio/wav":
			if c.prompts["audio"] != true {
				return nil, errors.New("此 ACP 未声明支持音频输入")
			}
			kind = "audio"
		default:
			return nil, invalid
		}
		// encoding/json emits []byte as inline standard base64.
		blocks = append(blocks, object{"type": kind, "mimeType": input.MIME, "data": input.Data})
	}
	return blocks, nil
}

func (c *acpClient) run(a ACP, dir, prompt string, read bool) error {
	blocks, err := c.promptBlocks(prompt, a.Inputs)
	if err != nil {
		return err
	}
	var session struct {
		SessionID     string
		ConfigOptions []acpOption
		Modes         struct{ AvailableModes []struct{ ID string } }
	}
	if err := c.call("session/new", object{"cwd": dir, "mcpServers": []string{}}, &session); err != nil {
		return err
	}
	if session.SessionID == "" {
		return errors.New("ACP 未创建会话")
	}
	c.session = session.SessionID
	if read {
		for _, m := range session.Modes.AvailableModes {
			if m.ID == "read-only" || m.ID == "plan" {
				if err := c.call("session/set_mode", object{"sessionId": c.session, "modeId": m.ID}, nil); err != nil {
					return err
				}
				break
			}
		}
	}
	for _, setting := range []struct{ category, value string }{{"model", a.Model}, {"thought_level", a.Effort}} {
		if setting.value == "" {
			continue
		}
		id := ""
		for _, opt := range session.ConfigOptions {
			if opt.Category == setting.category || opt.ID == setting.category {
				if setting.category == "thought_level" && len(opt.Options) > 0 && !opt.has(setting.value) {
					return errors.New("此 ACP 未提供推理强度选项")
				}
				id = opt.ID
				break
			}
		}
		if id != "" {
			var updated struct{ ConfigOptions []acpOption }
			if err := c.call("session/set_config_option", object{"sessionId": c.session, "configId": id, "value": setting.value}, &updated); err != nil {
				return err
			}
			if updated.ConfigOptions != nil {
				session.ConfigOptions = updated.ConfigOptions
			}
		} else if setting.category == "model" {
			if err := c.call("session/set_model", object{"sessionId": c.session, "modelId": a.Model}, nil); err != nil {
				return err
			}
		} else {
			return errors.New("此 ACP 未提供推理强度选项")
		}
	}
	if a.inspect != nil {
		var levels []string
		for _, opt := range session.ConfigOptions {
			if opt.Category == "thought_level" || opt.ID == "thought_level" {
				for _, v := range []string{"off", "none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra", "persistent"} {
					if opt.has(v) {
						levels = append(levels, v)
					}
				}
			}
		}
		a.inspect(levels)
		return nil
	}
	var response struct{ StopReason string }
	if err := c.call("session/prompt", object{"sessionId": c.session, "prompt": blocks}, &response); err != nil {
		return err
	}
	if response.StopReason != "end_turn" {
		return errors.New("ACP 未正常完成本轮请求")
	}
	return nil
}

type acpOption struct {
	ID, Category, Value string
	Options             []acpOption
}

func (o acpOption) has(v string) bool {
	for _, item := range o.Options {
		if item.Value == v || item.has(v) {
			return true
		}
	}
	return false
}
