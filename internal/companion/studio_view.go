package companion

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

var studioIcon = assets.Icon("flow")
var previewIcon = assets.Icon("show")
var studioIcons = []*ui.SVG{editQuestion, checks, assets.Icon("palette"), assets.Icon("play")}
var studioTabs = []string{"Markdown", "日历", "生成图片", "图生视频"}

func (m *Model) studioPage(c *ui.Context, h *host, v *link.StudioView) {
	s, t := &h.studio, c.Theme()
	if s.canvas.open && v.Canvas != nil {
		m.canvasPage(c, h, v)
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	width, _ := viewport(c)
	split := width-m.sideWidth(width) >= 690
	if split {
		s.files = false
	}
	// Any change in the visible plan invalidates its pending confirmation.
	if s.launch.ID != "" && (!slices.Contains(v.Plans, s.launch) || v.Active != "" || !fullAccess(h)) {
		s.launch = link.Launch{}
	}
	ui.Row(c).AlignItems(ui.Center).Padding(0, 8).Gap(6).Children(func() {
		if glyph(c, back, tr("返回"), false, false) {
			if s.files {
				s.backToEditor()
			} else {
				s.stopDownload()
				h.panel = ""
			}
		}
		ui.Text(c, tr("工作流")).FontWeight(600).FontSize(16).SingleLine().Grow(1).Basis(0)
		if v.Active != "" {
			assets.Activity(c, t.Accent)
		}
		if !s.files && s.mode != 3 && s.draft != "" {
			if glyph(c, xmark, tr("清空"), s.clear, false) {
				s.clear = !s.clear
			}
			if s.mode == 0 {
				if s.preview {
					if glyph(c, editQuestion, tr("编辑"), false, false) {
						s.preview = false
					}
				} else if glyph(c, previewIcon, tr("预览"), false, false) {
					s.preview = true
				}
			}
		}
		if !split {
			label, ico := tr("交付物"), repo
			if s.files {
				label, ico = tr("编辑"), editQuestion
			}
			if m.action(c, label, ico, false, false) {
				if s.files {
					s.backToEditor()
				} else {
					s.files = true
					s.dismiss, s.clear, s.launch = "", false, link.Launch{}
				}
			}
		}
	})
	line(c)
	if s.frame != "" && !slices.ContainsFunc(v.Items, func(item link.Output) bool { return s.frame == item.ID && item.Format == "png" }) {
		s.frame, s.image = "", nil
	}
	busy := h.busy || !fullAccess(h) || h.outstanding != nil || v.Active != "" || h.view.Receipt == nil
	if split {
		ui.Row(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1.2).Basis(0).Children(func() { section(c, "studio-edit", func() { m.studioEditor(c, h, v, busy) }) })
			ui.Box(c).Width(1).Background(t.Border)
			ui.Column(c).Grow(1).Basis(0).Children(func() {
				section(c, "studio-shelf", func() { m.studioShelf(c, h, v, busy) })
			})
		})
	} else if s.files {
		section(c, "studio-files", func() {
			if v.Incremental {
				m.studioShelf(c, h, v, busy)
			} else {
				m.studioOutputs(c, h, v, busy)
			}
		})
	} else {
		sectionBody(c, ui.Scroll(c).Key("studio").Grow(1), 4, func() { m.studioEditor(c, h, v, busy); line(c); m.studioShelf(c, h, v, busy) })
	}
}

func (m *Model) studioEditor(c *ui.Context, h *host, v *link.StudioView, busy bool) {
	s, t := &h.studio, c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	ui.Row(c).Role(ui.RoleTabList).Children(func() {
		for i, label := range []string{"MD", "ICS", "PNG", "MP4"} {
			name := tr(studioTabs[i])
			if w, _ := c.MeasureText(500, ui.Span{Font: t.Font, Text: name, Size: assets.LabelSize(c, 11)}); w <= 63 {
				label = name
			}
			if m.typePicker.Active.SectionTab(c, studioIcons[i], label, s.mode == i, true, 0, 52) {
				s.clear = false
				s.mode = i
				s.dismiss, s.note, s.launch = "", "", link.Launch{}
			}
		}
		if v.Canvas != nil && m.typePicker.Active.SectionTab(c, editorJoin, tr("画布"), v.Incoming != nil || s.canvas.dirty || v.Live != nil, true, 0, 52) {
			h.openCanvas()
		}
	})
	if s.clear {
		ui.Row(c).Gap(6).Wrap().Children(func() {
			if m.button(c, tr("取消"), false, false) {
				s.clear = false
			}
			if m.button(c, tr("确认清空"), false, false) {
				s.draft, s.preview, s.clear = "", false, false
			}
		})
	}
	if s.incoming != "" {
		card(c, func() {
			ui.Text(c, s.incoming).FontSize(13).MaxLines(2)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				if m.button(c, tr("追加到草稿"), false, false) {
					if s.draft == "" {
						s.draft = s.incoming
					} else {
						s.draft = strings.TrimSpace(s.draft + "\n\n" + s.incoming)
					}
					s.incoming = ""
				}
				if glyph(c, xmark, tr("取消"), false, false) {
					s.incoming = ""
				}
			})
		})
	}
	limit := 18000
	if s.mode == 2 {
		limit = 8192
	}
	valid := len(s.draft) <= limit && strings.TrimSpace(s.draft) != ""
	if s.mode != 3 {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, tr(studioTabs[s.mode])).FontSize(assets.LabelSize(c, 15)).FontWeight(600).Grow(1).Basis(0)
			col := t.TextMuted
			if len(s.draft) > limit {
				col = t.Danger
			}
			ui.Text(c, fmt.Sprintf("%d / %d B", len(s.draft), limit)).FontSize(11).TextColor(col)
		})
	}
	if s.mode == 0 && s.preview && s.draft != "" {
		card(c, func() { m.typePicker.Active.MarkdownTasks(c, &s.draft) })
	} else if s.mode != 3 {
		hint := []string{tr("写下想法，或粘贴材料…"), time.Now().Format("2006-01-02") + " 09:00-09:30  " + tr("标题"), tr("描述画面、构图与光线")}[s.mode]
		if ui.TextAreaBase(c.Key(s.mode), &s.draft).Height(124).Padding(12).FontSize(15).LineHeight(1.45).Background(t.Background).Radius(10).Border(1, assets.InputBorder(c)).Label(tr("草稿")).Placeholder(hint).Changed() {
			s.clear = false
			s.note = ""
		}
	} else if s.image != nil {
		ui.Column(c).Background(t.Background).Radius(10).Clip().Children(func() {
			assets.Change(c, ui.Box(c).Height(150), s.frame).Children(func() { ui.Image(c, s.image).Fill().Fit(ui.Contain) })
			ui.Row(c).AlignItems(ui.Center).Padding(0, 4, 0, 10).Gap(6).Children(func() {
				tag(c, "PNG", t.Accent)
				muted(c, s.frame[:min(len(s.frame), 5)])
				assets.Inline(c, nextIcon).TextColor(t.TextMuted)
				tag(c, "MP4", t.Accent)
				ui.Spacer(c)
				if glyph(c, xmark, tr("移除引用"), false, false) {
					s.frame, s.image = "", nil
				}
			})
		})
	} else {
		muted(c, tr("从交付物选择一张 PNG"))
	}
	if s.mode == 1 {
		events, line := workflow.Agenda(s.draft)
		valid = valid && line == 0
		if line != 0 && s.draft != "" {
			ui.Text(c, fmt.Sprintf(tr("请检查第 %d 行的日期和时间"), line)).TextColor(t.Danger).FontSize(13)
		} else {
			muted(c, tr("按本地时间导出 ICS，不直接写入日历"))
		}
		for _, e := range events[:min(3, len(events))] {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, e.Start.Format("01-02  15:04")+"–"+e.End.Format("15:04")).TextColor(t.Accent).FontSize(12)
				ui.Text(c, e.Title).FontSize(13).SingleLine().Basis(0).Grow(1)
			})
		}
		if len(events) > 3 {
			muted(c, fmt.Sprintf("+ %d", len(events)-3))
		}
	}
	op := link.Operation{Mode: []string{"md", "ics", "png", "mp4"}[s.mode], Text: s.draft}
	action := tr("保存到主机")
	if s.mode >= 2 {
		model := &s.models[s.mode-2]
		models := workflow.ModelsFor(v.Models, s.mode == 3)
		if !slices.Contains(models, *model) {
			*model = ""
		}
		if s.mode == 3 {
			op.Text = ""
			op.Target = s.frame
			valid = s.frame != ""
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			label := "SDXL"
			if s.mode == 3 {
				label = workflow.VideoProfile(*model).Label()
				if label == "" {
					label = tr("视频模型")
				}
			}
			ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
				ui.Text(c, "ComfyUI").FontSize(14).FontWeight(600)
				muted(c, label)
			})
			if m.button(c, tr("检查连接"), false, busy) {
				m.studioSend(h, link.Operation{Mode: "scan"})
			}
		})
		if len(models) > 0 {
			pick(c, model, models, models, tr("选择模型"))
		} else if len(v.Models) > 0 {
			muted(c, tr("未找到兼容模型"))
		}
		op.Model = *model
		pending := slices.ContainsFunc(v.Items, func(o link.Output) bool { return o.Format == "job" })
		if pending {
			muted(c, tr("等待 ComfyUI"))
		}
		valid = valid && op.Model != "" && !pending && !slices.ContainsFunc(v.Plans, func(r link.Launch) bool { return r.State == workflow.Running })
		action = tr(studioTabs[s.mode])
	}
	if m.action(c, action, studioIcon, true, busy || !valid) {
		m.studioSend(h, op)
	}
}

func (m *Model) studioShelf(c *ui.Context, h *host, v *link.StudioView, busy bool) {
	s, t := &h.studio, c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	if len(v.Plans) > 0 {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			assets.Symbol(c, studioIcon).TextColor(t.Accent)
			title(c, tr("创作画布"))
			muted(c, fmt.Sprint(len(v.Plans)))
		})
	}
	for _, plan := range v.Plans {
		if len(plan.ID) != 26 || plan.Steps < 1 || plan.Steps > 2*workflow.MaxIdeas+1 || plan.Done < 0 || plan.Done > plan.Steps {
			continue
		}
		ui.Column(c).Key(plan.ID).Gap(8).Background(t.Background).Radius(10).Padding(10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				name := plan.Title
				if name == "" {
					name = tr("创作画布")
				}
				ui.Text(c, name).FontSize(assets.LabelSize(c, 15)).FontWeight(600).Grow(1).Basis(0).MaxLines(2)
				if plan.Video {
					tag(c, "MP4", t.Accent)
				} else if plan.Image {
					tag(c, "PNG", t.Accent)
				}
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, plan.Created.Local().Format("01-02 15:04")+" · "+plan.ID[:5]).FontSize(12).TextColor(t.TextMuted).Grow(1).Basis(0)
				ui.Text(c, fmt.Sprintf("%d / %d", plan.Done, plan.Steps)).FontFeatures("tnum").FontSize(13).FontWeight(550).TextColor(t.Accent)
			})
			assets.StepTrack(c, plan.Done, plan.Steps, plan.State == workflow.Running && !plan.Nodes[0].Valid(plan.Steps))
			if plan.State == workflow.Running && plan.Done < plan.Steps {
				assets.NodeMeters(c, plan.Nodes, plan.Steps)
			}
			assets.BudgetStatus(c, plan.Budget)
			if plan.CacheHits > 0 && plan.CacheHits <= plan.Done {
				ui.Text(c, fmt.Sprintf("%s · %d / %d", tr("已复用"), plan.CacheHits, plan.Steps)).FontSize(13).TextColor(t.Accent)
			}
			incident := plan.Repair.Incident
			repairable := incident.Valid(plan.Steps) && !plan.Budget.Blocked && (plan.State == workflow.Failed || plan.State == workflow.Uncertain || plan.State == workflow.Paused)
			if repairable {
				planner := v.PlannerName
				if s.launch == plan {
					planner = ""
				}
				var apply func()
				if s.launch != plan {
					apply = func() {
						m.studioSend(h, link.Operation{Mode: "repair-apply", Target: plan.ID, OriginVersion: incident.ID, Node: plan.Repair.Remedy.Kind, AcceptRisk: plan.State == workflow.Uncertain})
					}
				}
				if assets.RepairCard(c, plan.Repair, plan.Steps, plan.State == workflow.Uncertain, true, planner, busy, func() {
					m.studioSend(h, link.Operation{Mode: "repair-review", Target: plan.ID, OriginVersion: incident.ID, Node: v.Planner, Meta: locale.Tag(c.Locale())})
				}, apply) {
					return
				}
			}
			if s.launch == plan {
				assets.CloudNotice(c, plan.Providers, plan.CloudNodes, plan.UploadFrame, plan.UploadEnd)
				label := tr("确认执行")
				if plan.CloudNodes > 0 {
					label = tr("确认云端生成")
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if m.button(c, tr("取消"), false, false) {
						s.launch = link.Launch{}
					}
					ui.Spacer(c)
					if m.action(c, label, studioIcons[3], true, busy) {
						op := link.Operation{Mode: "launch", Target: plan.ID, CloudApproved: plan.CloudNodes > 0}
						if plan.Budget.Blocked {
							op.Mode, op.CloudLimit = "renew-cloud", plan.CloudNodes
						} else if plan.State == workflow.Paused && len(plan.ResumeToken) == 26 {
							op.Mode, op.OriginVersion = "resume-wait", plan.ResumeToken
						} else if repairable {
							op.Mode, op.OriginVersion, op.AcceptRisk = "repair-retry", incident.ID, plan.State == workflow.Uncertain
						}
						m.studioSend(h, op)
					}
				})
				return
			}
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				state := tr("等待")
				color := t.TextMuted
				switch plan.State {
				case workflow.Waiting, "queued":
				case workflow.Running:
					state, color = tr("执行中"), t.Accent
				case workflow.Paused:
					if len(plan.ResumeToken) == 26 {
						state = tr("已停止")
					} else if plan.Budget.Blocked {
						state = tr("请核对任务")
					} else {
						state = tr("请核对任务") + " · Woody"
					}
					color = t.Warning
				default:
					state, color = tr("请核对任务")+" · Woody", t.Warning
				}
				if repairable {
					state = tr("请核对任务")
				}
				ui.Box(c).Size(6, 6).Radius(3).Background(color)
				ui.Text(c, state).Grow(1).Basis(0).FontSize(assets.LabelSize(c, 13)).TextColor(color)
				if plan.State == workflow.Running && len(plan.WaitToken) == 26 && m.action(c, tr("停止等待"), reviewStop, false, busy) {
					m.studioSend(h, link.Operation{Mode: "stop-wait", Target: plan.WaitToken})
				}

				if (repairable || plan.State == workflow.Paused && len(plan.ResumeToken) == 26) && m.action(c, tr("继续执行"), studioIcons[3], false, busy) {
					s.dismiss, s.launch = "", plan
				}
				if plan.Budget.Blocked && plan.State == workflow.Paused && m.action(c, tr("预览"), previewIcon, false, busy) {
					s.dismiss, s.launch = "", plan
				}
				if plan.State == workflow.Waiting && m.action(c, tr("立即执行"), studioIcons[3], false, busy) {
					s.dismiss, s.launch = "", plan
				}
			})
		})
	}
	m.recentCanvasRuns(c, h, v.RecentRuns)
	m.studioOutputs(c, h, v, busy)
}

func (m *Model) studioOutputs(c *ui.Context, h *host, v *link.StudioView, busy bool) {
	s, t := &h.studio, c.Theme()
	tr := func(k string) string { return locale.T(c, k) }
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		title(c, tr("交付物"))
		muted(c, fmt.Sprint(len(v.Items)))
		ui.Spacer(c)
		if v.Active != "" {
			label := tr("执行中")
			if v.Active == "png" || v.Active == "mp4" || v.Active == "resume" {
				label = tr("等待 ComfyUI")
			}
			ui.Text(c, label).FontSize(12).TextColor(t.Accent).SingleLine().Shrink(1)
		}
	})
	if v.Problem != "" {
		ui.Text(c, tr(v.Problem)).FontSize(13).TextColor(t.Danger)
	}
	if s.note != "" && v.Active == "" {
		muted(c, tr(s.note))
	}
	if len(v.Items) == 0 && v.Active == "" {
		muted(c, tr("仅显示此设备创建或收到的文件"))
	}
	for _, item := range v.Items {
		if !item.Valid() && (item.Format != "job" || item.Size != 0 || len(item.ID) != 26) {
			continue
		}
		ui.Column(c).Key(item.ID).Background(t.Background).Radius(10).Padding(6, 10).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				if item.Format == "png" && s.frame == item.ID && s.image != nil {
					ui.Box(c).Size(42, 42).Radius(6).Clip().Children(func() { ui.Image(c, s.image).Fill().Fit(ui.Cover) })
				} else {
					label := strings.ToUpper(item.Format)
					if item.Format == "mp4" {
						for _, run := range v.RecentRuns {
							if run.State != workflow.Finished || run.Trial.Pick == 0 {
								continue
							}
							if j := slices.Index(run.Takes[:], item.ID); j >= 0 {
								label = []string{fmt.Sprintf("A %02d", run.Trial.A), fmt.Sprintf("B %02d", run.Trial.B), tr("合成短片")}[j]
								if j == 0 && run.Trial.Pick == run.Trial.A || j == 1 && run.Trial.Pick == run.Trial.B {
									label += " ✓"
								}
								break
							}
						}
					}
					tag(c, label, t.Accent)
				}
				ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
					ui.Text(c, item.Created.Local().Format("01-02  15:04")).FontSize(13).FontWeight(550)
					if item.Size > 0 {
						muted(c, studioSize(item.Size)+"  ·  "+item.ID[:4])
					}
				})
				if item.Format == "job" {
					if v.Active == "png" || v.Active == "mp4" || v.Active == "resume" {
						if glyph(c, xmark, tr("停止等待"), false, h.busy || h.outstanding != nil) {
							m.studioSend(h, link.Operation{Mode: "pause", Target: item.ID})
						}
					} else if v.Active == "" {
						if glyph(c, reload, tr("继续获取"), false, busy) {
							m.studioSend(h, link.Operation{Mode: "resume", Target: item.ID})
						}
						if glyph(c, xmark, tr("移除 ")+item.Format, false, busy) {
							s.dismiss, s.launch = item.ID, link.Launch{}
						}
					}
				} else if dl := s.transfer; dl != nil && dl.id == item.ID {
					muted(c, fmt.Sprintf("%d%%", dl.percent))
					if glyph(c, xmark, tr("取消"), false, false) {
						s.stopDownload()
					}
				} else {
					if v.MaterialSupport && (item.Format == "png" || item.Format == "mp4" || item.Format == "wav" && v.TrackSupport) && !materialPublished(v, item) && glyph(c, assets.MaterialIcon, tr("收藏并共享"), s.publish == item.ID, busy) {
						s.publish = item.ID
					}
					if item.Format == "md" && glyph(c, editQuestion, tr("重新编辑"), false, s.transfer != nil) {
						m.fetchOutput(h, item, true)
					}
					if item.Format == "png" && glyph(c, studioIcons[3], tr("图生视频"), s.frame == item.ID, s.transfer != nil) {
						if s.frame == item.ID {
							s.selectFrame(item.ID, s.image)
						} else {
							m.fetchOutput(h, item, true)
						}
					}
					if glyph(c, reviewSave, tr("下载"), false, s.transfer != nil) {
						m.fetchOutput(h, item, false)
					}
				}
			})
			if s.publish == item.ID && v.MaterialSupport {
				m.materialConfirm(c, h, item, busy)
			}
			if s.dismiss == item.ID {
				muted(c, tr("只移除记录，不取消主机任务"))
				ui.Row(c).Gap(5).Children(func() {
					if m.button(c, tr("取消"), false, false) {
						s.dismiss = ""
					}
					if m.button(c, tr("确认"), false, busy) {
						m.studioSend(h, link.Operation{Mode: "dismiss", Target: item.ID})
					}
				})
			}
		})
	}
}
