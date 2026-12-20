// Package lsp runs explicitly configured language servers on short-lived
// copies of selected sources. Servers are trusted local executables.
package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type object = map[string]any
type packet struct {
	ID     json.RawMessage
	Method string
	Params json.RawMessage
	Result json.RawMessage
	Error  json.RawMessage
}
type client struct {
	in        *bufio.Reader
	out       io.Writer
	id        int
	uri       string
	published []diagnostic
	received  bool
}

var invalid = errors.New("invalid language server response")

func (c *client) send(msg object) error {
	msg["jsonrpc"] = "2.0"
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(c.out, "Content-Length: %d\r\n\r\n", len(b)); err != nil {
		return err
	}
	_, err = c.out.Write(b)
	return err
}

func readPacket(in *bufio.Reader) (packet, error) {
	var msg packet
	size := -1
	for i := 0; i < 16; i++ {
		b, e := in.ReadSlice('\n')
		if e != nil {
			return msg, e
		}
		line := strings.TrimSpace(string(b))
		if line == "" {
			if size <= 0 || size > 4<<20 {
				return msg, invalid
			}
			body := make([]byte, size)
			if _, e = io.ReadFull(in, body); e != nil {
				return msg, e
			}
			err := json.Unmarshal(body, &msg)
			return msg, err
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return msg, invalid
		}
		if strings.EqualFold(key, "Content-Length") {
			if size != -1 {
				return msg, invalid
			}
			size, e = strconv.Atoi(strings.TrimSpace(value))
			if e != nil || size <= 0 {
				return msg, invalid
			}
		}
	}
	return msg, invalid
}

// Never execute server commands, edit the workspace or return host settings.
func (c *client) next() (packet, error) {
	m, err := readPacket(c.in)
	if err != nil || m.Method == "" {
		return m, err
	}
	if len(m.ID) > 0 {
		response := object{"id": m.ID}
		switch m.Method {
		case "workspace/configuration":
			var p struct{ Items []json.RawMessage }
			if json.Unmarshal(m.Params, &p) != nil || len(p.Items) > 128 {
				return m, invalid
			}
			response["result"] = make([]any, len(p.Items))
		case "window/workDoneProgress/create", "client/registerCapability", "client/unregisterCapability":
			response["result"] = nil
		default:
			response["error"] = object{"code": -32601, "message": "unsupported"}
		}
		return m, c.send(response)
	}
	if m.Method == "textDocument/publishDiagnostics" {
		var p struct {
			URI         string
			Diagnostics []diagnostic
			Version     *int
		}
		if json.Unmarshal(m.Params, &p) == nil && uriKey(p.URI) == uriKey(c.uri) && uriKey(c.uri) != "" && p.Diagnostics != nil && (p.Version == nil || *p.Version == 1) {
			c.published = p.Diagnostics
			c.received = true
		}
	}
	return m, nil
}

func (c *client) request(method string, params any) (json.RawMessage, error) {
	c.id++
	if e := c.send(object{"id": c.id, "method": method, "params": params}); e != nil {
		return nil, e
	}
	for {
		msg, e := c.next()
		if e != nil {
			return nil, e
		}
		if msg.Method != "" || string(msg.ID) != strconv.Itoa(c.id) {
			continue
		}
		if len(msg.Error) > 0 || len(msg.Result) == 0 {
			return nil, invalid
		}
		return msg.Result, nil
	}
}
