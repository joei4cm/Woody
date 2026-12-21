package provider

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// Workspace tools are available only on the explicitly scoped native route.
// No model-specified command, environment or working directory is accepted.
type Action struct {
	Name                              string `json:"-"`
	Path, Query, Content, Destination string
	Line                              int
	Edits                             []Edit
}
type spec struct{ name, description, fields string }

var workspaceTools = []spec{
	{"list_directory", "List accessible project files below path. Use . for scope root.", "path"},
	{"read_file", "Read up to 100 lines starting at 1-based line.", "path line"},
	{"search_code", "Find a literal substring within approved text files.", "query"},
	{"find_symbol", "Find Go declarations and types by exact identifier, with lexical candidates for other languages.", "query"},
	{"find_references", "Find Go uses, call sites and affected tests grouped by declaration. Other languages use text matches.", "query"},
	{"inspect_symbol", "Resolve one identifier at a 1-based line to its definition and references. Go is built in. TS/JS, Python and Rust need a configured host LSP. Choose a unique occurrence.", "path line query"},
	{"diagnostics", "Get Go snapshot diagnostics or published TS/JS, Python and Rust LSP severity and locations. Partial evidence only, never a test result.", "path"},
	{"git_status", "List changed paths within approved scope. No history or credentials.", ""},
	{"create_file", "Create a new UTF-8 file inside an approved directory. Never overwrite.", "path content"},
	{"move_file", "Move a file read in this task to an unused name in scope.", "path destination"},
	{"apply_patch", "Propose disjoint exact replacements against the same snapshot.", "edits"},
}

func addWorkspaceTools(protocol string, body obj) {
	list := body["tools"].([]obj)
	if protocol == Gemini {
		list = list[0]["functionDeclarations"].([]obj)
	}
	for _, t := range workspaceTools {
		props := obj{}
		required := strings.Fields(t.fields)
		for _, key := range required {
			props[key] = obj{"type": "string"}
			if key == "line" {
				props[key] = obj{"type": "integer"}
			}
			if key == "edits" {
				item := toolSchema()
				if protocol == Gemini {
					delete(item, "additionalProperties")
				}
				props[key] = obj{"type": "array", "items": item}
			}
		}
		schema := obj{"type": "object", "properties": props, "required": required}
		if protocol != Gemini {
			schema["additionalProperties"] = false
		}
		fn := obj{"name": t.name, "description": t.description, "parameters": schema}
		switch protocol {
		case Messages:
			delete(fn, "parameters")
			fn["input_schema"] = schema
		case Gemini:
		case Responses:
			fn["type"] = "function"
		default:
			fn = obj{"type": "function", "function": fn}
		}
		list = append(list, fn)
	}
	if protocol == Gemini {
		body["tools"] = []obj{{"functionDeclarations": list}}
	} else {
		body["tools"] = list
	}
}

func (r *CallResult) action(name string, data []byte) error {
	invalid := errors.New("无效的替换工具参数")
	if !r.workspace || len(r.Actions) >= 32 {
		return invalid
	}
	for _, t := range workspaceTools {
		if t.name != name {
			continue
		}
		var fields map[string]json.RawMessage
		var a Action
		keys := strings.Fields(t.fields)
		if json.Unmarshal(data, &fields) != nil || fields == nil || len(fields) != len(keys) || json.Unmarshal(data, &a) != nil {
			return invalid
		}
		for _, key := range keys {
			if len(fields[key]) == 0 || string(fields[key]) == "null" {
				return invalid
			}
		}
		if name == "apply_patch" {
			var edits []map[string]json.RawMessage
			if json.Unmarshal(fields["edits"], &edits) != nil || len(edits) == 0 || len(edits) > 64 {
				return invalid
			}
			for _, edit := range edits {
				if len(edit) != 3 || len(edit["new"]) == 0 || edit["new"][0] != '"' {
					return invalid
				}
			}
		}
		a.Name = name
		r.Actions = append(r.Actions, a)
		return nil
	}
	return invalid
}
func GenerateCoding(ctx context.Context, a ConfiguredAgent, system, user string) (CallResult, error) {
	if !a.Route.Edit || a.Transport != "" || a.Route.Engine != "" {
		return CallResult{}, errors.New("请检查接入设置")
	}
	return generate(ctx, a, system, user, true, nil, true, nil)
}
