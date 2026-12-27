package extensions

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"woody/internal/redact"
)

const version = "2025-06-18"
const maxPacket = 1 << 20

type Server struct {
	Type, Command, URL string
	Disabled           bool
	Enabled            *bool
	EnvFile            string
	Args               []string
	Env, Headers       map[string]string
}
type Tool struct {
	Name, Description string
	InputSchema       json.RawMessage
}

func (s Server) Address() string {
	if s.URL != "" {
		return s.URL
	}
	b, _ := json.Marshal(append([]string{s.Command}, s.Args...))
	return string(b)
}
func (s Server) validate() error {
	bad := errors.New("不支持此服务配置")
	if s.Disabled || s.Enabled != nil && !*s.Enabled || s.EnvFile != "" || len(s.Env)+len(s.Headers) > 0 || redact.Environment().String(s.Address()) != s.Address() {
		return bad
	}
	if s.URL != "" {
		u, e := url.Parse(s.URL)
		if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || s.Command != "" || len(s.Args) > 0 {
			return bad
		}
		local := net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost"
		if u.Scheme != "https" && !(local && u.Scheme == "http") {
			return bad
		}
		if s.Type != "" && s.Type != "http" && s.Type != "streamable-http" {
			return bad
		}
	} else if s.Command == "" || s.Type != "" && s.Type != "stdio" {
		return bad
	}
	return nil
}

type exchange func([]byte, int) (json.RawMessage, error)

// A fresh session for each explicit operation. No background service,
// server-initiated sampling, automatic retries or credential inheritance.
func (s Server) session(ctx context.Context, repo string, run func(exchange) error) error {
	return s.sessionWith(ctx, repo, run, nil, 25*time.Second)
}

func (s Server) sessionWith(ctx context.Context, repo string, run func(exchange) error, env []string, timeout time.Duration) error {
	if err := s.validate(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var send exchange
	protocol := version
	if s.URL != "" {
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		session := ""
		send = func(payload []byte, id int) (json.RawMessage, error) {
			req, e := http.NewRequestWithContext(ctx, "POST", s.URL, bytes.NewReader(payload))
			if e != nil {
				return nil, errors.New("服务地址无效")
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if session != "" {
				req.Header.Set("Mcp-Session-Id", session)
			}
			if id != 1 {
				req.Header.Set("MCP-Protocol-Version", protocol)
			}
			resp, e := client.Do(req)
			if e != nil {
				return nil, errors.New("无法连接 MCP 服务")
			}
			defer resp.Body.Close()
			if resp.StatusCode/100 != 2 {
				return nil, fmt.Errorf("MCP HTTP %d", resp.StatusCode)
			}
			if id == 1 {
				session = resp.Header.Get("Mcp-Session-Id")
			}
			if id == 0 {
				return nil, nil
			}
			body := io.LimitReader(resp.Body, maxPacket)
			if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
				return receive(bufio.NewReaderSize(body, maxPacket), id, true)
			}
			var raw json.RawMessage
			if json.NewDecoder(body).Decode(&raw) != nil {
				return nil, errors.New("MCP 响应无效或过大")
			}
			return response(raw, id)
		}
	} else {
		cmd := exec.CommandContext(ctx, s.Command, s.Args...)
		cmd.Dir = repo
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
		cmd.Env = append(cmd.Env, env...)
		cmd.WaitDelay = time.Second
		in, e := cmd.StdinPipe()
		if e != nil {
			return e
		}
		out, e := cmd.StdoutPipe()
		if e != nil {
			return e
		}
		if cmd.Start() != nil {
			return errors.New("启动失败，请检查本机程序路径")
		}
		stop := context.AfterFunc(ctx, func() { out.Close(); in.Close() })
		defer func() { stop(); in.Close(); out.Close(); cancel(); cmd.Wait() }()
		reader := bufio.NewReaderSize(out, maxPacket)
		send = func(payload []byte, id int) (json.RawMessage, error) {
			if _, e := in.Write(append(payload, '\n')); e != nil {
				return nil, errors.New("写入 MCP 进程失败")
			}
			if id == 0 {
				return nil, nil
			}
			return receive(reader, id, false)
		}
	}
	init, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": version, "capabilities": struct{}{}, "clientInfo": map[string]string{"name": "Woody", "version": "1"}}})
	raw, e := send(init, 1)
	if e != nil {
		return e
	}
	var hello struct{ ProtocolVersion string }
	if json.Unmarshal(raw, &hello) != nil {
		return errors.New("无法识别 MCP 握手")
	}
	switch hello.ProtocolVersion {
	case version, "2025-03-26", "2025-11-25":
		protocol = hello.ProtocolVersion
	default:
		return errors.New("MCP 协议版本不受支持")
	}
	if _, e = send([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), 0); e != nil {
		return e
	}
	return run(send)
}

func receive(reader *bufio.Reader, id int, sse bool) (json.RawMessage, error) {
	for range 128 {
		line, e := reader.ReadSlice('\n')
		if e != nil {
			return nil, errors.New("MCP 响应中断或超过上限")
		}
		if sse {
			line = bytes.TrimSpace(line)
			if !bytes.HasPrefix(line, []byte("data:")) {
				continue
			}
			line = line[5:]
		}
		var head struct{ Method string }
		if json.Unmarshal(line, &head) != nil {
			return nil, errors.New("无法解析 MCP 响应")
		}
		if head.Method != "" {
			continue
		}
		return response(line, id)
	}
	return nil, errors.New("MCP 通知过多")
}
func response(data []byte, id int) (json.RawMessage, error) {
	var reply struct {
		JSONRPC string
		ID      int
		Error   *struct{ Code int }
		Result  json.RawMessage
	}
	if json.Unmarshal(data, &reply) != nil || reply.JSONRPC != "2.0" || reply.ID != id {
		return nil, errors.New("MCP 响应编号或格式不符")
	}
	if reply.Error != nil {
		return nil, fmt.Errorf("MCP 请求失败 · %d", reply.Error.Code)
	}
	return reply.Result, nil
}
func (s Server) Tools(ctx context.Context, repo string) ([]Tool, error) {
	return s.listTools(ctx, repo, nil, 25*time.Second)
}
func (s Server) listTools(ctx context.Context, repo string, env []string, timeout time.Duration) ([]Tool, error) {
	var tools []Tool
	e := s.sessionWith(ctx, repo, func(send exchange) error {
		params := map[string]string{}
		for page := 2; page <= 9; page++ {
			payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "tools/list", "params": params, "id": page})
			data, e := send(payload, page)
			if e != nil {
				return e
			}
			var result struct {
				Tools      []Tool
				NextCursor string
			}
			if json.Unmarshal(data, &result) != nil || result.Tools == nil {
				return errors.New("服务未返回工具列表")
			}
			for _, t := range result.Tools {
				if t.Name == "" || len(tools) >= 256 {
					return errors.New("工具名称为空或工具超过 256 项")
				}
				tools = append(tools, t)
			}
			if result.NextCursor == "" {
				return nil
			}
			params["cursor"] = result.NextCursor
		}
		return errors.New("工具列表超过 8 页")
	}, env, timeout)
	if e != nil {
		return nil, e
	}
	return tools, nil
}

func (s Server) Call(ctx context.Context, repo, name, args string) (string, error) {
	var input map[string]json.RawMessage
	if len(args) > 32000 || json.Unmarshal([]byte(args), &input) != nil || input == nil {
		return "", errors.New("参数必须是 JSON 对象，最多 32 KB")
	}
	var text []string
	e := s.session(ctx, repo, func(send exchange) error {
		payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "tools/call", "params": map[string]any{"name": name, "arguments": input}, "id": 2})
		raw, e := send(payload, 2)
		if e != nil {
			return e
		}
		var result struct {
			IsError           bool
			Content           []struct{ Type, Text string }
			StructuredContent json.RawMessage
		}
		if json.Unmarshal(raw, &result) != nil || result.IsError {
			return errors.New("MCP 工具返回失败")
		}
		for _, part := range result.Content {
			if part.Type == "text" {
				text = append(text, part.Text)
			}
		}
		if len(text) == 0 && len(result.StructuredContent) > 0 {
			text = append(text, string(result.StructuredContent))
		}
		return nil
	})
	if e != nil {
		return "", e
	}
	value := strings.TrimSpace(strings.Join(text, "\n"))
	if len(value) > 32000 || value == "" {
		return "", errors.New("工具没有可引用文本，或结果超过 32 KB")
	}
	return redact.Environment().String(value), nil
}
