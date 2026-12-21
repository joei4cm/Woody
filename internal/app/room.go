package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"woody/internal/app/assets"

	"github.com/egoist/mygo/ui"

	"woody/internal/discover"
	"woody/internal/provider"
)

type roomsState struct {
	inRoom bool
	rooms  map[string]*room
}
type post struct {
	Phase                        string `json:",omitempty"`
	ID, Name, Text, Quote, Usage string
	At                           time.Time
	Failed                       bool
}
type room struct {
	outline                                           assets.Outline
	next                                              assets.NextPrompt
	focus, search                                     bool
	scroll                                            ui.ScrollState
	posts                                             []post
	pendingBrief                                      string
	draft, query, host, mode, quote                   string
	targets                                           map[string]bool
	active, stream, notice, storageErr                string
	saved, confirmPause, confirmClear, reveal, follow bool
	path                                              string
}

func (r *room) startIdeas(brief string) {
	r.mode, r.pendingBrief = "ideas", ""
	clear(r.targets)
	brief = strings.TrimSpace(brief)
	if strings.TrimSpace(r.draft) == "" {
		r.draft = brief
	} else if !strings.Contains(r.draft, brief) {
		r.pendingBrief = brief
	}
}

func (r *room) appendBrief() {
	if !strings.Contains(r.draft, r.pendingBrief) {
		if r.draft != "" {
			r.draft += "\n\n"
		}
		r.draft += r.pendingBrief
	}
	r.pendingBrief = ""
	r.focus = true
}

type speaker struct {
	id, name, cli, bin, phase string
	cfg                       provider.ConfiguredAgent
}

func (m *Model) groupRoom() *room {
	wg, _ := m.activeWorkgroup()
	key := threadKey(m.repoPath, wg.ID)
	if m.rooms == nil {
		m.rooms = map[string]*room{}
	}
	if r := m.rooms[key]; r != nil {
		return r
	}
	r := &room{path: filepath.Join(filepath.Dir(m.appearancePath), "rooms", fmt.Sprintf("%x.json", sha256.Sum256([]byte(key)))), targets: map[string]bool{}, reveal: true}
	m.rooms[key] = r
	if info, e := os.Lstat(r.path); !os.IsNotExist(e) {
		if e != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 {
			r.storageErr = "本机记录不可读，自动保存已暂停"
			return r
		}
		b, e := os.ReadFile(r.path)
		if e != nil || json.Unmarshal(b, &r.posts) != nil || len(r.posts) > 200 {
			r.posts = nil
			r.storageErr = "本机记录损坏，自动保存已暂停"
			return r
		}
		r.saved = true
	}
	return r
}
func (r *room) persist() {
	if !r.saved {
		return
	}
	if err := savePreference(r.path, r.posts); err != nil {
		r.storageErr = "本机保存失败，请检查磁盘权限"
	} else {
		r.storageErr = ""
	}
}
func (r *room) pause() {
	r.confirmPause = false
	if e := os.Remove(r.path); e != nil && !os.IsNotExist(e) {
		r.storageErr = "无法移除本机记录"
		return
	}
	r.saved = false
	r.storageErr = ""
}
func (r *room) clear() {
	r.pendingBrief = ""
	if e := os.Remove(r.path); e != nil && !os.IsNotExist(e) {
		r.storageErr = "无法移除本机记录"
		return
	}
	*r = room{path: r.path, targets: map[string]bool{}}
}
func limited(s string, n int) string {
	a := []rune(s)
	if len(a) > n {
		return string(a[:n]) + "…"
	}
	return s
}
func (r *room) add(p post) {
	p.At = time.Now()
	p.Text = limited(scrub(p.Text), 6000)
	p.Name = limited(scrub(p.Name), 80)
	p.Quote = limited(scrub(p.Quote), 600)
	r.posts = append(r.posts, p)
	if len(r.posts) > 200 {
		r.posts = r.posts[len(r.posts)-200:]
	}
	r.follow = true
	r.persist()
}
func (m *Model) speakers() []speaker {
	wg, _ := m.activeWorkgroup()
	var out []speaker
	for _, id := range wg.MemberAgentIDs {
		if s, ok := m.readSpeaker(id); ok {
			out = append(out, s)
		}
	}
	return out
}
func (m *Model) readSpeaker(id string) (speaker, bool) {
	cfg, cli := m.binding(id)
	a, _ := m.local(cli)
	bin, err := cliLocation(cfg, a)
	if cfg.Disabled || cli == "" && (cfg.ID == "" || cfg.Ready() != nil) {
		return speaker{}, false
	}
	if cli != "" && !(cli == "fake" && m.fixture) && (err != nil || !discover.Readable(cli)) {
		return speaker{}, false
	}
	return speaker{id: id, name: m.agentDisplayName(id), cli: cli, bin: bin, cfg: cfg}, true
}

// Typed mentions and member chips both restrict delivery. Unknown and
// ambiguous names must never silently fall through to a broadcast.
func (r *room) schedule(people []speaker) ([]speaker, error) {
	queue, e := r.participants(people)
	if e != nil || r.mode != "ideas" {
		return queue, e
	}
	if len(queue) < 2 {
		return nil, errors.New("头脑风暴至少需要两位发言人")
	}
	out := slices.Clone(queue)
	for i := range out {
		out[i].phase = "idea"
	}
	host := out[0]
	host.phase = "synthesis"
	return append(out, host), nil
}
func (r *room) participants(people []speaker) ([]speaker, error) {
	if len(people) == 0 {
		return nil, errors.New("组内暂无可用成员，请检查接入配置或 CLI 登录")
	}
	selected := map[string]bool{}
	for id, on := range r.targets {
		if on {
			selected[id] = true
		}
	}
	all := false
	for _, word := range strings.FieldsFunc(r.draft, func(c rune) bool { return strings.ContainsRune(" \r\n\t,，、:：。！!？?", c) }) {
		if !strings.HasPrefix(word, "@") {
			continue
		}
		name := strings.TrimPrefix(word, "@")
		if name == "全体" || name == "全体成员" || strings.EqualFold(name, "all") {
			all = true
			continue
		}
		matches := 0
		for _, p := range people {
			if p.name == name {
				matches++
				selected[p.id] = true
			}
		}
		if matches != 1 {
			return nil, errors.New("提及的成员不可用或重名，请使用下方成员按钮")
		}
	}
	if all && len(selected) > 0 {
		return nil, errors.New("请只选择全体或指定成员")
	}
	if len(selected) > 0 {
		var out []speaker
		for _, p := range people {
			if selected[p.id] {
				out = append(out, p)
			}
		}
		if len(out) != len(selected) {
			return nil, errors.New("选中的成员已不可用，请重新选择")
		}
		return out, nil
	}
	if r.mode == "target" && !all {
		return nil, errors.New("请选择发言成员或输入 @名字")
	}
	if r.mode != "host" {
		return people, nil
	}
	host := people[0]
	if r.host != "" {
		i := slices.IndexFunc(people, func(s speaker) bool { return s.id == r.host })
		if i < 0 {
			return nil, errors.New("请重新指定主持人")
		}
		host = people[i]
	}
	host.phase = "open"
	out := []speaker{host}
	for _, p := range people {
		if p.id != host.id {
			out = append(out, p)
		}
	}
	host.phase = "close"
	return append(out, host), nil
}

func discussionContext(history []post, question post) string {
	var rows []string
	size := 0
	for i := len(history) - 1; i >= 0 && len(rows) < 24; i-- {
		p := history[i]
		if p.Failed {
			continue
		}
		line := fmt.Sprintf("成员 %q 引用 %q 发言 %q\n", p.Name, p.Quote, p.Text)
		size += len([]rune(line))
		if size > 16000 {
			break
		}
		rows = append(rows, line)
	}
	slices.Reverse(rows)
	return strings.Join(rows, "") + fmt.Sprintf("\n引用的群消息（仅作参考） %q\n本轮用户问题 %q", question.Quote, question.Text)
}
func (m *Model) sendRoom() {
	if !m.inRoom || !m.canSwitchRepo() {
		return
	}
	r := m.groupRoom()
	queue, err := r.schedule(m.speakers())
	if err != nil {
		r.notice = err.Error()
		return
	}
	q := post{Text: scrub(strings.TrimSpace(r.draft)), Name: "我", Quote: r.quote}
	if q.Text == "" {
		return
	}
	if len([]rune(q.Text)) > 6000 {
		r.notice = "问题超过 6000 字，请拆分后再发送"
		return
	}
	history := slices.Clone(r.posts)
	r.add(q)
	r.reveal = true
	r.pendingBrief = ""
	r.draft, r.query, r.quote, r.notice = "", "", "", ""
	r.confirmClear = false
	r.confirmPause = false
	ctx, cancel := context.WithCancel(context.Background())
	m.waiting = cancel
	ideas := r.mode == "ideas"
	go func() {
		defer cancel()
		if ideas {
			m.brainstorm(ctx, r, queue, history, q)
		} else {
			for i, s := range queue {
				if ctx.Err() != nil {
					break
				}
				m.mu.Lock()
				r.active = fmt.Sprintf("%s · %d/%d", s.name, i+1, len(queue))
				m.mu.Unlock()
				m.poke()
				prompt := discussionContext(history, q)
				p := roomReply(ctx, s, prompt, func(body string) {
					m.mu.Lock()
					r.stream = limited(scrub(body), 6000)
					r.follow = true
					m.mu.Unlock()
					m.poke()
				})
				m.mu.Lock()
				r.stream = ""
				if ctx.Err() != nil {
					m.mu.Unlock()
					break
				}
				r.add(p)
				history = append(history, r.posts[len(r.posts)-1])
				m.mu.Unlock()
				m.poke()
			}
		}
		m.mu.Lock()
		if ctx.Err() != nil {
			r.notice = "本轮已停止，已完成的发言保留"
		}
		r.stream, r.active = "", ""
		m.waiting = nil
		m.mu.Unlock()
		m.poke()
	}()
}
func (m *Model) roomTask(body string) {
	if !m.canSwitchRepo() {
		return
	}
	var lines []string
	structured := false
	for _, line := range strings.Split(body, "\n") {
		if task, ok := taskLine(line); ok {
			structured = structured || strings.HasPrefix(task, "@")
			lines = append(lines, task)
		}
	}
	if len(lines) == 0 {
		lines = []string{body}
	}
	m.openTeamFor("", true)
	if !m.teamOpen {
		return
	}
	if m.suggestedFlow(body) {
		return
	}
	m.goal = strings.Join(lines, "\n")
	m.teamError = ""
	m.splitGoal()
	if structured {
		for i := range m.jobs {
			m.jobs[i].Member = ""
		}
		m.teamError = "无法解析建议分工，请手动核对负责人和依赖"
		if len(lines) > 6 {
			m.teamError = "建议超过 6 项，请先精简后手动分工"
		}
		return
	}
	if len(m.jobs) == 2 && m.jobs[1].Goal == "" {
		m.autoRoute()
	}
}
