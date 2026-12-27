package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

type gpuQueue struct {
	picture                           ui.ImageSource
	job                               string
	enlarged                          bool
	current, total                    int
	stats                             workflow.GPUStats
	opened, checking, loaded, offline bool
}

func (q *gpuQueue) clearProgress() { q.picture, q.current, q.total, q.job = nil, 0, 0, "" }
func gpuRoutine(r workflow.Routine) bool {
	for _, n := range r.Steps {
		if n.Tool == "shot" && !workflow.IsCloud(r.Image) || n.Tool == "video" && !workflow.IsCloud(n.Model) {
			return true
		}
	}
	return false
}
func (m *Model) updateGPU(id string, p workflow.Progress) {
	var img ui.ImageSource
	if len(p.Preview) > 0 {
		img, _ = ui.DecodeBitmap(p.Preview)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d := &m.director
	i := d.index(id)
	if d.active != id || i < 0 || m.resident.shuttingDown {
		return
	}
	r := d.Tasks[i]
	if !slices.ContainsFunc(r.Steps, func(s workflow.Step) bool {
		return s.Pending != nil && s.Pending.ID == p.ID && !workflow.IsCloud(s.Model) && (s.Tool != "shot" || !workflow.IsCloud(r.Image))
	}) {
		return
	}
	q := &d.gpu
	if q.job != p.ID {
		q.clearProgress()
		q.job = p.ID
	}
	if img != nil {
		q.picture = img
	}
	q.current, q.total = p.Value, p.Total
	if m.creative.open && m.creative.mode == directorMode {
		m.poke()
	}
}
func (m *Model) refreshGPU() {
	q := &m.director.gpu
	if q.checking {
		return
	}
	q.checking = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		stats, err := workflow.Local().Stats(ctx)
		m.mu.Lock()
		q.checking, q.offline, q.loaded, q.stats = false, err != nil, true, stats
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) holdGPU() {
	d := &m.director
	d.GPUHold = !d.GPUHold
	if !m.saveDirector() {
		d.GPUHold = !d.GPUHold
		return
	}
	m.wakeDirector()
}
func (d *personalDirector) queuedGPU() []workflow.Routine {
	var waiting []workflow.Routine
	for _, r := range d.Tasks {
		if r.State == workflow.Waiting && !r.Due.IsZero() && gpuRoutine(r) {
			waiting = append(waiting, r)
		}
	}
	now := time.Now()
	slices.SortStableFunc(waiting, func(a, b workflow.Routine) int {
		if a.ID != b.ID {
			if a.ID == d.NextGPU && !a.Due.After(now) {
				return -1
			}
			if b.ID == d.NextGPU && !b.Due.After(now) {
				return 1
			}
		}
		return a.Due.Compare(b.Due)
	})
	return waiting
}
func (m *Model) queueBar(c *ui.Context, p paint) bool {
	d := &m.director
	q := &d.gpu
	tr := func(k string) string { return locale.T(c, k) }
	count := 0
	active := false
	for _, r := range d.Tasks {
		if !gpuRoutine(r) {
			continue
		}
		if r.ID == d.active {
			active = true
		}
		if r.State == workflow.Waiting && !r.Due.IsZero() {
			count++
		}
	}
	if !active && !d.GPUHold && !q.opened && count == 0 {
		return false
	}
	ui.Column(c).Radius(9).Padding(5, 10).Gap(6).Background(p.subtle).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			if active {
				assets.Activity(c, p.brand)
			}
			label := fmt.Sprintf("%s  ·  %d", tr("GPU 队列"), count)
			m.actionButton(c, p, label, iconDown, false, false, func() {
				q.opened = !q.opened
				if q.opened {
					m.refreshGPU()
				}
			})
			if q.picture != nil {
				m.actionButton(c, p, tr("预览"), iconExpand, q.enlarged, false, func() { q.enlarged = !q.enlarged })
			}
			if q.total > 0 {
				ui.Text(c, fmt.Sprintf("%d / %d", q.current, q.total)).FontSize(12).TextColor(p.brand)
			} else if active {
				ui.Text(c, tr("执行中")).FontSize(12).TextColor(p.brand)
			}
			ui.Spacer(c)
			if d.GPUHold {
				ui.Text(c, tr("队列已暂停")).FontSize(12).TextColor(p.amber)
				m.actionButton(c, p, tr("继续执行"), iconPlay, false, false, m.holdGPU)
			} else {
				m.actionButton(c, p, tr("暂停派发"), iconStop, false, false, m.holdGPU)
			}
		})
		if q.total > 0 {
			assets.StepTrack(c, q.current, q.total, true)
		}
		if q.opened {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				if q.checking {
					assets.Activity(c, p.brand)
				} else if q.offline {
					ui.Text(c, tr("无法连接本机 ComfyUI")).FontSize(12).TextColor(p.red)
				} else if q.loaded {
					a := q.stats
					txt := fmt.Sprintf("ComfyUI  ·  %s %d  /  %s %d", tr("正在执行"), a.Running, tr("等待"), a.Waiting)
					if a.Total > 0 {
						txt += fmt.Sprintf("    VRAM  %.1f / %.1f GiB", float64(a.Total-a.Free)/(1<<30), float64(a.Total)/(1<<30))
					}
					ui.Text(c, txt).FontSize(12).TextColor(p.ink2)
				}
				if glyph(c, p, iconRetry, tr("刷新"), tr("刷新"), false, q.checking, true) {
					m.refreshGPU()
				}
			})
			for _, r := range d.queuedGPU() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Text(c, r.Due.Local().Format("15:04")).FontSize(12).TextColor(p.ink2)
					ui.Text(c, r.Steps[0].Text).FontSize(13).Grow(1).Basis(0).SingleLine()
					if glyph(c, p, iconStepUp, tr("优先执行"), tr("优先执行"), r.ID == d.NextGPU, r.Due.After(time.Now()), true) {
						m.changeRoutine(r.ID, "promote")
					}
					if glyph(c, p, iconStop, tr("停止"), tr("停止"), false, false, true) {
						m.changeRoutine(r.ID, "pause")
					}
				})
			}
			if q.picture != nil && d.nodeCount() > 0 && !q.enlarged {
				framePanel(c, p, q.picture, 218)
			}
		}
	})
	return true
}
