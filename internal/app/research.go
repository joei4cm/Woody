package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"woody/internal/app/assets"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/agent"
	"woody/internal/workspace"
)

// The research notebook never becomes the active project thread. In
// particular a paired client sees only its explicitly shared repository.
type researchSpace struct {
	library               noteLibrary
	query                 string
	sessions              []*notebook
	current               *notebook
	browse, handoff       bool
	source, path, problem string
	preview               *excerpt
	task                  projectTransfer
}
type projectTransfer struct {
	id, text string
	appendTo string
}
type excerpt struct {
	project, name, path, body string
	directory                 bool
}
type exchange struct{ question, answer, member, name, sources, files string }
type notebook struct {
	room                           assets.DraftRoom
	outline                        assets.Outline
	reading                        assets.ReadingPoint
	input                          *mediaInput
	next                           assets.NextPrompt
	retryBase                      int
	lastIsolated                   bool
	lastSource, lastModel          string
	find                           transcriptFind
	summary, usage                 string
	repeatable                     bool
	isolated, inspect, sample      bool
	setup, hideSetup               bool
	draft, member, problem, stream string
	turns                          []exchange
	refs                           []excerpt
	cancel                         context.CancelFunc
	scroll                         ui.ScrollState
	follow, reveal, focus          bool
}

func (m *Model) newNotebook() {
	n := &notebook{member: m.selectedID}
	r := &m.research
	r.query = ""
	r.sessions = append([]*notebook{n}, r.sessions...)
	r.current = n
}

func (m *Model) researchProject(id string) (workspace.Project, bool) {
	for _, p := range m.projects {
		if p.ID == id && p.Kind == workspace.KindGitRepo && p.RootPath != "" {
			return p, true
		}
	}
	return workspace.Project{}, false
}

// Materialize a bounded, explicitly previewed snapshot. Reopening a repo
// or changing files cannot silently change the bytes sent on the next turn.
func (m *Model) previewExcerpt() {
	r := &m.research
	r.preview = nil
	p, ok := m.researchProject(r.source)
	if !ok {
		r.problem = "先选择一个已登记的代码项目"
		return
	}
	path := filepath.Clean(strings.TrimSpace(r.path))
	info, err := os.Lstat(p.RootPath)
	if err != nil || !info.IsDir() {
		r.problem = "项目目录不可用，或指向符号链接"
		return
	}
	text, err := fileContext(p.RootPath, path)
	if err != nil {
		r.problem = err.Error()
		return
	}
	r.problem = ""
	fi, e := os.Lstat(filepath.Join(p.RootPath, path))
	r.preview = &excerpt{p.ID, p.Name, path, scrub(text), e == nil && fi.IsDir()}
}

func (n *notebook) addRef(x excerpt) {
	for i, r := range n.refs {
		if x.project == r.project && x.path == r.path {
			n.refs[i] = x
			return
		}
	}
	n.refs = append(n.refs, x)
}

func (n *notebook) context() ([]exchange, []excerpt) {
	if n.isolated {
		return nil, nil
	}
	return n.turns[max(0, len(n.turns)-6):], n.refs
}

func (n *notebook) selectSpeaker(id string) {
	if n.member != id && (len(n.turns) > 0 || len(n.refs) > 0) {
		n.isolated = true
		n.inspect = true
	}
	n.member = id
}

func (n *notebook) prompt(q string) (string, string, error) {
	var b strings.Builder
	history, refs := n.context()
	for _, t := range history {
		fmt.Fprintf(&b, "历史提问 %q\n%s 的历史回答 %q\n", t.question, t.name, t.answer)
	}
	var labels []string
	for i, r := range refs {
		label := fmt.Sprintf("%s / %s", r.name, r.path)
		labels = append(labels, label)
		fmt.Fprintf(&b, "[资料 %d · 项目 %q · 路径 %q]\n%q\n", i+1, r.name, r.path, r.body)
	}
	fmt.Fprintf(&b, "本轮问题 %q", q)
	if b.Len() > 64000 {
		return "", "", errors.New("内容超过 64 KB，请减少引用或新建会话")
	}
	return scrub(b.String()), strings.Join(labels, "  ·  "), nil
}

func (m *Model) askResearch(n *notebook) { m.askNotebook(n, false) }

func (n *notebook) canRegenerate() bool {
	return n.input == nil && n.repeatable && n.retryBase < len(n.turns) && n.lastIsolated == n.isolated && n.cancel == nil && n.draft == "" && len(n.refs) == 0 && len(n.turns) > 0 && n.turns[len(n.turns)-1].member == n.member
}

func (m *Model) askNotebook(n *notebook, retry bool) {
	q := strings.TrimSpace(n.draft)
	input := n
	if retry {
		if !n.canRegenerate() {
			return
		}
		q = n.turns[len(n.turns)-1].question
		input = &notebook{isolated: n.isolated, turns: n.turns[:n.retryBase]}
	}
	s, ok := m.readSpeaker(n.member)
	if !ok || q == "" || n.cancel != nil {
		return
	}
	if retry && (n.lastSource != modelSource(s.cfg, s.cli) || n.lastModel != contextModel(s.cfg, s.cli)) {
		n.problem = "接入已变更，请重新选择"
		return
	}
	attachment := n.input
	if problem := attachment.check(mediaRecipient(s.id, s.cli, s.bin, s.cfg)); problem != "" {
		n.problem = problem
		return
	}
	base, isolated := len(input.turns), input.isolated
	prompt, labels, err := input.prompt(q)
	if err != nil {
		n.problem = err.Error()
		return
	}
	sys := agent.ConversationPrompt(memberPrompt(s.cfg), labels != "")
	ctx, cancel := context.WithTimeout(context.Background(), chatTimeout(s.cli))
	n.cancel = cancel
	n.turns = append(n.turns, exchange{question: q, member: s.id, name: s.name, sources: labels})
	n.draft, n.problem, n.input = "", "", nil
	n.reveal, n.inspect = true, false
	go func() {
		defer cancel()
		answer := "演示 · 已收到只读资料。"
		var summary, usage string
		var media chatMedia
		var e error
		if s.cli != "fake" {
			res, callErr := m.readMedia(ctx, attachment, s.cli, s.bin, s.cfg, sys, prompt, func(part string) {
				m.mu.Lock()
				n.stream = scrub(part)
				n.follow = true
				m.mu.Unlock()
				m.poke()
			}, media.accept)
			answer, e = scrub(res.Text), callErr
			if e == nil {
				media.parent = attachment
				answer = media.store(ctx, m, answer)
			}
			summary = scrub(res.Summary)
			if s.cli == "" || res.Usage.Reported {
				usage = res.Usage.Label()
			}
		}
		m.mu.Lock()
		n.cancel = nil
		n.stream = ""
		n.follow = true
		if ctx.Err() != nil || e != nil || strings.TrimSpace(answer) == "" {
			n.problem = "没有收到回答，请检查成员接入后重试"
			if attachment != nil && e != nil {
				n.problem = scrub(e.Error())
			}
			if n.draft == "" {
				n.input = attachment
			}
			if ctx.Err() != nil {
				n.problem = "请求已停止"
			}
			n.turns = n.turns[:len(n.turns)-1]
			if n.draft != "" {
				q += "\n" + n.draft
			}
			n.draft = q
		} else {
			n.turns[len(n.turns)-1].answer = answer
			n.turns[len(n.turns)-1].files = media.publish(m, nil)
			n.summary, n.usage, n.repeatable = summary, usage, attachment == nil && labels == ""
			n.retryBase, n.lastIsolated = base, isolated
			n.lastSource, n.lastModel = modelSource(s.cfg, s.cli), contextModel(s.cfg, s.cli)
		}
		media.discard()
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) transferDraft() {
	r := &m.research
	t := r.task
	p, ok := m.researchProject(t.id)
	if !ok || !m.canSwitchRepo() || strings.TrimSpace(t.text) == "" {
		return
	}
	r.handoff = false
	if t.id == m.currentProjectID && m.repoPath == p.RootPath && m.repoError == "" {
		m.finishTransfer(t)
		return
	}
	m.requestSwitch(projectSwitch{project: t.id, path: p.RootPath, transfer: &t})
}

func (m *Model) finishTransfer(t projectTransfer) {
	if m.currentProjectID != t.id || m.repoPath == "" || !m.canSwitchRepo() {
		if m.research.current == nil {
			return
		}
		m.research.current.problem = "打开的项目与目标不一致，未追加草稿"
		m.page = pageResearch
		return
	}
	m.inRoom = false
	m.dispatchWorkgroup = false
	m.page = pageDM
	m.focusMode = false
	if t.appendTo == "" || m.draft != t.appendTo || !plainTarget(m.thread()) {
		m.holdDraft()
	}
	m.thread().mode = executeMode
	m.panels().Editor.Hidden = false
	m.appendDraft(t.text)
	m.thread().showLatest = true
}

// Registering a reference must not replace the execution session, change
// its protection baseline, or revoke devices paired to the current project.
func (m *Model) pickReferenceProject(n *notebook) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择参考项目", Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		m.mu.Lock()
		n.problem = ""
		if err = m.registerReference(paths[0]); err != nil {
			n.problem = err.Error()
		}
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) registerReference(path string) error {
	root, err := filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(root) || m.ws == nil {
		return errors.New("无法登记项目目录")
	}
	meta, err := os.Lstat(filepath.Join(root, ".git"))
	if err != nil || !meta.IsDir() && !meta.Mode().IsRegular() {
		return errors.New("请选择 Git 仓库根目录")
	}
	if _, err = m.ws.CreateProject(filepath.Base(root), workspace.KindGitRepo, root); err != nil {
		return err
	}
	m.reloadWorkspace()
	return nil
}

func plainTarget(t *thread) bool {
	return t.input == nil && t.reply == "" && t.proposal == "" && t.extraText == "" && len(t.attachments) == 0
}
