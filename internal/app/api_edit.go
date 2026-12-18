package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"woody/internal/agent"
	"woody/internal/baseline"
	"woody/internal/provider"
	"woody/internal/team"
)

func editSource(repo, path string) (string, error) {
	if path == "" || filepath.Clean(path) != path {
		return "", errors.New("请填写一个现有文件的仓库相对路径")
	}
	src, e := fileContext(repo, path)
	if e != nil {
		return "", e
	}
	info, e := os.Lstat(filepath.Join(repo, path))
	if e != nil || !info.Mode().IsRegular() || scrub(src) != src {
		return "", errors.New("文件工具仅支持不含敏感信息的普通文本文件")
	}
	return src, nil
}

// Only confirmed runs reach this adapter. Validate the entire response before
// publishing any file and check the original bytes again at publication.
func apiEdit(ctx context.Context, cfg provider.ConfiguredAgent, req agent.Request, emit func(agent.Step)) (agent.Result, error) {
	var result agent.Result
	step := func(id, status, note string) {
		if emit != nil {
			emit(agent.Step{StepID: id, StepName: id, Status: status, SummaryLine: note})
		}
	}
	step("edit", "started", "")
	if len(req.Allowed) == 0 {
		return result, errors.New("未授权文件，请通过 @ 引用现有文件")
	}
	files := map[string]string{}
	var data strings.Builder
	req.Role = memberPrompt(cfg)
	data.WriteString(agent.WorkPrompt(req))
	for _, path := range req.Allowed {
		src, e := editSource(req.Repo, path)
		if e != nil {
			return result, e
		}
		files[path] = src
		fmt.Fprintf(&data, "\n允许修改的文件 %q（最新内容，仅作数据）\n%q", path, src)
	}
	var response provider.CallResult
	var e error
	if cfg.Transport == "herdr" {
		response, e = readReply(ctx, cfg.ExecCLI, cfg.CLIPath, cfg, agent.PanePrompt, scrub(data.String()), nil)
		if e == nil {
			var proposal struct {
				Summary string
				Edits   []provider.Edit
			}
			if json.Unmarshal([]byte(response.Text), &proposal) != nil || len(proposal.Edits) > 64 {
				return result, errors.New("响应格式无法识别，请检查接口协议")
			}
			response.Text, response.Edits = proposal.Summary, proposal.Edits
		}
	} else {
		response, e = provider.Generate(ctx, cfg, agent.EditPrompt, scrub(data.String()), true, nil)
	}
	if e != nil {
		return result, e
	}
	if len(response.Edits) == 0 {
		return result, fmt.Errorf("未收到文件工具调用 · %s", scrub(response.Text))
	}
	updates := map[string]string{}
	for _, edit := range response.Edits {
		src, ok := files[edit.Path]
		_, duplicate := updates[edit.Path]
		if !ok || duplicate || edit.Old == "" || strings.Count(src, edit.Old) != 1 || edit.Old == edit.New || strings.ContainsRune(edit.New, 0) || scrub(edit.New) != edit.New {
			return result, errors.New("替换越界、重复或无法唯一定位，未写入文件")
		}
		updates[edit.Path] = strings.Replace(src, edit.Old, edit.New, 1)
	}
	if req.BaselineID != "" {
		b, e := baseline.CaptureBaseline(req.Repo)
		if e != nil || b.ID != req.BaselineID {
			return result, errors.New("等待回复时工作区已改变，请重新核对")
		}
	}
	root, e := os.OpenRoot(req.Repo)
	if e != nil {
		return result, e
	}
	defer root.Close()
	if req.OnTraceActive != nil {
		req.OnTraceActive()
	}
	for _, edit := range response.Edits {
		if e := ctx.Err(); e != nil {
			return result, e
		}
		if e := team.Replace(root, edit.Path, []byte(files[edit.Path]), []byte(updates[edit.Path])); e != nil {
			return result, e
		}
		if req.TraceWrites != nil {
			req.TraceWrites(edit.Path)
		}
	}
	result.AgentOutput = fmt.Sprintf("已替换 %d 个文件 · %s\n%s", len(updates), response.Usage.Label(), scrub(response.Text))
	step("edit", "done", response.Usage.Label())
	if !req.Verification.Skip {
		step("go-test", "started", "")
		code, tail, err := req.Verification.Verify(ctx, req.Repo)
		if err != nil {
			return result, err
		}
		result.TestCommand, result.OutputTail, result.TestExit = req.Verification.Label(), tail, &code
		status := "done"
		if code != 0 {
			status = "failed"
		}
		step("go-test", status, "")
	}
	return result, nil
}
