package companion

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/redact"
	"woody/internal/resume"
)

type phoneRecovery struct {
	store                              *resume.Store
	timer                              *time.Timer
	last                               phoneMark
	blocked, failed, partial, restored bool
	variant                            *link.DraftOffer
	comparing                          bool
}
type phoneMark struct {
	BoardStamp              uint64
	LiveID                  string
	LiveStamp               uint64
	LiveActive              bool
	CanvasOpen              bool
	Canvas                  uint64
	Studio                  string
	Scope, Text, Mode, Seen string
	Plain                   bool
	Point                   link.Position
}
type phoneText struct{ Text, Mode string }
type phoneCheckpoint struct {
	Parked         []*liveCheckpoint `json:",omitempty"`
	LiveActive     bool              `json:",omitempty"`
	Live           *liveCheckpoint   `json:",omitempty"`
	CanvasOpen     bool              `json:",omitempty"`
	Canvas         *canvasCheckpoint `json:",omitempty"`
	Studio         string
	Outstanding    *writeRecord `json:",omitempty"`
	Node, Seen     string
	Drafts         map[string]phoneText
	Point          link.Position
	Claim, Variant *link.DraftOffer
	Base           string
}

func (m *Model) phoneStore(h *host) *resume.Store {
	if m.path == "" || m.credentials.vault == nil || !link.Trusted(h.client.Expires) {
		return nil
	}
	store, _ := h.client.LocalStore(filepath.Join(filepath.Dir(m.path), "continuity"))
	return store
}

func (m *Model) forgetPhone(h *host) {
	h.shelf = assets.Shelf{}
	if store := m.componentStore(h); store != nil && store.Drop() != nil {
		m.credentials.problem = resume.ErrStore.Error()
	}
	h.outstanding = nil
	h.receiptFloor = 0
	r := &h.recovery
	if r.timer != nil {
		r.timer.Stop()
	}
	store := r.store
	if store == nil {
		store = m.phoneStore(h)
	}
	if store != nil && store.Drop() != nil {
		m.credentials.problem = resume.ErrStore.Error()
	}
	*r = phoneRecovery{}
}

func checkpointText(s string) bool {
	return len(s) <= 64<<10 && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && redact.Environment().String(s) == s
}

// A restored editor has no file grants, tool requests or external route.
// Side questions keep the underlying local editor, not the temporary prompt.
func savedEditor(f *compose) *compose {
	if f != nil && f.saved != nil {
		return f.saved
	}
	return f
}
func simpleEditor(f *compose) bool {
	return f != nil && f.consult == nil && f.route.Node == "" && f.quote == "" && f.attachment == "" && f.path == "" && f.target == "" && f.saved == nil
}

func (h *host) writePhone() bool {
	r := &h.recovery
	if r.blocked {
		return false
	}
	if r.store == nil {
		return true
	}
	w := h.view.Work
	if h.expired || w == nil || !h.view.Control {
		return false
	}
	s := phoneCheckpoint{CanvasOpen: h.panel == "studio" && h.studio.canvas.open, Outstanding: h.outstanding, Node: w.Node, Seen: h.seenPosition, Point: r.last.Point, Drafts: map[string]phoneText{}, Variant: r.variant}
	r.partial = false
	if cs := &h.studio.canvas; cs.dirty {
		g := cs.editor.graph
		if validCheckpointGraph(g) {
			s.Canvas = &canvasCheckpoint{Base: cs.base, Graph: g}
		} else {
			r.partial = true
		}
	}
	if l := h.studio.live; l != nil && (l.open || l.dirty) {
		s.LiveActive = l.open
		d, ok := l.checkpoint()
		s.Live = d
		if !ok {
			r.partial = true
		}
	}
	for _, l := range h.studio.parked {
		if !l.dirty {
			continue
		}
		d, ok := l.checkpoint()
		if ok {
			s.Parked = append(s.Parked, d)
		} else {
			r.partial = true
		}
	}
	if checkpointText(h.studio.draft) {
		s.Studio = h.studio.draft
	} else {
		r.partial = true
	}
	for k, f := range h.forms {
		f = savedEditor(f)
		if f == nil || f.text == "" {
			continue
		}
		if !simpleEditor(f) || !checkpointText(f.text) {
			r.partial = true
			continue
		}
		s.Drafts[k] = phoneText{f.text, f.mode}
	}
	if h.claim != nil {
		if !checkpointText(h.claim.local) || !checkpointText(h.claim.offer.Text) {
			r.partial = true
			return false
		}
		s.Claim, s.Base = &h.claim.offer, h.claim.local
	}
	if s.Variant != nil && !checkpointText(s.Variant.Text) {
		s.Variant = nil
		r.partial = true
	}
	if s.Point.Kind == "plan" || s.Point.Kind == "tool" {
		s.Point = link.Position{}
	}
	r.failed = r.store.Save(s) != nil
	return !r.failed
}

// Called only after a fresh authorized snapshot. No cached host content is
// displayed while authorization is unknown or the OS credential vault is locked.
func (m *Model) recoverPhone(h *host) {
	r := &h.recovery
	w := h.view.Work
	if !fullAccess(h) || w.Node == "" || r.store != nil || r.blocked {
		return
	}
	r.store = m.phoneStore(h)
	if r.store == nil {
		r.failed = link.Trusted(h.client.Expires)
		return
	}
	var s phoneCheckpoint
	err := r.store.Load(&s)
	if os.IsNotExist(err) {
		return
	}
	if err != nil || s.Node != w.Node {
		r.blocked = true
		return
	}
	if w.Studio != nil {
		h.studio.canvas.recover(s.Canvas, w.Studio.Canvas)
		h.studio.recoverBoards(w.Studio, &s)
	}
	if w.Studio != nil && checkpointText(s.Studio) && h.studio.draft == "" {
		h.studio.draft = s.Studio
	}
	h.outstanding = s.Outstanding
	h.seenPosition = s.Seen
	if h.forms == nil {
		h.forms = map[string]*compose{}
	}
	for k, d := range s.Drafts {
		if !checkpointText(d.Text) || d.Text == "" {
			continue
		}
		f := h.forms[k]
		if f == nil {
			if k == scope(w) {
				f = h.formFor()
			} else {
				f = &compose{scroll: &ui.ScrollState{}, jumpToTail: true}
				h.forms[k] = f
			}
		}
		if f.text != "" && f.text != d.Text {
			if strings.HasPrefix(k, "dm/") && s.Variant == nil {
				s.Variant = &link.DraftOffer{Member: strings.TrimPrefix(k, "dm/"), Text: d.Text}
			}
			continue
		}
		f.text = d.Text
		f.mode = "ask"
		if strings.HasPrefix(k, "room/") {
			f.mode = "all"
		} else if d.Mode == "plan" || d.Mode == "execute" {
			f.mode = d.Mode
		}
	}
	r.variant = s.Variant
	if s.Claim != nil && s.Claim.ID != "" && checkpointText(s.Claim.Text) {
		if scope(w) == "dm/"+s.Claim.Member {
			h.formFor()
		}
		h.claim = &draftClaim{offer: *s.Claim, local: s.Base}
	}
	r.restored = len(s.Drafts) > 0 || s.Variant != nil
	if h.tap != nil || w.Permission != nil || h.view.CanConfirm || w.Conflict {
		return
	}
	if s.CanvasOpen && w.Studio != nil && w.Studio.Canvas != nil && h.outstanding == nil && s.Variant == nil && h.claim == nil && !h.view.CanCancel {
		h.openCanvas()
		r.restored = true
		return
	}
	if s.Point.Kind == "task" && !s.Point.Matches(w) {
		s.Point = link.Position{Kind: "board", Target: s.Point.Target}
	}
	if s.Point.Matches(w) && s.Point.Kind != "plan" && s.Point.Kind != "tool" {
		r.restored = h.openReading(s.Point) || r.restored
		r.last.Point = s.Point
	}
}

func (m *Model) observePhone(h *host) {
	if (!fullAccess(h) && !h.offlineCanvas()) || h.recovery.store == nil || h.recovery.blocked {
		return
	}
	r := &h.recovery
	f := savedEditor(h.formFor())
	mark := phoneMark{BoardStamp: h.studio.boardStamp, CanvasOpen: h.panel == "studio" && h.studio.canvas.open, Canvas: h.studio.canvas.stamp, Studio: h.studio.draft, Scope: scope(h.view.Work), Text: f.text, Mode: f.mode, Plain: simpleEditor(f), Point: r.last.Point, Seen: h.seenPosition}
	if l := h.studio.live; l != nil {
		mark.LiveID = l.current.ID
		mark.LiveStamp = l.stamp
		mark.LiveActive = l.open
	}
	if p := h.readingPosition(); p.Kind != "plan" && p.Kind != "tool" && p.Matches(h.view.Work) && h.jumpPatch == nil && h.chatPoint.Jump == 0 {
		mark.Point = p
	}
	if mark == r.last {
		return
	}
	r.last = mark
	if r.timer != nil {
		return
	}
	store := r.store
	r.timer = time.AfterFunc(300*time.Millisecond, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if h.recovery.store != store || !slices.Contains(m.hosts, h) {
			return
		}
		r.timer = nil
		if !h.writePhone() {
			m.refresh()
		}
	})
}

// Suspend is also called before normal quit. Never preserve an armed decision.
func (m *Model) Suspend() {
	defer m.refresh()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.suspended = true
	if m.networkTimer != nil {
		m.networkTimer.Stop()
		m.networkTimer = nil
	}
	m.join.query = ""
	m.join.results = nil
	m.join.searched = false
	if m.pairing && !m.join.asking {
		m.cancelJoin()
	}
	m.activation++
	for _, h := range m.hosts {
		h.studio.pauseCanvas()
		h.studio.launch = link.Launch{}
		h.studio.stopDownload()
		h.cancelRead()
		h.leaveGitHub()
		h.recovery.comparing = false
		h.pending, h.armed, h.positionMenu, h.checkingPosition = nil, "", false, ""
		if h.recovery.store == nil {
			continue
		}
		if m.selected == h {
			m.observePhone(h)
		}
		if t := h.recovery.timer; t != nil {
			t.Stop()
			h.recovery.timer = nil
		}
		h.writePhone()
	}
	for _, h := range m.hosts {
		if !h.expired {
			h.rechecking = true
		}
	}
}

func (m *Model) Wake() {
	m.mu.Lock()
	m.suspended = false
	m.networkRefresh()
	m.mu.Unlock()
	m.refresh()
}

// A late receipt never replaces text typed while the request was in flight.
// Keep the comparison out of the composer until the user opens it.
func (m *Model) variantCard(c *ui.Context, h *host, f *compose) {
	r := &h.recovery
	a := r.variant
	if gitActionRow(c, monitor, locale.T(c, "恢复副本"), false) {
		r.comparing = true
	}
	if !r.comparing {
		return
	}
	ui.DialogBase(c, &r.comparing, func(bg, panel ui.Element) {
		if bg.OverlayShortcut(0, ui.KeyBack) {
			r.comparing = false
			return
		}
		t := c.Theme()
		width, height := dialogArea(c, bg)
		bg.Background(ui.RGBA(8, 20, 24, .36))
		assets.Enter(c, panel)
		panel.Width(min(456, width-20)).MaxHeight(height - 16).Padding(12).Gap(8).Radius(16).Background(t.Background)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			assets.Heading(c, monitor).TextColor(t.Accent)
			ui.Text(c, locale.T(c, "恢复副本")).FontSize(16).Bold().Grow(1).Basis(0)
			if glyph(c, xmark, locale.T(c, "关闭"), false, false) {
				r.comparing = false
			}
		})
		ui.Scroll(c).Shrink(1).Children(func() {
			ui.Column(c).Gap(8).Children(func() {
				muted(c, hostIdentity(h))
				if f.text != "" && f.text != a.Text {
					ui.Text(c, locale.T(c, "两端都有编辑，追加会保留两份内容")).FontSize(13).TextColor(t.Warning)
					card(c, func() { muted(c, locale.T(c, "会话草稿")); ui.Text(c, f.text).FontSize(14).Selectable() })
				}
				card(c, func() { muted(c, locale.T(c, "桌面草稿")); ui.Text(c, a.Text).FontSize(14).Selectable() })
				if r.failed || r.blocked {
					ui.Text(c, locale.T(c, "无法保存接续进度")).TextColor(t.Danger).FontSize(13)
				}
			})
		})
		ui.Row(c).Gap(6).Children(func() {
			appendText := m.button(c, locale.T(c, "追加到草稿"), true, !plainComposer(f) || !checkpointText(appendGoal(f.text, a.Text)))
			discard := m.button(c, locale.T(c, "删除副本"), false, false)
			if !appendText && !discard {
				return
			}
			old := f.text
			if appendText && old != a.Text {
				f.text = appendGoal(old, a.Text)
			}
			r.variant = nil
			if !h.writePhone() {
				r.variant = a
				f.text = old
				return
			}
			r.comparing = false
			h.notice = ""
			if appendText {
				m.panels.Input.Hidden = false
			}
		})
	})
}
