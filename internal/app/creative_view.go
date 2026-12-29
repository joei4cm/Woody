package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/windowframe"
	"woody/internal/workflow"
)

var creativeModes = []struct {
	title string
	icon  *ui.SVG
}{
	{"Markdown", iconComposeNote}, {"日历", iconPlan}, {"生成图片", iconPalette}, {"图生视频", iconPlay}, {"创作画布", iconCanvas}, {"媒体库", iconHistory},
}

func (m *Model) creativeStart(c *ui.Context, n *notebook) {
	ui.Row(c).Center().Gap(6).Wrap().Children(func() {
		if assets.StudioLink(c, iconCanvas, "创作画布", false) {
			m.openCreative(n.draft)
			m.creative.mode = directorMode
		}
		if assets.StudioLink(c, iconFlow, "工作流", false) {
			if m.creative.mode == libraryMode {
				m.creative.mode = documentMode
			}
			m.openCreative(n.draft)
		}
		if assets.StudioLink(c, iconHistory, "媒体库", false) {
			m.openCreative("")
			m.creative.mode = libraryMode
		}
	})
}

func (m *Model) creativeView(c *ui.Context, p paint) {
	d := &m.creative
	w, h := c.Size()
	busy := d.cancel != nil
	canFocus := d.mode == directorMode && m.canFocusCanvas()
	if !canFocus {
		d.canvasFocus = false
	}
	windowframe.Header(c, m.currentDensity().headerHeight(), 12).AlignItems(ui.Center).Gap(9).Background(p.chrome).Children(func() {
		if glyph(c, p, iconBack, locale.T(c, "返回"), locale.T(c, "返回"), false, false, true) || !m.previews.viewer.open && len(m.permissions) == 0 && pressedOnce(c, 0, ui.KeyEscape) {
			if d.canvasFocus {
				d.canvasFocus = false
			} else if x := m.director.transfer.results; d.mode == directorMode && x != nil {
				if x.expanded {
					x.expanded = false
				} else {
					m.director.closeNodeResults()
				}
			} else if d.mode == directorMode && m.director.transfer.comparison != nil {
				m.backFromBranch()
			} else if d.mode == directorMode && m.director.transfer.history != nil {
				if m.director.transfer.history.edit != nil {
					m.director.transfer.history.edit = nil
				} else if m.director.transfer.history.armed {
					m.director.transfer.history.armed = false
				} else {
					m.director.transfer = canvasTransfer{}
				}
			} else if d.mode == directorMode && m.director.transfer.boards != nil {
				m.director.transfer = canvasTransfer{}
			} else if d.mode == directorMode && m.director.live != nil && m.director.live.discussion.open {
				m.director.live.discussion.open = false
			} else {
				m.leaveLiveView(c.Now())
				d.open = false
				m.director.preview, m.director.previewName = nil, ""
				d.clear = false
			}
		}
		brandMark(c, 24)
		name := locale.T(c, "工作流")
		if d.canvasFocus {
			name = locale.T(c, "创作画布")
		}
		ui.Text(c, name).FontWeight(600).FontSize(14)
		ui.Spacer(c)
		if busy {
			assets.Activity(c, p.brand)
		}
		msg, color := d.status, p.ink2
		if d.problem != "" {
			msg, color = d.problem, p.red
		}
		if msg != "" {
			ui.Text(c, locale.T(c, msg)).FontSize(12).TextColor(color).SingleLine().Shrink(1).Tooltip(locale.T(c, msg))
		}
		if busy && (d.status == "等待 ComfyUI" || m.director.planning) {
			m.actionButton(c, p, locale.T(c, "停止等待"), iconStop, false, false, d.cancel)
		}
		if canFocus {
			assets.CanvasFocus(c, &d.canvasFocus, false)
		}
	})
	if d.canvasFocus {
		m.director.sound.Stop()
		m.director.monitor.Wide = false
		m.liveBeforeFrame()
		defer m.liveAfterFrame(c)
		assets.Enter(c, ui.Column(c).Grow(1).Padding(6, 10).Gap(6)).Children(func() {
			if m.director.live != nil {
				m.liveNotices(c, p)
			}
			stage := ui.Column(c).Grow(1).Basis(0).Gap(6)
			room := stage.Bounds().H
			if room <= 0 {
				room = h - m.currentDensity().headerHeight() - 12
				c.After(time.Millisecond)
			}
			stage.Children(func() { m.cutViewport(c, p, w, max(120, room-38)) })
		})
		return
	}
	ui.Column(c).Grow(1).Margin(8, 10, 10, 10).Radius(12).Clip().Border(1, p.line).Background(p.canvas).Children(func() {
		ui.Row(c).Role(ui.RoleTabList).Padding(0, 10).Gap(4).AlignItems(ui.Center).Children(func() {
			for i, item := range creativeModes {
				if p.fonts.SectionTab(c, item.icon, locale.T(c, item.title), d.mode == i, w < 840, 0, chooseHeight(w < 640)) {
					if d.mode == directorMode && i != d.mode {
						m.director.closeNodeResults()
						m.leaveLiveView(c.Now())
					}
					d.mode = i
					m.director.reviewing = false
					m.director.armed = ""
					d.clear = false
					d.deleting = ""
					if !busy {
						d.status, d.problem = "", ""
					}
				}
			}
		})
		ui.Box(c).Height(1).Background(p.line)
		if d.incoming != "" && d.mode != videoMode && d.mode != libraryMode {
			ui.Row(c).Gap(6).Padding(6, 12).Background(p.active).AlignItems(ui.Center).Children(func() {
				ui.Text(c, d.incoming).FontSize(13).SingleLine().Grow(1).Basis(0).Tooltip(limited(d.incoming, 400))
				if d.mode == imageMode {
					m.actionButton(c, p, locale.T(c, "切换草稿"), nil, false, busy, func() {
						d.text, d.incoming = d.incoming, d.text
						d.clear = false
					})
				}
				m.actionButton(c, p, locale.T(c, "追加到草稿"), iconComposeNote, false, false, func() { d.text = strings.TrimSpace(d.text + "\n\n" + d.incoming); d.incoming = "" })
				if glyph(c, p, iconClose, locale.T(c, "取消"), locale.T(c, "取消"), false, false, true) {
					d.incoming = ""
				}
			})
		}
		assets.Enter(c, ui.Scroll(c).Key(d.mode).Grow(1)).Children(func() {
			ui.Column(c).AlignItems(ui.Center).Padding(14).Children(func() {
				limit := float32(1080)
				if d.mode == directorMode && !m.director.reviewing {
					limit = 1620
				}
				ui.Column(c).Width(min(limit, w-58)).Gap(16).Children(func() {
					if d.mode == libraryMode {
						m.outputList(c, p)
						return
					}
					if d.mode == directorMode {
						m.directorView(c, p, w)
					} else if w >= 810 {
						ui.Row(c).Gap(20).AlignItems(ui.Stretch).Children(func() {
							ui.Column(c).Basis(0).Grow(1).Gap(10).Children(func() { m.creativeEditor(c, p, h) })
							ui.Column(c).Basis(0).Grow(1).Gap(9).Children(func() { m.creativePreview(c, p, h) })
						})
					} else {
						m.creativeEditor(c, p, min(h, 530))
						m.creativePreview(c, p, min(h, 530))
					}
					m.outputList(c, p)
				})
			})
		})
	})
}

func chooseHeight(stacked bool) float32 {
	if stacked {
		return 60
	}
	return 44
}

func (m *Model) creativeEditor(c *ui.Context, p paint, h float32) {
	d := &m.creative
	busy := d.cancel != nil
	media := d.mode >= imageMode
	title := locale.T(c, "草稿")
	hint := locale.T(c, "写下想法，或粘贴材料…")
	if d.mode == agendaMode {
		hint = time.Now().Format("2006-01-02") + " 09:00-09:30  " + locale.T(c, "标题")
	}
	if d.mode == imageMode {
		title = locale.T(c, "提示词")
		hint = locale.T(c, "描述画面、构图与光线")
	}
	if d.mode == videoMode {
		title = "PNG  ·  1024 × 576"
	}
	ui.Row(c).Height(30).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600)
		ui.Spacer(c)
		if d.mode != videoMode {
			if glyph(c, p, iconDuplicate, locale.T(c, "复制全文"), locale.T(c, "复制全文"), false, d.text == "", true) {
				c.WriteClipboard(d.text)
			}
			if d.clear {
				m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { d.clear = false })
				m.actionButton(c, p, locale.T(c, "确认清空"), nil, false, busy, func() { d.text = ""; d.clear = false; d.status = "" })
			} else if glyph(c, p, iconClose, locale.T(c, "清空"), locale.T(c, "清空"), false, d.text == "" || busy, true) {
				d.clear = true
			}
		} else {
			m.actionButton(c, p, locale.T(c, "选择文件"), iconClipFile, false, busy, m.pickFrame)
		}
	})
	size := max(148, min(366, h*.39))
	if d.mode == videoMode {
		framePanel(c, p, d.picture, size)
	} else {
		field := ui.TextAreaBase(c.Key(d.mode), &d.text).Label(title).Placeholder(hint).Height(size).FontSize(14).LineHeight(1.52).Background(p.subtle).Radius(10).Padding(12)
		if field.Changed() && !busy {
			d.status = ""
			d.clear = false
		}
		if field.FocusWithin() {
			field.Border(1, p.brand)
		} else {
			field.Border(1, p.line)
		}
	}
	valid := strings.TrimSpace(d.text) != "" && len(d.text) <= workflow.MaxText
	if d.mode == agendaMode {
		_, bad := workflow.Agenda(d.text)
		valid = valid && bad == 0
	}
	if media {
		video := d.mode == videoMode
		models := workflow.ModelsFor(d.models, video)
		model := d.mediaModel(models)
		label := "SDXL · 1024 × 576"
		if d.mode == videoMode {
			label = workflow.VideoProfile(model).Label()
			if label == "" {
				label = locale.T(c, "视频模型")
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1)
			m.actionButton(c, p, locale.T(c, "检查连接"), iconScan, false, busy, m.discoverMedia)
		})
		if d.scanned && len(models) > 0 {
			current := model
			if model != "" && d.model[d.mode-imageMode] == "" {
				current = autoMediaKey
			}
			auto := locale.T(c, "自动") + " · " + recommendMedia(models, model, video)
			options := []option{{"", locale.T(c, "选择模型")}, {autoMediaKey, auto}}
			for _, v := range models {
				options = append(options, option{v, v})
			}
			ui.Row(c).Height(32).Children(func() { choose(c, current, options, d.chooseMedia) })
		}
		if d.scanned && len(models) == 0 {
			ui.Text(c, locale.T(c, "未找到兼容模型")).TextColor(p.red).FontSize(12)
		}
		valid = model != "" && (!video && valid && len(d.text) <= 8192 || video && len(d.frame) > 0)
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		if d.mode != videoMode {
			limit := workflow.MaxText
			if media {
				limit = 8192
			}
			col := p.ink3
			if len(d.text) > limit {
				col = p.red
			}
			ui.Text(c, fmt.Sprintf("%d / %d B", len(d.text), limit)).FontSize(11).TextColor(col).SingleLine().Shrink(1)
		}
		ui.Spacer(c)
		if media {
			m.actionButton(c, p, locale.T(c, creativeModes[d.mode].title), iconPlay, true, busy || !valid, func() { m.renderMedia("") })
		} else {
			m.actionButton(c, p, locale.T(c, "保存到本机"), iconSave, true, busy || !valid, m.saveOutput)
		}
	})
}

func framePanel(c *ui.Context, p paint, img ui.ImageSource, h float32) {
	ui.Column(c).Radius(10).Background(p.subtle).Height(h).Clip().Center().Children(func() {
		if img != nil {
			ui.Image(c, img).Fill().Fit(ui.Contain)
		} else {
			assets.Heading(c, iconPalette).TextColor(p.ink3)
			ui.Text(c, "PNG").FontSize(13).TextColor(p.ink2)
		}
	})
}

func (m *Model) creativePreview(c *ui.Context, p paint, h float32) {
	d := &m.creative
	ui.Row(c).Height(30).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Text(c, locale.T(c, "预览")).FontSize(14).FontWeight(600)
		ui.Spacer(c)
		if d.mode >= imageMode {
			ui.Text(c, "ComfyUI · 127.0.0.1:8188").FontSize(12).TextColor(p.ink2)
		}
	})
	switch d.mode {
	case agendaMode:
		ui.Text(c, "YYYY-MM-DD HH:MM-HH:MM  "+locale.T(c, "标题")).FontSize(13).TextColor(p.brand)
		ui.Text(c, locale.T(c, "按本地时间导出 ICS，不直接写入日历")).FontSize(13).TextColor(p.ink2)
		events, bad := workflow.Agenda(d.text)
		if bad != 0 && d.text != "" {
			ui.Text(c, fmt.Sprintf(locale.T(c, "请检查第 %d 行的日期和时间"), bad)).TextColor(p.red).FontSize(13)
		}
		for _, e := range events {
			ui.Row(c).Padding(9).Gap(9).Radius(8).Background(p.subtle).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(3, 32).Radius(2).Background(p.brand)
				ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
					ui.Text(c, e.Start.Format("2006-01-02   15:04")+"–"+e.End.Format("15:04")).FontSize(12).TextColor(p.brand)
					ui.Text(c, e.Title).FontSize(14).FontWeight(500)
				})
			})
		}
	case imageMode, videoMode:
		if d.mode == imageMode && d.picture != nil {
			framePanel(c, p, d.picture, min(265, h*.32))
			m.actionButton(c, p, locale.T(c, "图生视频"), iconPlay, false, d.cancel != nil, func() { d.mode = videoMode })
		} else {
			ui.Column(c).Radius(10).Clip().Children(func() {
				assets.PanoramaActive(c, ui.Column(c).Height(122).Justify(ui.Center).Padding(16), m.appearance.landscape().ID, false).Children(func() {
					ui.Text(c, "PNG   →   MP4").FontWeight(600).FontSize(17)
				})
			})
		}
		ui.Text(c, locale.T(c, "仅提交提示词或所选图片到本机 ComfyUI")).FontSize(13).LineHeight(1.5).TextColor(p.ink2)
		ui.Text(c, "SDXL  ·  SVD / XT  ·  Wan 2.1").FontSize(12).TextColor(p.ink3)
	default:
		if d.text == "" {
			ui.Text(c, "# Markdown\n\n- [ ] "+locale.T(c, "待办")).FontSize(14).TextColor(p.ink3)
			return
		}
		if len(d.text) > workflow.MaxText {
			return
		}
		p.fonts.MarkdownTasks(c, &d.text)
	}
}

func (m *Model) outputList(c *ui.Context, p paint) {
	d, l := &m.creative, &m.library
	tr := func(k string) string { return locale.T(c, k) }
	w, _ := c.Size()
	if d.mode != libraryMode {
		ui.Box(c).Height(1).Background(p.line)
	}
	ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
		assets.Symbol(c, iconHistory).TextColor(p.ink2)
		ui.Text(c, tr("媒体库")).FontSize(14).FontWeight(600)
		ui.Text(c, fmt.Sprint(len(d.files))).FontSize(12).TextColor(p.ink2)
		ui.Spacer(c)
		if d.mode == libraryMode {
			m.actionButton(c, p, tr("导入 WAV"), iconClipFile, false, d.cancel != nil, m.importWAV)
		}
		if glyph(c, p, iconRetry, tr("刷新"), tr("刷新"), false, d.cancel != nil, true) {
			m.resetLibraryPage()
			m.loadOutputs()
		}
	})
	if len(d.files) == 0 && l.query == "" && l.ext == "" {
		if d.mode == libraryMode {
			ui.Column(c).AlignItems(ui.Center).Padding(48, 8).Gap(14).Children(func() {
				assets.Heading(c, iconPalette).TextColor(p.brand)
				ui.Text(c, tr("还没有作品。生成图片或导入素材后，就能在这里继续创作。")).TextColor(p.ink2).FontSize(14)
				m.actionButton(c, p, tr("生成图片"), iconPalette, true, d.cancel != nil, func() { d.mode = imageMode })
			})
		}
		return
	}
	m.libraryFilters(c, p)
	files := l.matches(d.files)
	if len(files) < len(d.files) {
		label := tr("搜索结果")
		if len(files) == 0 {
			label = tr("没有匹配项")
		}
		ui.Text(c, fmt.Sprintf("%s  ·  %d / %d", label, len(files), len(d.files))).FontSize(12).TextColor(p.ink2)
	}
	var targets []*link.Device
	if h := m.sharing.host; h != nil {
		for _, dev := range h.Devices() {
			if dev.CanReceiveDraft() {
				targets = append(targets, dev)
			}
		}
	}
	visible := files[:min(d.limit, len(files))]
	if d.mode == libraryMode {
		// Fixed column widths keep the last row and its action targets stable
		// when a filter shortens the result set.
		width := min(float32(1080), w-58)
		cols := max(1, min(3, int((width+14)/320)))
		tile := (width - 14*float32(cols-1)) / float32(cols)
		for group := range slices.Chunk(visible, cols) {
			ui.Row(c).Gap(14).AlignItems(ui.Stretch).Children(func() {
				for _, name := range group {
					m.libraryTile(c, p, name, tile, len(targets) > 0)
				}
			})
			for _, name := range group {
				m.deliveryDetails(c, p, name, targets)
			}
		}
	} else {
		for _, name := range visible {
			ext := filepath.Ext(name)
			row := ui.Row(c).Key(name).Gap(7).Padding(6, 9).AlignItems(ui.Center).Wrap().Radius(8)
			if name == d.selected || l.showing(name) {
				row.Background(p.active)
			} else if row.Hovered() {
				row.Background(p.hover)
			}
			row.Children(func() {
				if ext == ".png" {
					m.libraryThumbnail(c, p, name, 72, 48)
				} else {
					pill(c, strings.ToUpper(ext[1:]), p.brand, p.active, p.line)
				}
				ui.Text(c, libraryLabel(name)).SingleLine().Grow(1).Basis(160).FontSize(13).Tooltip(name).Selectable()
				m.deliveryActions(c, p, name, len(targets) > 0)
			})
			m.deliveryDetails(c, p, name, targets)
		}
	}
	if d.limit < len(files) {
		m.actionButton(c, p, locale.T(c, "加载更多"), iconDown, false, false, func() { d.limit += 16 })
	}
}

func (m *Model) deliveryActions(c *ui.Context, p paint, name string, canShare bool) {
	d, l := &m.creative, &m.library
	tr := func(k string) string { return locale.T(c, k) }
	w, _ := c.Size()
	ext, busy := filepath.Ext(name), d.cancel != nil
	if d.deleting == name {
		m.actionButton(c, p, tr("取消"), nil, false, false, func() { d.deleting = "" })
		m.actionButton(c, p, locale.Confirm(c, "删除副本"), iconTrash, false, busy, func() {
			l.versions = nil
			m.removeOutput(name)
		})
		return
	}
	if ext == ".png" || ext == ".wav" {
		if w >= 700 || d.mode == libraryMode {
			m.actionButton(c, p, tr("引用素材"), iconClipFile, false, busy, func() { m.attachLibrary(name) })
		} else if glyph(c, p, iconClipFile, tr("引用素材"), tr("引用素材"), false, busy, true) {
			m.attachLibrary(name)
		}
		if ext == ".png" && glyph(c, p, iconBranch, tr("版本"), tr("历史记录"), l.showing(name), busy, true) {
			m.toggleVersions(name)
		}
	}
	switch ext {
	case ".png":
		if glyph(c, p, iconPlay, tr("图生视频"), tr("图生视频"), false, busy, true) {
			m.useOutput(name)
		}
	case ".md":
		m.actionButton(c, p, tr("重新编辑"), iconForward, false, busy, func() { m.useOutput(name) })
	case ".job":
		m.actionButton(c, p, tr("继续获取"), iconRetry, false, busy, func() { m.useOutput(name) })
	}
	if ext != ".job" {
		if (ext == ".png" || ext == ".mp4" || ext == ".wav") && !m.materialLibrary().blocked {
			var id string
			for _, e := range m.materialLibrary().entries {
				if e.Name == name {
					id = e.Output.ID
					break
				}
			}
			key := "收藏并共享"
			if id != "" {
				key = "共享素材"
			}
			if glyph(c, p, assets.MaterialIcon, tr(key), tr(key), id != "" || l.publish == name, busy, true) {
				if id != "" {
					m.director.shelf.Open = true
					d.mode = directorMode
					m.viewMaterial(m.materialLibrary().find(id).Output)
				} else if l.publish == name {
					l.publish = ""
				} else {
					l.publish = name
				}
			}
		}
		if canShare && glyph(c, p, iconDevices, tr("交给设备继续"), tr("交给设备继续"), d.sending == name, busy, true) {
			if d.sending == name {
				d.sending = ""
			} else {
				d.sending = name
			}
		}
		if glyph(c, p, iconSave, tr("另存为"), tr("另存为"), false, busy, true) {
			m.exportOutput(name)
		}
	}
	if d.mode == libraryMode {
		ui.Spacer(c)
	}
	if glyph(c, p, iconTrash, tr("删除副本"), tr("删除副本"), false, busy, true) {
		d.deleting, d.sending = name, ""
	}
}

func (m *Model) deliveryDetails(c *ui.Context, p paint, name string, targets []*link.Device) {
	d, l := &m.creative, &m.library
	busy := d.cancel != nil
	if l.publish == name && d.deleting != name {
		m.confirmMaterial(c, p, name, "")
	}
	if l.showing(name) && d.deleting != name {
		m.libraryVersions(c, p)
	}
	if d.sending == name && !busy && len(targets) > 0 {
		ui.Column(c).Padding(8).Radius(9).Background(p.subtle).Gap(4).Children(func() {
			ui.Text(c, locale.T(c, "交给设备继续")+"  ·  "+name).FontSize(12).TextColor(p.ink2).SingleLine()
			for _, dev := range targets {
				s := m.studioFor(dev)
				if s == nil {
					continue
				}
				i := slices.IndexFunc(s.items, func(item studioEntry) bool { return item.Name == name })
				if i < 0 {
					if deviceChoice(c, p, dev) {
						m.sendOutput(name, dev)
					}
				} else {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, deviceLabel(dev)).SingleLine().Grow(1).Basis(0).FontSize(13)
						m.actionButton(c, p, locale.T(c, "停止共享文件"), iconClose, false, false, func() {
							if s.save(slices.Delete(slices.Clone(s.items), i, i+1)) != nil {
								d.problem = "无法移除本机记录"
							} else {
								d.status = ""
								d.sending = ""
							}
						})
					})
				}
			}
		})
	}

}
