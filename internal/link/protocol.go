// Package link is the small, project-scoped protocol shared by Woody and
// its native companion. Never send a core session, event log or agent config.
package link

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const path = "/woody/v1/"
const (
	Plan    = "plan"
	Confirm = "confirm"
	Cancel  = "cancel"
)

var (
	errPreviewBusy = errors.New("preview decoder busy")
	errTransport   = errors.New("snapshot transport interrupted")
	ErrAccess      = errors.New("配对码无效或授权已结束，请在主机重新配对")
	ErrConflict    = errors.New("任务或权限已变化，请刷新后重新核对")
	ErrNetwork     = errors.New("连接失败，请检查 Tailscale、地址和主机共享状态")
)

type Step struct{ Title, Status string }
type Snapshot struct {
	Receipt                                 *Receipt   `json:",omitempty"`
	Paths                                   *Paths     `json:",omitempty"`
	Work                                    *Workbench `json:",omitempty"`
	Project, Branch, Agent, State           string
	Goal, Version, Verification             string
	Scope                                   []string
	Steps                                   []Step
	Files                                   []string
	Tests, Diff, Notice                     string
	Control, CanPlan, CanConfirm, CanCancel bool
}
type Command struct {
	Ticket                *WriteTicket `json:",omitempty"`
	Action, Version, Goal string
	Op                    *Operation `json:",omitempty"`
}
type pairing struct {
	Name  string
	Scope string `json:",omitempty"`
}
type grant struct {
	Paths   *Paths `json:",omitempty"`
	Token   string
	Expires time.Time
}

// Validate the transport before attaching a capability. Only a literal
// loopback URI can use plain HTTP, never an untrusted DNS name.
func Endpoint(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || (u.Path != "" && u.Path != "/") || (u.Scheme != "https" && !(u.Scheme == "http" && u.Hostname() == "127.0.0.1")) {
		return "", errors.New("请输入 HTTPS 主机地址，本机调试可用 http://127.0.0.1:端口")
	}
	return u.Scheme + "://" + u.Host, nil
}

type Client struct {
	optedIn    bool
	Endpoint   string
	Expires    time.Time
	token      string
	pin        string
	httpClient *http.Client
	routes     *routeState
}

func Pair(ctx context.Context, address, code, name string) (Client, error) {
	base, err := Endpoint(address)
	if err != nil {
		return Client{}, err
	}
	if DirectAddress(base) {
		return Client{}, ErrAccess
	}
	return pairWith(ctx, base, code, name, "", "")
}
func pairWith(ctx context.Context, base, code, name, scope, pin string) (Client, error) {
	var g grant
	c := Client{Endpoint: base, pin: pin, token: strings.TrimSpace(code)}
	if pin != "" {
		c.httpClient = directHTTP(pin, false)
	}
	err := c.call(ctx, "pair", pairing{strings.TrimSpace(name), scope}, &g)
	if err != nil {
		return Client{}, err
	}
	if len(g.Token) != 26 || g.Expires.IsZero() {
		return Client{}, ErrNetwork
	}
	c.token, c.Expires = g.Token, g.Expires
	c.initRoutes(g.Paths)
	return c, nil
}
func (c Client) Send(ctx context.Context, cmd Command) error {
	return c.call(ctx, "control", cmd, nil)
}
func (c Client) Disconnect(ctx context.Context) error {
	return c.call(ctx, "disconnect", struct{}{}, nil)
}

var transport = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func request(ctx context.Context, base, op, token string, input, out any) error {
	return sendRequest(ctx, transport, base, op, token, input, out)
}
func (c Client) call(ctx context.Context, op string, input, out any) error {
	// Mutations always use exactly one route. A lost response is reconciled
	// by the next snapshot, never by replaying the command.
	address := c.ActiveEndpoint()
	err := sendRequest(ctx, c.clientFor(address), address, op, c.token, input, out)
	if err == errTransport {
		return ErrNetwork
	}
	return err
}
func sendRequest(ctx context.Context, client *http.Client, base, op, token string, input, out any) error {
	var body io.Reader
	method := "GET"
	if input != nil {
		data, e := json.Marshal(input)
		if e != nil {
			return e
		}
		body = bytes.NewReader(data)
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, base+path+op, body)
	if e != nil {
		return ErrNetwork
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, e := client.Do(req)
	if e != nil {
		if op == "snapshot" {
			return errTransport
		}
		return ErrNetwork
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403:
		return ErrAccess
	case 422:
		var msg string
		if json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&msg) == nil && msg != "" {
			return errors.New(msg)
		}
		return ErrConflict
	case 429:
		if op == "node-preview" {
			return errPreviewBusy
		}
		return ErrNetwork
	case 409:
		return ErrConflict
	case 400:
		return errors.New("设备名称或任务描述无效")
	case 200:
		if out != nil {
			err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(out)
			if err == nil {
				return nil
			}
			if op == "snapshot" && (ctx.Err() != nil || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)) {
				return errTransport
			}
		}
	case 204:
		if out == nil {
			return nil
		}
	}
	return ErrNetwork
}
