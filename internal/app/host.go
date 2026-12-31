package app

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/core"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/nearby"
)

var iconDevices = assets.Icon("devices")
var iconResident = assets.Icon("monitor")

type hostPanel struct {
	loanPicker assets.Lending
	guidance   assets.Guidance
	live       liveSpace
	studios    map[*link.Device]*deviceStudio
	directPanel
	networks                    []link.Network
	serveHelp, adFailed, qrTail bool
	resume                      hostRecovery
	focusNote                   *deviceNote
	moreNotes                   []*deviceNote
	positions
	outgoing                                *outgoingDraft
	choosing                                bool
	preview                                 *outgoingDraft
	note                                    *deviceNote
	trusted, history, settings, longCode    bool
	pool                                    *pool
	incoming                                map[transferKey]*upload
	signer                                  ed25519.PrivateKey
	node                                    string
	peers                                   map[string]*peerRun
	pulls                                   map[*link.Device]*pullPanel
	open, readOnly, reveal, granted, showQR bool
	serial                                  uint64
	revisionKey                             []byte
	aside                                   *aside
	tools                                   *extensionPanel
	host                                    *link.Host
	problem                                 string
}

// The UI and the server hold m.mu. Closing a share invalidates even
// requests that arrived before a project switch but have not been admitted.
func (m *Model) stopSharing() { m.endSharing(false) }
func (m *Model) endSharing(preserve bool) {
	m.revokeArena(nil)
	if m.practice != nil && m.practice.owner != nil {
		m.discardTrial()
	}
	if m.director.repair.device != nil {
		m.director.repair.stop()
	}
	if m.director.owner != nil && m.director.cancel != nil {
		m.director.cancel()
	}
	m.sharing.stopNetworking()
	m.closeContinuity(preserve)
	var problem string
	if !preserve && m.sharing.live.store != nil && m.sharing.live.forget() != nil {
		problem = "无法保存设置"
	}
	if p := m.sharing.pool; p != nil {
		p.closing = true
		if !preserve {
			if err := p.store.Drop("config"); err != nil {
				// Keep the failure visible even when switching to a different project.
				problem = "无法保存设置"
			}
			_ = p.store.Drop("queue")
			_ = p.store.Drop("inbox")
		}
		p.stop()
		for _, cancel := range p.active {
			cancel()
		}
	}
	if m.sharing.host != nil {
		m.sharing.host.Close()
	}
	if d := m.sharing.tools; d != nil && d.cancel != nil {
		d.cancel()
	}
	if a := m.sharing.aside; a != nil && a.cancel != nil {
		a.cancel()
	}
	for _, run := range m.sharing.peers {
		run.cancel()
	}
	m.sharing = hostPanel{problem: problem, open: problem != ""}
}
func (m *Model) CloseSharing() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resident.shuttingDown = true
	m.closeArena()
	m.discardTrial()
	m.stopComputer()
	m.stopDirector()
	m.stopCycle()
	m.endSharing(true)
}
func (m *Model) startSharing() {
	if m.repoPath == "" || m.opening || m.sharing.host != nil {
		return
	}
	_, key, _ := ed25519.GenerateKey(nil)
	m.listen("0", key)
}
func (m *Model) listen(port string, key ed25519.PrivateKey) {
	h, e := link.ListenPort(port, &m.mu, m.linkView, m.linkAction, m.poke)
	if e != nil {
		m.sharing.problem = "无法启动本机连接"
		return
	}
	pub := key.Public().(ed25519.PublicKey)
	m.sharing.signer = key
	m.sharing.autoRestore = true
	m.sharing.node = hex.EncodeToString(pub)
	m.sharing.peers = map[string]*peerRun{}
	m.sharing.revisionKey = []byte(rand.Text())
	h.SaveTrusted = m.saveTrusted
	h.Discover = nearby.Directory
	if m.resident.sender != nil {
		h.Push = m.resident.sender.Status()
	}
	h.WorkView = m.workView
	h.DeviceView = m.deviceRoutes
	m.sharing.incoming = make(map[transferKey]*upload)
	h.WorkAction = m.workAction
	h.ReadOutput = m.readOutput
	h.PreviewNode = m.previewNodeOutput
	h.CanvasSync = m.syncLive
	m.sharing.pulls = map[*link.Device]*pullPanel{}
	h.GitHub = m.deviceGitHub
	h.OnRevoke = func(d *link.Device) {
		m.revokeArena(d)
		if m.practice != nil && m.practice.owner == d {
			m.discardTrial()
		}
		m.closeDeviceGitHub(d)
	}
	m.sharing.host = h
	m.sharing.problem = ""
}

func (m *Model) linkView() link.Snapshot {
	m.checkDelivery()
	v, _ := m.projectView()
	return v
}

// Project a bounded allowlist. Do not copy CLI output, chats, unsent
// drafts, absolute repository paths, model settings or event payloads.
func (m *Model) projectView() (link.Snapshot, string) {
	if m.opening || m.repoPath == "" {
		return link.Snapshot{Notice: "主机正在切换项目"}, ""
	}
	live := m.session.Live()
	v := link.Snapshot{Project: limited(scrub(m.currentProjectName()), 100), Branch: limited(scrub(live.Branch), 180), Agent: limited(scrub(m.selectedTitle()), 96), State: string(live.State), Verification: limited(scrub(testLabel(m.verify)), 300)}
	switch live.State {
	case core.StateRepoOpen, core.StateKept, core.StateReverted, core.StateFailed, core.StateCancelled:
		_, cli := m.selection()
		// Incoming plans have no implicit file grants or private history.
		v.CanPlan = cli != "" && !m.selectedBlocked() && !m.dispatchWorkgroup && !m.inRoom && !m.blockRemoteDraft() && m.canSwitchRepo() && m.draft == "" && m.thread().proposal == "" && len(m.thread().attachments) == 0
		if !v.CanPlan {
			v.Notice = "请在主机选择个人 CLI 成员并清空草稿和引用，或在主机创建计划。"
		}
	case core.StatePlanning, core.StateRunning:
		v.CanCancel = !live.Cancelling
		if live.Cancelling {
			v.Notice = "正在停止并检查工作区"
		}
	case core.StatePlanned:
		v.CanConfirm = !m.arenaLocked()
	case core.StateReviewing:
		v.Notice = "请在主机验收或回退"
	}
	if live.Conflict {
		v.Notice = "请先在主机处理文件冲突"
		v.CanPlan = false
		v.CanConfirm = false
	}
	if t := live.Task; t != nil && live.State != core.StateTaskDraft && live.State != core.StateRepoOpen {
		v.Goal = limited(scrub(t.Description), 6000)
		if !v.CanPlan {
			v.Agent = limited(scrub(t.Author().Name), 96)
			v.Verification = limited(scrub(testLabel(live.Verification)), 300)
		}
		if v.CanConfirm && (len(t.Description) > 6000 || len(t.Steps) > 48 || len(t.Source.ContextRefs) > 32 || len([]rune(testLabel(live.Verification))) > 300) {
			v.Notice = "计划过长，请在主机核对并执行"
			v.CanConfirm = false
		}
		for _, ref := range t.Source.ContextRefs[:min(32, len(t.Source.ContextRefs))] {
			label := scrub(ref.Label)
			if v.CanConfirm && len([]rune(label)) > 220 {
				v.CanConfirm = false
				v.Notice = "引用名称过长，请在主机核对"
			}
			v.Scope = append(v.Scope, limited(label, 220))
		}
		for _, id := range t.Steps[:min(len(t.Steps), 48)] {
			title := stepLabel(id)
			if id == "go-test" {
				title = "运行验证"
			}
			if len(title) > 1200 && v.CanConfirm {
				v.CanConfirm = false
				v.Notice = "步骤过长，请在主机核对"
			}
			v.Steps = append(v.Steps, link.Step{Title: limited(scrub(title), 1200), Status: limited(scrub(live.Status[id]), 32)})
		}
	}
	if rev := live.Review; rev != nil {
		v.Tests = string(rev.TestStatus)
		for _, file := range rev.Files[:min(64, len(rev.Files))] {
			v.Files = append(v.Files, limited(scrub(file), 256))
		}
		v.Diff = limited(scrub(rev.Diff), 24000)
		if len(rev.Files) > 64 || len([]rune(rev.Diff)) > 24000 {
			v.Notice = "仅显示部分变更，请在主机查看完整差异并验收"
		}
	}
	v.Version = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%q %q %q %q %q %q", live.Phase, live.State, m.selectedID, v.Verification, v.Scope, v.Agent))))
	return v, live.Phase
}
func (m *Model) linkAction(cmd link.Command) bool {
	v, phase := m.projectView()
	if v.Version == "" || cmd.Version != v.Version {
		return false
	}
	switch cmd.Action {
	case link.Plan:
		goal := strings.TrimSpace(cmd.Goal)
		if !v.CanPlan || goal == "" || scrub(goal) != goal || strings.ContainsRune(goal, 0) {
			return false
		}
		if m.page != pageResearch {
			m.page = pageDM
		}
		m.draft = goal
		m.thread().mode = executeMode
		return m.startTask(nil, goal, "", nil, false)
	case link.Confirm:
		if !v.CanConfirm || phase == "" {
			return false
		}
		ack := make(chan bool, 1)
		m.confirmAt(phase, ack)
		return <-ack
	case link.Cancel:
		if m.cycleActive() && v.CanCancel && phase != "" {
			m.stopCycle()
			return true
		}
		return v.CanCancel && phase != "" && m.session.CancelAt(phase) == nil
	}
	return false
}

func (m *Model) hostDialog(c *ui.Context, p paint) {
	d := &m.sharing
	if d.lookup != "" && (!d.open || d.host == nil || !d.host.LookupActive()) {
		m.closeLookup()
	}
	if !d.open {
		d.focusNote = nil
		return
	}
	ui.DialogBase(c, &d.open, func(back, panel ui.Element) {
		assets.Enter(c, panel)
		w, h := c.Size()
		if n := d.focusNote; n != nil {
			if slices.Contains(d.notes(), n) && n.from.CanReceiveDraft() && !d.history && !d.settings {
				styleToolPanel(back, panel, p, min(w-36, 520))
				panel.MaxHeight(h - 36)
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					assets.Symbol(c, iconDevices).TextColor(p.brand)
					ui.Text(c, locale.T(c, "跨设备接续")).FontSize(16).FontWeight(600).Grow(1)
					if toolButton(c, p, iconClose, locale.T(c, "关闭"), false, false) {
						d.open = false
					}
				})
				ui.Scroll(c).MaxHeight(max(60, h-132)).Children(func() { m.noteCard(c, p, n) })
				return
			}
			d.focusNote = nil
		}
		if d.lookup != "" {
			styleToolPanel(back, panel, p, min(w-36, 440))
			panel.MaxHeight(h - 36)
			m.lookupQR(c, p)
			return
		}
		if d.showQR {
			if d.host != nil && d.host.Code != "" && time.Now().Before(d.host.Until) {
				styleToolPanel(back, panel, p, min(w-36, 540))
				panel.MaxHeight(h - 36)
				m.pairingQR(c, p, d.host)
				return
			}
			d.showQR = false
		}
		if d.pickingPosition {
			if m.hasRecipients() && m.canSendPosition() {
				m.positionPicker(c, p, back, panel)
				return
			}
			d.pickingPosition = false
		}
		if d.choosing && d.host != nil {
			if devices := d.host.Devices(); m.canChooseDevice(devices) {
				styleToolPanel(back, panel, p, min(w-36, 476))
				panel.MaxHeight(h - 36)
				m.draftPicker(c, p, devices)
				return
			}
			d.choosing = false
			d.preview = nil
		}
		styleToolPanel(back, panel, p, min(w-36, 590))
		// Keep the tabs and footer stationary while network options change.
		panel.Height(min(h-36, 700))
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			assets.Heading(c, iconDevices).TextColor(p.brand)
			ui.Text(c, locale.T(c, "设备连接")).FontSize(19).Bold().Grow(1)
			if glyph(c, p, iconClose, locale.T(c, "关闭设备面板"), locale.T(c, "关闭"), false, false, true) {
				d.open = false
			}
		})
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			m.actionButton(c, p, locale.T(c, "设备连接"), iconDevices, !d.settings && !d.history, false, func() { d.settings, d.history = false, false })
			m.actionButton(c, p, locale.T(c, "后台运行"), iconResident, d.settings, false, func() { d.settings, d.history = true, false })
			m.actionButton(c, p, locale.T(c, "任务通知"), iconHistory, d.history, false, func() { d.settings, d.history = false, true })
		})
		ui.Scroll(c).Key(fmt.Sprint(d.settings, d.history)).Grow(1).Children(func() {
			if d.settings {
				m.residentSettings(c, p)
				return
			}
			if d.history {
				m.alertHistory(c, p)
				return
			}
			ui.Column(c).Gap(13).Children(func() {
				ui.Text(c, m.currentProjectName()).Bold().FontSize(15).SingleLine()

				if d.problem != "" {
					ui.Text(c, locale.T(c, d.problem)).TextColor(p.red)
				}
				host := d.host
				if host == nil {
					ui.Text(c, locale.T(c, "默认仅限本机。共享后可选择网络直连或 Tailscale Serve。")).FontSize(13).TextColor(p.ink2)
					if m.repoPath == "" {
						ui.Text(c, locale.T(c, "请先打开一个项目")).TextColor(p.ink2)
						m.actionButton(c, p, locale.T(c, "选择仓库目录…"), iconRepo, true, m.opening, func() { d.open = false; m.pickRepo() })
						return
					}
					m.actionButton(c, p, locale.T(c, "开启项目共享"), iconDevices, true, m.repoPath == "" || m.opening, m.startSharing)
					return
				}
				if host.Code != "" {
					c.After(time.Second)
				} else {
					c.After(15 * time.Second)
				}
				devices := host.Devices()
				m.recoveryStatus(c, p)
				m.positionCards(c, p, devices)
				if d.outgoing != nil {
					m.deliveryReceipt(c, p, d.outgoing)
				} else if m.canChooseDevice(devices) {
					m.actionButton(c, p, locale.T(c, "交给设备继续"), iconDevices, false, false, func() { d.choosing = true })
				}
				for _, note := range d.notes() {
					m.noteCard(c, p, note)
				}
				m.connectionOptions(c, p, host)
				ui.Text(c, locale.T(c, "配对新设备")).Bold().FontSize(14)
				if host.Code == "" {
					d.showQR = false
					ui.Row(c).AlignItems(ui.Center).Wrap().Gap(12).Children(func() {
						ui.Checkbox(c, &d.readOnly, locale.T(c, "仅允许查看任务和变更"))
						ui.Checkbox(c, &d.trusted, locale.T(c, "信任至撤销"))
					})
					ui.Text(c, locale.T(c, "临时配对有效期为 48 小时。长期信任可跨重启，停止共享或切换项目会清除授权。")).FontSize(12).TextColor(p.ink2)
					if !d.readOnly {
						if d.trusted {
							ui.Text(c, locale.T(c, "两端将加密保存草稿与位置，主机另存最近对话和审查进度。")).FontSize(12).TextColor(p.ink2)
						}
						ui.Text(c, locale.T(c, "可使用主机的 GitHub 账号推送、审批和合并 PR。")).FontSize(12).TextColor(p.amber)
						ui.Text(c, locale.T(c, "完整工作台 · 可读会话、修改成员、调用工具、运行 Agent、验收及回退。可能产生费用并修改主机文件。")).FontSize(12).TextColor(p.amber)
					}
					m.actionButton(c, p, locale.T(c, "生成一次性配对码"), iconPlus, true, len(devices) >= 16, func() {
						d.granted = !d.readOnly
						d.longCode, d.trusted = d.trusted, false
						if d.longCode {
							host.InviteTrusted(d.granted)
						} else if d.granted {
							host.InviteFull()
						} else {
							host.Invite(false)
						}
						d.readOnly = false
						d.reveal = false
						d.showQR = host.NearbyAddress() != ""
					})
				} else {
					role := locale.T(c, "只读")
					if d.granted {
						role = locale.T(c, "完整工作台")
					}
					if d.longCode {
						ui.Text(c, locale.T(c, "信任至撤销")).FontSize(12).Bold().TextColor(p.amber)
					}
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						pill(c, role, p.brand, p.active, p.active)
						code := "•••• •••• ••••"
						if d.reveal {
							code = host.Code
						}
						p.fonts.Monospace(ui.Text(c, code)).FontSize(14).Grow(1).Selectable()
						if glyph(c, p, iconDuplicate, locale.T(c, "复制配对码"), locale.T(c, "复制配对码"), false, false, true) {
							c.WriteClipboard(host.Code)
						}
						m.actionButton(c, p, map[bool]string{false: locale.T(c, "显示"), true: locale.T(c, "隐藏")}[d.reveal], nil, false, false, func() { d.reveal = !d.reveal })
						if glyph(c, p, iconTrash, locale.T(c, "作废配对码"), locale.T(c, "作废配对码"), false, false, true) {
							host.Code = ""
						}
					})
					m.actionButton(c, p, locale.T(c, "配对二维码"), iconDevices, false, host.Code == "", func() { d.showQR = true; d.reveal = false })
					ui.Text(c, fmt.Sprintf(locale.T(c, "还剩 %d 秒 · 仅限一台设备，请通过可信渠道传递"), int(time.Until(host.Until).Seconds()))).FontSize(12).TextColor(p.ink2)
				}
				if pool := d.pool; pool != nil && (len(pool.Links) > 0 || pool.warning != "") {
					ui.Text(c, locale.T(c, "协作主机")).Bold().FontSize(14)
					v := pool.view()
					if v.Warning != "" {
						ui.Text(c, locale.T(c, v.Warning)).FontSize(12).TextColor(p.amber)
					}
					for _, n := range v.Nodes {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, n.Name).SingleLine().Grow(1)
							state := "离线"
							if n.Incoming {
								state = "接收任务"
							} else if n.Ready {
								state = "已就绪"
							} else if n.Online {
								state = "执行中"
							}
							pill(c, locale.T(c, state), p.brand, p.active, p.active)
							ui.Text(c, trustLabel(c, n.Until)).FontSize(12)
							m.actionButton(c, p, locale.T(c, "撤销"), nil, false, false, func() { _ = m.unlink(pool, n.Node) })
						})
						if n.Incoming {
							var options []link.Preset
							for _, id := range m.loanIDs() {
								if s, ok := m.loanSpeaker(id); ok {
									options = append(options, link.Preset{ID: id, Name: s.name})
								}
							}
							d.loanPicker.Pick(c, n, options, false, func(id string) {
								if e := m.lend(n.Node, n.Lending, id); e != nil {
									d.problem = e.Error()
								}
							})
						} else if n.Loan != nil {
							ui.Text(c, locale.T(c, "远端成员")+"  ·  "+n.Loan.Name).FontSize(12).TextColor(p.brand)
						}

					}
					if len(v.Tasks) > 0 {
						m.loanGuidance(c, v.Tasks)
						ui.Text(c, fmt.Sprintf("%s · %.1f / 512 MiB", locale.T(c, "后台任务"), float64(v.Bytes)/(1<<20))).FontSize(13)
						for _, a := range v.Tasks {
							if a.Retry {
								ui.Text(c, locale.T(c, "执行曾中断，请先核对外部操作再重试。")).FontSize(12).TextColor(p.amber)
								ui.Text(c, a.Member+" · "+a.Goal).FontSize(12)
							}
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, a.Name+" · "+a.Scope).SingleLine().Grow(1).FontSize(12)
								if a.Retry {
									m.actionButton(c, p, locale.T(c, "确认执行"), nil, false, false, func() { _ = pool.retry(a.ID) })
								}
								if stop := pool.active[a.ID]; stop != nil {
									m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, stop)
								}
							})
						}
					}
				}
				ui.Text(c, fmt.Sprintf(locale.T(c, "已授权设备   %d / 16"), len(devices))).Bold().FontSize(14)
				for _, run := range d.peers {
					if run.result.State != "running" {
						continue
					}
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, fmt.Sprintf("%s   ·   %s   ·   %.10s   ·   %s", locale.T(c, "执行中"), run.job.Member, run.job.Base, run.job.Scope)).FontSize(12).TextColor(p.brand).Grow(1).Basis(0)
						m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, run.cancel)
					})
				}
				if host.LastAction != "" {
					ui.Text(c, host.LastAction).TextColor(p.ink2).FontSize(12)
				}
				for _, dev := range slices.Clone(devices) {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, deviceLabel(dev)).SingleLine().Grow(1)
						ui.Text(c, trustLabel(c, dev.Expires)).FontSize(11).TextColor(p.ink2)
						if dev.Control {
							pill(c, locale.T(c, "完整工作台"), p.amber, p.amberBg, p.amberBg)
						} else {
							pill(c, locale.T(c, "只读"), p.brand, p.active, p.active)
						}
						m.actionButton(c, p, locale.T(c, "撤销"), nil, false, false, func() {
							if host.Revoke(dev) != nil {
								d.problem = "无法保存设置"
							}
						})
					})
				}
			})
		})
		if d.host != nil && !d.settings && !d.history {
			m.actionButton(c, p, locale.T(c, "停止共享并断开所有设备"), iconStop, false, false, m.stopSharing)
		}
	})
	if !d.open || d.settings || d.history || d.choosing || d.pickingPosition {
		d.showQR = false
	}
	if !d.open || d.settings || d.history {
		d.pickingPosition = false
		d.positionProblem = ""
		d.choosing = false
		d.preview = nil
	}
	if !d.open {
		d.reveal = false
		d.trusted = false
	}
}

func trustLabel(c *ui.Context, until time.Time) string {
	if link.Trusted(until) {
		return locale.T(c, "信任至撤销")
	}
	return until.Local().Format("01-02 15:04")
}

func (m *Model) residentSettings(c *ui.Context, p paint) {
	r := &m.resident
	ui.Column(c).Gap(14).Children(func() {
		option := func(label string, on *bool, disabled bool) bool {
			changed := false
			ui.Row(c).Key(label).MinHeight(34).Gap(12).AlignItems(ui.Center).Children(func() {
				button := assets.Control(c).Label(label).Grow(1).Basis(0).MinHeight(34).AlignItems(ui.Center).Disabled(disabled)
				button.Children(func() { ui.Text(c, label).Grow(1).FontSize(14) })
				changed = ui.Switch(c, on).Label(label).Disabled(disabled).Changed()
				if button.Clicked() && !disabled {
					*on = !*on
					changed = true
				}
			})
			return changed
		}
		ui.Column(c).Gap(10).Background(p.subtle).Padding(14).Radius(10).Children(func() {
			bg, login, notify := r.background, r.login, r.notifications
			if option(locale.T(c, "关闭窗口后继续运行"), &bg, false) {
				r.update(bg, r.notifications)
			}
			if option(locale.T(c, "登录时启动"), &login, r.setLogin == nil) && r.setLogin != nil {
				if err := r.setLogin(login); err != nil {
					r.problem = "无法保存设置"
				} else {
					r.login = login
					r.problem = ""
				}
			}
			if option(locale.T(c, "系统通知"), &notify, false) {
				r.update(r.background, notify)
			}
		})
		ui.Text(c, locale.T(c, "重新打开 Woody 可返回工作台。退出应用或主机休眠会中断执行。")).FontSize(13).TextColor(p.ink2)
		if r.sender != nil {
			status := r.sender.Status()
			var providers []string
			if status.APNs {
				providers = append(providers, "APNs")
			}
			if status.FCM {
				providers = append(providers, "FCM")
			}
			if len(providers) > 0 {
				ui.Text(c, locale.T(c, "锁屏推送")+" · "+strings.Join(providers, " / ")).FontSize(13).TextColor(p.brand)
			}
		}
		if m.sharing.host != nil {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				assets.Inline(c, iconDevices).TextColor(p.brand)
				ui.Text(c, m.currentProjectName()).Grow(1).SingleLine().FontSize(14).Bold()
				pill(c, locale.T(c, "已就绪"), p.brand, p.active, p.active)
			})
			p.fonts.Monospace(ui.Text(c, m.sharing.host.Address)).FontSize(13).Selectable().TextColor(p.ink2)
			ui.Text(c, fmt.Sprintf(locale.T(c, "已授权设备   %d / 16"), len(m.sharing.host.Devices()))).FontSize(13).TextColor(p.ink2)
		}
		if r.problem != "" {
			ui.Text(c, locale.T(c, r.problem)).TextColor(p.amber)
		}
	})
}

func (m *Model) alertHistory(c *ui.Context, p paint) {
	ui.Column(c).Gap(10).Children(func() {
		ui.Text(c, m.currentProjectName()).Bold().FontSize(15).SingleLine()
		if len(m.resident.alerts) == 0 {
			ui.Text(c, locale.T(c, "暂无通知")).TextColor(p.ink2)
		}
		for _, a := range m.resident.alerts {
			ui.Row(c).Padding(10).Gap(9).Background(p.subtle).Radius(8).AlignItems(ui.Center).Children(func() {
				color := p.brand
				if a.State == "failed" || a.State == "interrupted" {
					color = p.amber
				}
				ui.Box(c).Size(7, 7).Radius(4).Background(color)
				title := locale.T(c, a.Label())
				if a.State == "approval" {
					title += "  ·  " + a.ID[:min(len(a.ID), 6)]
				}
				if a.Issue > 0 {
					title = fmt.Sprintf("GitHub #%d · %s", a.Issue, title)
				}
				ui.Text(c, title).Grow(1).FontSize(14)
				ui.Text(c, a.When.Local().Format("01-02 15:04")).FontSize(12).TextColor(p.ink2)
			})
		}
	})
}
