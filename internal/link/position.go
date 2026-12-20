package link

import (
	"strings"
	"unicode/utf8"
)

// Position contains navigation only. Target is a projected conversation,
// record, task or request ID. Neither editor text nor decisions travel here.
type Position struct {
	Kind, Target string
	Stamp        string `json:",omitempty"`
	Page, Line   int    `json:",omitempty"` // one-based page and line within that page
	RoundOnly    bool   `json:",omitempty"`
}

func (p Position) Label() string {
	switch p.Kind {
	case "chat":
		return "对话"
	case "board":
		return "协作板"
	case "delivery":
		return "交付物"
	case "plan":
		return "确认计划"
	case "tool":
		return "工具审批"
	case "diff":
		if p.RoundOnly {
			return "本轮差异"
		}
		return "累计差异"
	}
	return "当前任务"
}

func (w *Workbench) Conversation() string {
	if w.InRoom {
		return "room/" + w.Group
	}
	return "dm/" + w.Member
}

// Match a bookmark to the recipient's current projection, not a global
// task list. The host additionally resolves patch coordinates before use.
func (p Position) Matches(w *Workbench) bool {
	if w == nil || p.Target == "" {
		return false
	}
	switch p.Kind {
	case "chat":
		if p.Target != w.Conversation() {
			return false
		}
		if p.Stamp == "" {
			return len(w.Messages) == 0
		}
		for _, msg := range w.Messages {
			if msg.Anchor == p.Stamp {
				return true
			}
		}
	case "board", "delivery":
		for _, task := range w.Tasks {
			if task.ID == p.Target {
				return true
			}
		}
	case "task":
		return p.Target == w.CurrentTask
	case "plan":
		return p.Target == w.CurrentTask && w.PlanID != "" && p.Stamp == w.PlanID
	case "tool":
		return w.Permission != nil && p.Target == w.Permission.ID
	case "diff":
		r := w.Review
		if r == nil || p.Target != w.CurrentTask || p.Stamp == "" || p.Stamp != r.PatchID || p.Page < 1 || p.Line < 1 || p.Line > pageBytes {
			return false
		}
		if p.RoundOnly {
			return r.Round > 1 && r.RoundDiff != "" && p.Page <= r.RoundPages
		}
		return r.Diff != "" && p.Page <= r.Pages
	}
	return false
}

const pageBytes = 32 << 10

func pageStart(text string, page int) int {
	i := min(len(text), (page-1)*pageBytes)
	for i > 0 && i < len(text) && !utf8.RuneStart(text[i]) {
		i--
	}
	return i
}

// Convert line numbers without assuming byte pages begin on a newline.
func PatchPoint(text string, line int) (page, row int) {
	off, ok := lineStart(text, line)
	if !ok {
		return 0, 0
	}
	return PatchOffset(text, off)
}

// PatchOffset converts a known start of line without rescanning the prefix.
func PatchOffset(text string, off int) (page, row int) {
	if off < 0 || off >= len(text) || off > 0 && text[off-1] != '\n' {
		return 0, 0
	}
	page = off/pageBytes + 1
	if pageStart(text, page+1) <= off {
		page++
	}
	return page, 1 + strings.Count(text[pageStart(text, page):off], "\n")
}

func PatchLine(text string, page, row int) int {
	body, _ := DiffPage(text, page)
	if _, ok := lineStart(body, row); !ok {
		return 0
	}
	return strings.Count(text[:pageStart(text, page)], "\n") + row
}

func lineStart(text string, row int) (int, bool) {
	if row < 1 {
		return 0, false
	}
	off := 0
	for ; row > 1; row-- {
		i := strings.IndexByte(text[off:], '\n')
		if i < 0 {
			return 0, false
		}
		off += i + 1
	}
	return off, off < len(text)
}
