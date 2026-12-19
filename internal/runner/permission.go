package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"woody/internal/agent"
)

type Permission struct{ Task, Repo, Title, Kind, Input string }
type acpPermission struct {
	ToolCall struct {
		ToolCallID, Title, Kind string
		Locations               []struct{ Path string }
		RawInput                json.RawMessage
	}
	Options []struct{ Kind, OptionID string }
}

// Only a concrete read/edit on one explicitly referenced existing file is
// eligible. A title, a command, or a bare location hint is not authority.
func (p acpPermission) scoped(req *agent.Request) bool {
	t := p.ToolCall
	if (t.Kind != "read" && t.Kind != "edit") || len(t.Locations) != 1 {
		return false
	}
	var in map[string]json.RawMessage
	if json.Unmarshal(t.RawInput, &in) != nil {
		return false
	}
	path := ""
	for k, v := range in {
		switch k {
		case "path", "file_path", "filePath":
			if path != "" || json.Unmarshal(v, &path) != nil || path == "" {
				return false
			}
		case "old_string", "new_string", "oldString", "newString", "content", "replace_all", "offset", "limit":
		default:
			return false
		}
	}
	if path == "" || path != t.Locations[0].Path || filepath.Clean(path) != path {
		return false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(req.Repo, path)
	}
	rel, err := filepath.Rel(req.Repo, path)
	if err != nil || !filepath.IsLocal(rel) || !slices.Contains(req.Allowed, rel) {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == ".git" || strings.HasPrefix(part, ".env") {
			return false
		}
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (a ACP) decide(ctx context.Context, req *agent.Request, p acpPermission) string {
	t := p.ToolCall
	if req == nil || ctx.Err() != nil || a.Approval == "deny" || t.ToolCallID == "" {
		return ""
	}
	once := ""
	for _, option := range p.Options {
		if option.Kind == "allow_once" && option.OptionID != "" {
			once = option.OptionID
			break
		}
	}
	if once == "" {
		return ""
	}
	for _, o := range p.Options {
		if o.OptionID == once && o.Kind != "allow_once" {
			return ""
		}
	}
	if a.Approval == "scope" && p.scoped(req) {
		return once
	}
	if a.Ask == nil || len(t.RawInput) > 8192 || len(t.Title) > 512 {
		return ""
	}
	rd := redactor()
	detail, _ := json.Marshal(t.Locations)
	repo := req.Repo
	if req.Disposable && req.Origin != "" {
		repo = req.Origin
	}
	ask := Permission{Task: req.TaskID, Repo: repo, Title: rd.String(t.Title), Kind: rd.String(t.Kind), Input: rd.String(string(detail) + "\n" + string(t.RawInput))}
	if a.Ask(ctx, ask) && ctx.Err() == nil {
		return once
	}
	return ""
}
