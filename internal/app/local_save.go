package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"woody/internal/core"
)

const saveLimit = 8 << 20

type savedConversation struct {
	Turns           []turn
	Draft, Proposal string
	Mode            composeMode
}
type localSave struct {
	Evidence     *reviewArchive
	Version      int
	Scope        string
	Saved        time.Time
	Conversation *savedConversation `json:",omitempty"`
	Review       *core.ReviewSave   `json:",omitempty"`
}

type saveControls struct {
	reviewOpen                       bool
	query, pending, message, problem string
}

func threadKey(repo, id string) string { return repo + "\x00" + id }

func (m *Model) scope() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(threadKey(m.repoPath, m.selectedID))))
}
func (m *Model) savePath(review bool) string {
	prefix := "chat-"
	if review {
		prefix = "review-"
	}
	return filepath.Join(filepath.Dir(m.appearancePath), "sessions", prefix+m.scope()+".json")
}

func (s localSave) valid(scope string, review bool) bool {
	if s.Version != 1 || s.Scope != scope || s.Saved.IsZero() {
		return false
	}
	if review {
		return s.Conversation == nil && s.Review != nil && len(s.Review.Rounds) > 0
	}
	return s.Review == nil && s.Conversation != nil && s.Conversation.Mode >= executeMode && s.Conversation.Mode <= planMode
}

func (m *Model) readSave(review bool) (*localSave, error) {
	path := m.savePath(review)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > saveLimit {
		return nil, errors.New("本机存档类型或大小异常")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, saveLimit+1))
	if err != nil {
		return nil, err
	}
	var s localSave
	if len(data) > saveLimit || json.Unmarshal(data, &s) != nil || !s.valid(m.scope(), review) {
		return nil, errors.New("存档损坏或版本不匹配，当前内容未更改")
	}
	return &s, nil
}

func sensitivePath(name string) bool {
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		lower := strings.ToLower(part)
		if strings.HasPrefix(part, ".") || strings.HasSuffix(lower, ".pem") || strings.HasSuffix(lower, ".key") || strings.HasPrefix(lower, "id_rsa") {
			return true
		}
	}
	return false
}

func (m *Model) writeSave(review bool) error {
	path := m.savePath(review)
	if m.repoPath == "" || m.demo != demoNone || m.waiting != nil || m.opening {
		return core.ErrState
	}
	root, err := filepath.EvalSymlinks(m.repoPath)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return errors.New("请选择安全的存档目录，不能使用符号链接")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(dir))
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(root, filepath.Join(parent, filepath.Base(dir))); err != nil || filepath.IsLocal(rel) {
		return errors.New("存档目录不能位于当前仓库内")
	}
	s := localSave{Version: 1, Scope: m.scope(), Saved: time.Now()}
	if review {
		if m.ws == nil || m.currentProjectID == "" {
			return errors.New("无法登记任务，请检查工作区配置")
		}
		s.Review, err = m.safeReview()
		s.Evidence = m.archiveReport()
		if err != nil {
			return err
		}
	} else {
		t := m.thread()
		chat := &savedConversation{Mode: t.mode, Draft: scrub(m.draft), Proposal: scrub(t.proposal)}
		for _, item := range t.turns {
			chat.Turns = append(chat.Turns, turn{scrub(item.Question), scrub(item.Answer), item.Plan, item.Files})
		}
		s.Conversation = chat
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if len(b)+1 > saveLimit {
		return errors.New("存档超过 8 MiB，上次存档未更改")
	}
	if err := savePreference(path, json.RawMessage(b)); err != nil {
		return err
	}
	if review {
		m.thread().savedReview = true
	} else {
		m.thread().savedChat = true
	}
	return nil
}

func (m *Model) restoreSave(review bool) error {
	if !m.canSwitchRepo() {
		return core.ErrBusy
	}
	s, err := m.readSave(review)
	if err != nil {
		return err
	}
	if !review {
		c := s.Conversation
		t := m.thread()
		t.usage, t.reply, t.pending = "", "", ""
		t.lastReply, t.repeatable, t.replySummary, t.find = turn{}, false, "", transcriptFind{}
		t.sample = contextSample{}
		t.older, t.showLatest, t.anchorOffset = 0, true, 0
		t.mode, t.proposal, t.turns, t.attachments, t.input = c.Mode, c.Proposal, c.Turns, nil, nil
		m.draft, m.focusDraft, m.toolError = c.Draft, true, ""
		return nil
	}
	if err := m.restoreReview(s.Review); err != nil {
		return err
	}
	m.restoreReport(s.Evidence)
	return nil
}

func (m *Model) safeReview() (*core.ReviewSave, error) {
	data, err := m.session.SaveReview()
	if err != nil {
		return nil, err
	}
	for i := range data.Rounds {
		for name, f := range data.Rounds[i].Before.Files {
			if f == nil {
				continue
			}
			if sensitivePath(name) || scrub(string(f.Content)) != string(f.Content) {
				return nil, errors.New("旧文件含隐藏路径或疑似凭据，已停止保存审查")
			}
		}
		task := &data.Rounds[i].Task
		task.Description = scrub(task.Description)
		task.Plan = scrub(task.Plan)
	}

	return &data, nil
}
func (m *Model) restoreReview(review *core.ReviewSave) error {
	if m.sessionState() != core.StateRepoOpen || m.selectedBlocked() {
		return errors.New("请重新打开原仓库并选择可用的原执行成员")
	}
	task := review.Rounds[len(review.Rounds)-1].Task
	pending := false
	for _, row := range m.taskRecords {
		if row.ID == task.ID && (row.Status == string(core.StateReviewing) || row.Status == "review-findings" || row.Status == "review-pending") && scrub(row.Description) == task.Description {
			pending = true
			break
		}
	}
	if !pending {
		return errors.New("此任务已结束或审查进度已改变，无法恢复")
	}
	m.applySelection()
	if err := m.session.ResumeReview(*review, m.currentProjectID, m.verify); err != nil {
		return err
	}
	m.reviewTools = reviewTools{}
	m.diffFile, m.conflictNote = "", ""
	m.focusDraft = false
	m.independentRun, m.branchRun = false, false
	m.draft = task.Description
	m.thread().attachments = nil
	m.thread().proposal = ""
	m.currentWorkgroupID = task.WorkgroupID
	m.dispatchWorkgroup = task.Assignee.Kind == core.AssigneeWorkgroup
	return nil
}

func (m *Model) deleteSave(review bool) error {
	if err := os.Remove(m.savePath(review)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if review {
		m.thread().savedReview = false
	} else {
		m.thread().savedChat = false
	}
	return nil
}

// Retire only the current task's checkpoint. A different task in this
// checkout must not silently erase a previously saved review.
func (m *Model) retireReview() {
	task := m.session.Task()
	if task == nil || !m.thread().savedReview {
		return
	}
	if saved, err := m.readSave(true); err == nil && saved.Review.Rounds[0].Task.ID == task.ID {
		if err := m.deleteSave(true); err != nil {
			m.conflictNote = "无法删除旧审查存档 · " + err.Error()
		}
	}
}
