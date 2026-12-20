package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
)

type positionNote struct {
	id      string
	point   link.Position
	caption string
}

type positions struct {
	pairs                            []assets.Pair
	reviewChanges                    deviceChangeMap
	sentPositions, receivedPositions map[*link.Device]positionNote
	pickingPosition                  bool
	positionProblem                  string
	chatPoint, patchPoint            assets.ReadingPoint
	patchRows                        *ui.ListState
	patchFile                        string
	patchRound                       bool
}

// Scope stable message and patch identities to this sharing session.
func (m *Model) anchor(parts ...any) string {
	key := m.sharing.revisionKey
	if p := m.sharing.pool; p != nil && len(p.ResumeKey) == 32 {
		key = p.ResumeKey
	}
	mac := hmac.New(sha256.New, key)
	_ = json.NewEncoder(mac).Encode(parts)
	return fmt.Sprintf("%x", mac.Sum(nil)[:16])
}

func (m *Model) positionView(d *link.Device, w *link.Workbench) {
	if !d.CanReceiveDraft() {
		return
	}
	if note, ok := m.sharing.sentPositions[d]; ok {
		if !note.point.Matches(w) {
			delete(m.sharing.sentPositions, d)
			m.saveContinuity()
			return
		}
		w.PositionID = note.id
		w.Position = &note.point
	}
}

// Resolve the file and row from the same redacted bytes used by diff-page.
// A private path that did not survive projection must never become a label.
func (m *Model) patchPosition(w *link.Workbench, p *link.Position, fromDesktop bool) (string, int) {
	r := m.session.Review()
	if r == nil || w.Review == nil || m.anchor(w.CurrentTask, r.Round, r.Diff, r.RoundDiff) != w.Review.PatchID {
		return "", 0
	}
	raw := r.Diff
	if p.RoundOnly {
		raw = r.RoundDiff
	}
	patch := reviewPatch(raw, "", m.repoPath)
	if strings.Count(patch, "\n") != strings.Count(raw, "\n") {
		return "", 0
	}
	sections := splitDiff(patch)
	if fromDesktop {
		name := m.diffFile
		s := sections[name]
		if s == nil {
			return "", 0
		}
		row := 0
		if rows := m.sharing.patchRows; rows != nil {
			row, _ = rows.Visible()
			if row >= 0 && row < len(m.sharing.pairs) {
				row = m.sharing.pairs[row].Index()
			}
		}
		if m.sharing.patchFile != name || m.sharing.patchRound != p.RoundOnly || row < 0 || row >= len(s.lines) {
			row = 0
		}
		p.Page, p.Line = link.PatchPoint(patch, s.start+row)
		return name, row + 1
	}
	n := link.PatchLine(patch, p.Page, p.Line)
	for file, s := range sections {
		if n >= s.start && n < s.start+len(s.lines) {
			original := splitDiff(raw)[file]
			if original == nil || original.start != s.start || len(original.lines) != len(s.lines) {
				return "", 0
			}
			return file, n - s.start + 1
		}
	}
	return "", 0
}

func (m *Model) localPosition(w *link.Workbench) link.Position {
	if w == nil {
		return link.Position{}
	}
	if w.Permission != nil && len(m.permissions) > 0 && w.Permission.ID == m.permissions[0].id {
		return link.Position{Kind: "tool", Target: w.Permission.ID}
	}
	if m.page == pageBoard {
		return link.Position{Kind: "board", Target: m.boardDetail}
	}
	if m.page != pageDM {
		return link.Position{}
	}
	if w.PlanID != "" {
		return link.Position{Kind: "plan", Target: w.CurrentTask, Stamp: w.PlanID}
	}
	if r := w.Review; r != nil && r.Diff != "" {
		p := link.Position{Kind: "diff", Target: w.CurrentTask, Stamp: r.PatchID, RoundOnly: m.roundOnly && r.Round > 1}
		m.patchPosition(w, &p, true)
		return p
	}
	if w.CurrentTask != "" && (!w.Ready && !w.Waiting || m.sessionState() == "failed" || m.sessionState() == "cancelled") {
		return link.Position{Kind: "task", Target: w.CurrentTask}
	}
	p := link.Position{Kind: "chat", Target: w.Conversation()}
	i := m.sharing.chatPoint.Visible - w.MessageBase - 1
	if m.sharing.chatPoint.Visible == 0 {
		i = len(w.Messages) - 1
	}
	if i >= 0 && i < len(w.Messages) {
		if w.Messages[i].Pending {
			i--
		}
		if i >= 0 {
			p.Stamp = w.Messages[i].Anchor
		}
	}
	return p
}

func (m *Model) positionSnapshot(dev *link.Device, v link.Snapshot) *link.Workbench {
	w := m.workView(v)
	if w != nil {
		if p, _ := m.deviceTool(dev); p != nil && p.canPreview() {
			w.Permission = m.toolPreview(p)
		}
	}
	return w
}

func (m *Model) sendPosition(dev *link.Device) {
	d := &m.sharing
	d.positionProblem = "主机状态已更新，请重新核对"
	if !dev.CanReceiveDraft() || d.host == nil || !slices.Contains(d.host.Devices(), dev) {
		return
	}
	w := m.positionSnapshot(dev, m.linkView())
	p := m.localPosition(w)
	if !p.Matches(w) || (len(m.permissions) > 0 && p.Kind != "tool") {
		d.positionProblem = "此位置不在同步范围内"
		return
	}
	if d.sentPositions == nil {
		d.sentPositions = map[*link.Device]positionNote{}
	}
	old := d.sentPositions[dev]
	d.sentPositions[dev] = positionNote{id: rand.Text(), point: p}
	if !m.commitPosition(dev, d.sentPositions, old) {
		d.positionProblem = "无法保存接续进度"
		return
	}
	d.positionProblem = ""
	d.pickingPosition = false
}

// No navigation, execution, active member change or revision bump on receipt.
func (m *Model) receivePosition(dev *link.Device, v link.Snapshot, o link.Operation) error {
	if !dev.CanReceiveDraft() || o.Position == nil || !o.Confirmed || o.Text != "" || o.Target != "" || o.Mode != "" {
		return changed
	}
	w := m.positionSnapshot(dev, v)
	p := *o.Position
	if p.Kind == "chat" && !m.canResumeChat(w) {
		return changed
	}
	if !p.Matches(w) || (p.Kind != "diff" && (p.Line != 0 || p.Page != 0 || p.RoundOnly)) || (p.Kind != "diff" && p.Kind != "chat" && p.Kind != "plan" && p.Stamp != "") {
		return changed
	}
	caption := v.Agent
	switch p.Kind {
	case "tool":
		caption = w.Permission.Kind
	case "chat":
		if w.InRoom {
			for _, g := range w.Groups {
				if g.ID == w.Group {
					caption = g.Name
				}
			}
		}
	case "board", "delivery":
		for _, t := range w.Tasks {
			if t.ID == p.Target {
				caption = limited(t.Goal, 90)
			}
		}
	case "diff":
		file, line := m.patchPosition(w, &p, false)
		if file == "" {
			return changed
		}
		caption = fmt.Sprintf("%s · %d", file, line)
	default:
		caption = limited(v.Goal, 90)
	}
	d := &m.sharing
	if d.receivedPositions == nil {
		d.receivedPositions = map[*link.Device]positionNote{}
	}
	old := d.receivedPositions[dev]
	d.receivedPositions[dev] = positionNote{id: rand.Text(), point: p, caption: caption}
	if !m.commitPosition(dev, d.receivedPositions, old) {
		return errContinuity
	}
	return nil
}

func (m *Model) resumePosition(dev *link.Device, n positionNote) bool {
	d := &m.sharing
	if !dev.CanReceiveDraft() || n.id == "" || d.receivedPositions[dev].id != n.id || m.blockRemoteDraft() {
		return false
	}
	w := m.positionSnapshot(dev, m.linkView())
	p := n.point
	if !p.Matches(w) {
		return false
	}
	switch p.Kind {
	case "board", "delivery":
		m.showRecord(p.Target)
	case "chat":
		if !m.canResumeChat(w) {
			return false
		}
		for i, msg := range w.Messages {
			if msg.Anchor == p.Stamp && p.Stamp != "" {
				d.chatPoint.Jump = w.MessageBase + i + 1
				if w.InRoom {
					m.groupRoom().query = ""
				} else {
					m.thread().older = max(m.thread().older, 20)
				}
				break
			}
		}
		m.page = pageDM
	case "diff":
		file, line := m.patchPosition(w, &p, false)
		if file == "" {
			return false
		}
		m.page, m.diffFile, m.roundOnly = pageDM, file, p.RoundOnly
		d.patchRows = &ui.ListState{}
		d.patchFile, d.patchRound = file, p.RoundOnly
		d.patchPoint.Jump = line
		d.patchRows.ScrollTo(line-1, ui.Start)
	case "plan", "task":
		m.page = pageDM
		m.panels().Footer.Hidden = false
	default:
		return false
	}
	delete(d.receivedPositions, dev)
	m.saveContinuity()
	d.open = false
	return true
}

func (m *Model) positionCards(c *ui.Context, p paint, devices []*link.Device) {
	d := &m.sharing
	if !slices.ContainsFunc(devices, (*link.Device).CanReceiveDraft) {
		return
	}
	for _, dev := range devices {
		if note, ok := d.receivedPositions[dev]; ok {
			assets.Change(c, ui.Column(c).Padding(12).Radius(10).Gap(5).Background(p.active), note.id).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					assets.Symbol(c, iconDevices).TextColor(p.brand)
					ui.Text(c, deviceLabel(dev)).FontSize(13).Bold().SingleLine().Grow(1).Basis(0)
					m.actionButton(c, p, locale.T(c, "查看 ")+locale.T(c, note.point.Label()), iconForward, true, false, func() {
						if !m.resumePosition(dev, note) {
							d.positionProblem = "主机状态已更新，请重新核对"
						}
					})
					if glyph(c, p, iconClose, locale.T(c, "删除"), locale.T(c, "删除"), false, false, true) {
						delete(d.receivedPositions, dev)
						m.commitPosition(dev, d.receivedPositions, note)
						d.positionProblem = ""
					}
				})
				ui.Text(c, note.caption).SingleLine().FontSize(13).TextColor(p.ink2)
			})
		}
	}
	if m.canSendPosition() {
		m.actionButton(c, p, locale.T(c, "跨设备接续"), iconForward, false, false, func() { d.pickingPosition = !d.pickingPosition; d.positionProblem = "" })
	}

	if d.positionProblem != "" {
		ui.Text(c, locale.T(c, d.positionProblem)).FontSize(13).TextColor(p.amber)
	}
	for _, dev := range devices {
		if n, ok := d.sentPositions[dev]; ok {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locale.T(c, "已交接")+" · "+locale.T(c, n.point.Label())+" → "+deviceLabel(dev)).FontSize(13).TextColor(p.brand).SingleLine().Grow(1).Basis(0)
				if glyph(c, p, iconClose, locale.T(c, "取消交接"), locale.T(c, "取消交接"), false, false, true) {
					delete(d.sentPositions, dev)
					m.commitPosition(dev, d.sentPositions, n)
				}
			})
		}
	}
}

func (m *Model) canResumeChat(w *link.Workbench) bool {
	st := m.sessionState()
	return w != nil && !w.Conflict && canCompose(st) && st != "failed" && st != "cancelled"
}

func (m *Model) canSendPosition() bool {
	return m.page == pageDM || m.page == pageBoard && m.boardDetail != ""
}

func (m *Model) hasRecipients() bool {
	return m.sharing.host != nil && slices.ContainsFunc(m.sharing.host.Devices(), (*link.Device).CanReceiveDraft)
}

// An active permission owns the desktop modal. Only show devices that can
// already inspect this exact request, including device-scoped Issue runs.
func (m *Model) permissionPositions(c *ui.Context, p paint, req *permissionPrompt) {
	d := &m.sharing
	if d.host == nil || !req.canPreview() {
		return
	}
	var targets []*link.Device
	var info string
	for _, dev := range d.host.Devices() {
		if !dev.CanReceiveDraft() {
			continue
		}
		if tool, _ := m.deviceTool(dev); tool != req {
			continue
		}
		targets = append(targets, dev)
		if n := d.receivedPositions[dev]; n.point.Kind == "tool" && n.point.Target == req.id {
			info = deviceLabel(dev) + " → " + locale.T(c, "工具审批")
		}
		if n := d.sentPositions[dev]; n.point.Kind == "tool" && n.point.Target == req.id {
			info = locale.T(c, "已交接") + " → " + deviceLabel(dev)
		}
	}
	if len(targets) == 0 {
		return
	}
	ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		m.actionButton(c, p, locale.T(c, "跨设备接续"), iconDevices, false, false, func() { req.pickDevice = !req.pickDevice })
		ui.Text(c, info).FontSize(12).TextColor(p.brand).SingleLine().Grow(1).Basis(0)
	})
	if req.pickDevice {
		ui.Scroll(c).MaxHeight(100).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				for _, dev := range targets {
					m.actionButton(c, p, deviceLabel(dev), iconForward, false, false, func() { m.sendPosition(dev); req.pickDevice = false })
				}
			})
		})
	}
}

func (m *Model) positionPicker(c *ui.Context, p paint, back, panel ui.Element) {
	d := &m.sharing
	w, h := c.Size()
	styleToolPanel(back, panel, p, min(w-36, 460))
	panel.MaxHeight(h - 36)
	ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
		assets.Heading(c, iconDevices).TextColor(p.brand)
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Text(c, locale.T(c, "跨设备接续")).Bold().FontSize(17)
			ui.Text(c, m.currentProjectName()).TextColor(p.ink2).SingleLine().FontSize(13)
		})
		if glyph(c, p, iconClose, locale.T(c, "关闭设备面板"), locale.T(c, "关闭"), false, false, true) {
			d.open = false
		}
	})
	ui.Scroll(c).Shrink(1).MaxHeight(max(80, h-200)).Children(func() {
		assets.Enter(c, ui.Column(c).Padding(12).Radius(11).Gap(9).Background(p.subtle)).Children(func() {
			caption := m.selectedTitle()
			switch {
			case m.page == pageBoard:
				for _, r := range m.projectTasks() {
					if r.ID == m.boardDetail {
						caption = r.Description
						break
					}
				}
			case m.sessionState() == "reviewing":
				caption = locale.T(c, "差异审查与测试") + " · " + m.diffFile
			case m.sessionState() == "planned":
				caption = locale.T(c, "确认计划") + " · " + caption
			case m.inRoom:
				if group, ok := m.activeWorkgroup(); ok {
					caption = group.Name
				}
			}
			ui.Text(c, caption).Bold().FontSize(14).MaxLines(2)
			ui.Text(c, locale.T(c, "仅发送阅读位置，不发送草稿或审批决定。")).FontSize(13).TextColor(p.ink2)

			if d.positionProblem != "" {
				ui.Text(c, locale.T(c, d.positionProblem)).FontSize(13).TextColor(p.amber)
			}
			for _, dev := range d.host.Devices() {
				if dev.CanReceiveDraft() && deviceChoice(c, p, dev) {
					m.sendPosition(dev)
				}
			}
		})
	})
	ui.Row(c).Justify(ui.End).Children(func() {
		m.actionButton(c, p, locale.T(c, "返回"), nil, false, false, func() { d.pickingPosition = false; d.positionProblem = "" })
	})
}

// Show the source, never the contents of a private draft, on the overview.
// Open the existing inbox to revalidate the position and ask for a decision.
func (m *Model) continuityShortcut(c *ui.Context, p paint) {
	d := &m.sharing
	var source, kind string
	for _, device := range d.host.Devices() {
		if !device.CanReceiveDraft() {
			continue
		}
		if note, ok := d.receivedPositions[device]; ok {
			source, kind = deviceLabel(device), locale.T(c, note.point.Label())
			break
		}
	}
	if source == "" {
		if d.note == nil || !d.note.from.CanReceiveDraft() {
			return
		}
		source, kind = deviceLabel(d.note.from), locale.T(c, "设备草稿")
	}
	label := locale.T(c, "跨设备接续")
	row := assets.Control(c).Label(label).Padding(10, 14).Gap(12).Radius(11).AlignItems(ui.Center).Background(p.active)
	if row.Hovered() {
		row.Background(p.hover)
	}
	row.Children(func() {
		assets.BrandSeal(c, 32, assets.BullseyeMark)
		ui.Column(c).Basis(0).Grow(1).Gap(3).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(p.brand)
			ui.Text(c, source+" · "+kind).FontSize(12).TextColor(p.ink2).SingleLine()
		})
		assets.PressIcon(c, row, iconForward).TextColor(p.brand)
	})
	if row.Clicked() {
		d.open, d.settings, d.history = true, false, false
	}
}
