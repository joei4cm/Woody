package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"woody/internal/agent"
	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/link"
)

type inspectionRun struct {
	reader            speaker
	session           *core.Session
	started, finished time.Time
	task, phase, diff string
	cancel            context.CancelFunc
	view              link.Inspection
}

// Refer to host-issued row numbers only. A model cannot choose a local
// path or turn a suggestion into an executable operation.
type inspectInput struct {
	prior   map[int]string
	text    string
	refs    []link.Finding
	partial bool
}

const inspectionBudget = 22000

func prepareInspection(r *core.Review, root string) inspectInput {
	var input inspectInput
	if len(r.Diff) > navigationBytes || len(r.Files) > 256 || strings.Count(r.Diff, "\n") > 50000 {
		return input
	}
	patch := reviewPatch(r.Diff, "", root)
	if strings.Count(patch, "\n") != strings.Count(r.Diff, "\n") {
		return input
	}
	sections := splitDiff(patch)
	var b strings.Builder
	fmt.Fprintf(&b, "verification=%s\n", r.TestStatus)
	const budget = inspectionBudget
	for _, name := range r.Files {
		s := sections[name]
		stem, _, _ := strings.Cut(strings.ToLower(path.Base(name)), ".")
		if s == nil || !sourcePath(name) || stem == "credentials" || stem == "secrets" || len(name) > 300 || s.added+s.removed == 0 {
			input.partial = true
			continue
		}
		if b.Len()+len(name)+16 > budget {
			input.partial = true
			break
		}
		fmt.Fprintf(&b, "\nfile %q\n", name)
		for j, row := range assets.PatchLines(s.lines) {
			if b.Len()+len(row.Text)+32 > budget || len(input.refs) >= 512 {
				input.partial = true
				input.text = b.String()
				return input
			}
			switch row.Kind {
			case '+', '-':
				line := row.New
				if row.Kind == '-' {
					line = -row.Old
				}
				if line == 0 {
					continue
				}
				input.refs = append(input.refs, link.Finding{File: name, Line: line, Row: j + 1, PageRow: s.start + j})
				fmt.Fprintf(&b, "[%d] %s\n", len(input.refs), row.Text)
			case ' ', '@':
				fmt.Fprintln(&b, row.Text)
			}
		}
	}
	input.text = b.String()
	return input
}

func (in inspectInput) parse(text, root string) ([]link.Finding, error) {
	bad := errors.New("审查结果无法定位，请重试")
	var response struct {
		Findings []struct {
			Ref, Prior            int
			Severity, Reason, Fix string
		}
	}
	if len(text) > 64000 || json.Unmarshal([]byte(text), &response) != nil || response.Findings == nil || len(response.Findings) > 8 {
		return nil, bad
	}
	var out []link.Finding
	used := map[int]bool{}
	for _, item := range response.Findings {
		if item.Ref < 1 || item.Ref > len(in.refs) || (item.Severity != "high" && item.Severity != "medium" && item.Severity != "low") {
			return nil, bad
		}
		p := in.refs[item.Ref-1]
		if item.Prior != 0 {
			if file, ok := in.prior[item.Prior]; !ok || used[item.Prior] || file != p.File {
				return nil, bad
			}
			p.IssueID = item.Prior
			used[item.Prior] = true
		}
		p.Severity = item.Severity
		p.Reason = limited(reviewPatch(strings.TrimSpace(item.Reason), "", root), 360)
		p.Fix = limited(reviewPatch(strings.TrimSpace(item.Fix), "", root), 360)
		if p.Reason == "" || p.Fix == "" || strings.ContainsRune(p.Reason+p.Fix, 0) {
			return nil, bad
		}
		out = append(out, p)
	}
	return out, nil
}

func (m *Model) independent(id string, task *core.Task) bool {
	if task == nil || id == "" || id == "fake" || id == task.AgentRef.ID || id == "provider:"+task.AgentRef.ID || id == m.selectedID || id == task.Assignee.ID {
		return false
	}
	for _, p := range m.parts {
		if id == p.Member {
			return false
		}
	}
	if m.batch != nil {
		for _, j := range m.batch.Jobs {
			if id == j.Member {
				return false
			}
			for _, b := range j.Backups {
				if b.Member == id {
					return false
				}
			}
		}
	}
	cfg, _ := m.binding(id)
	return cfg.Transport == "" && cfg.CLIArgs == ""
}

func (m *Model) currentInspection() *link.Inspection {
	run := m.inspection
	if run == nil {
		return nil
	}
	v := m.session.Live()
	if run.session != m.session || v.Task == nil || v.Review == nil || v.Task.ID != run.task || v.Phase != run.phase || v.Review.Diff != run.diff || v.Review.Stale {
		m.stopInspection()
		return nil
	}
	// Never mutate an already projected snapshot.
	result := run.view
	return &result
}
func (m *Model) stopInspection() {
	if m.inspection != nil && m.inspection.cancel != nil {
		m.inspection.cancel()
	}
	m.inspection = nil
}

func (m *Model) inspectReview(id, language string) error {
	if m.cycleActive() {
		return changed
	}
	m.cycle = nil
	return m.inspect(id, language, nil)
}

func (m *Model) inspect(id, language string, cycle *repairCycle) error {
	v := m.session.Live()
	if current := m.currentInspection(); current != nil && current.Running {
		return changed
	}
	if v.Review == nil || v.Review.Stale || v.Review.TestStatus == core.TestRunning || !m.independent(id, v.Task) {
		return changed
	}
	s, ok := m.readSpeaker(id)
	if !ok {
		return changed
	}
	if err := m.session.CheckReview(); err != nil {
		return err
	}
	root := m.repoPath
	in := prepareInspection(v.Review, root)
	if len(in.refs) == 0 {
		return errors.New("没有可复核的文本差异")
	}
	if len(language) > 16 || strings.IndexFunc(language, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-') }) >= 0 {
		language = ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	if cycle != nil && !cycle.sameReader(s) {
		cancel()
		return changed
	}
	if cycle != nil {
		in.addPrior(cycle.view.Issues)
	}
	run := &inspectionRun{reader: s, started: time.Now(), session: m.session, task: v.Task.ID, phase: v.Phase, diff: v.Review.Diff, cancel: cancel, view: link.Inspection{Name: limited(scrub(s.name), 96), Running: true, Partial: in.partial}}
	m.inspection = run
	go func() {
		defer cancel()
		res, err := readReply(ctx, s.cli, s.bin, s.cfg, agent.InspectionPrompt+"\nLanguage: "+language, in.text, nil)
		var findings []link.Finding
		problem := ""
		if err != nil {
			problem = "复核失败，请检查成员连接"
		} else {
			findings, err = in.parse(res.Text, root)
			if err != nil {
				problem = err.Error()
			}
		}
		if len(findings) > 0 {
			patch := reviewPatch(run.diff, "", root)
			for i := range findings {
				p := &findings[i]
				p.Page, p.PageRow = link.PatchPoint(patch, p.PageRow)
			}
		}
		m.mu.Lock()
		defer m.poke()
		defer m.mu.Unlock()
		if m.inspection != run || m.currentInspection() == nil {
			m.finishCycle(cycle, "审查已变化，请重新核对")
			return
		}
		if run.session.CheckReview() != nil {
			m.stopInspection()
			m.finishCycle(cycle, "审查已变化，请重新核对")
			return
		}
		run.finished = time.Now()
		run.view.Running = false
		run.view.Findings = findings
		run.view.Error = problem
		run.cancel = nil
		if cycle != nil {
			m.afterInspection(cycle, run)
		}
	}()
	return nil
}
