package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/workflow"
)

func (m *Model) viewMaterial(o link.Output) {
	a := m.materialLibrary()
	item := a.find(o.ID)
	p := &m.director.album
	if item.Output != o || !o.Valid() {
		return
	}
	p.Select(o)
	if o.Format == "wav" {
		return
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		p.Note = "缺少文件"
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Second)
	if m.director.albumStop != nil {
		m.director.albumStop()
	}
	m.director.albumStop = cancel
	p.Pending = true
	go func() {
		defer cancel()
		defer dir.Close()
		var img ui.ImageSource
		var frames assets.Reel
		var data []byte
		var err error
		step := workflow.Step{Output: item.Name, Digest: o.Digest}
		if o.Format == "mp4" {
			data, err = workflow.MotionPreview(ctx, dir, step)
			if err == nil {
				frames, err = assets.DecodeReel(data)
				if err == nil {
					img = frames[0]
				}
			}
		} else {
			data, err = workflow.Preview(ctx, dir, step)
			if err == nil {
				img, err = ui.DecodeBitmap(data)
			}
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if ctx.Err() == context.Canceled || p.Selected != o || a.find(o.ID).Output != o {
			return
		}
		p.Pending = false
		if err != nil {
			p.Note = "无效的媒体文件"
			if err == workflow.ErrEditor {
				p.Note = "请检查 FFmpeg 和 FFprobe"
			}
		} else {
			p.Frames, p.Picture = frames, img
		}
		m.poke()
	}()
}
func (m *Model) useMaterial(o link.Output) {
	d := &m.director
	item := m.materialLibrary().find(o.ID)
	ref := workflow.Reference{Name: item.Name, Digest: o.Digest}
	if item.Output != o || !ref.Valid() || d.album.Picture == nil || d.album.Selected != o || workflow.IsCloud(m.canvasModel()) || d.planning {
		return
	}
	if d.draft || d.selected >= len(d.proposal.Steps) || d.proposal.Steps[d.selected].Tool != "shot" {
		if len(d.proposal.Steps) >= firstClip {
			d.album.Note = "请检查工作流"
			return
		}
		d.addNode("shot", m.canvasSeedText())
	}
	f := &d.sample[d.selected]
	if f.reference != ref {
		f.Mask, f.Denoise, f.undo, f.redo = "", 0, nil, nil
	}
	f.reference, f.refPreview, f.loading = ref, d.album.Picture, nil
	d.paintMask, d.reveal, d.shelf.Open = true, true, false
	d.album = assets.MaterialPanel{}
}
func (m *Model) materialPanel(c *ui.Context) {
	d := &m.director
	a := m.materialLibrary()
	d.album.Panel(c, a.outputs(), assets.MaterialActions{
		Busy: m.creative.cancel != nil, Cloud: workflow.IsCloud(m.canvasModel()),
		Close: func() { d.shelf.Open = false; d.album = assets.MaterialPanel{} },
		Load:  m.viewMaterial, Use: m.useMaterial,
		Save: func(o link.Output) { m.exportOutput(a.find(o.ID).Name) },
		Remove: func(o link.Output) {
			if m.unpublishMaterial(o.ID) != nil {
				d.album.Note = "保存失败，请检查目录权限"
			}
		},
		Extract: func(o link.Output, index int) {
			if m.captureMaterial(nil, nil, o.ID, index) != nil {
				d.album.Note = "请检查工作流"
			}
		},
	})
}
func (m *Model) offerMaterial(c *ui.Context, p paint, name, digest string) {
	l := &m.library
	a := m.materialLibrary()
	if a.blocked {
		return
	}
	for _, e := range a.entries {
		if e.Name == name || e.Output.Digest == digest {
			m.actionButton(c, p, locale.T(c, "共享素材"), assets.MaterialIcon, true, false, func() {
				m.director.closeNodeResults()
				m.creative.mode = directorMode
				m.director.shelf.Open = true
				m.viewMaterial(e.Output)
			})
			return
		}
	}
	m.actionButton(c, p, locale.T(c, "收藏并共享"), assets.MaterialIcon, l.publish == name, m.creative.cancel != nil, func() { l.publish = name })
	if l.publish == name {
		m.confirmMaterial(c, p, name, digest)
	}
}
func (m *Model) confirmMaterial(c *ui.Context, p paint, name, digest string) {
	l := &m.library
	assets.Enter(c, ui.Column(c)).Gap(5).Background(p.subtle).Padding(8).Radius(9).Children(func() {
		full := len(m.materialLibrary().entries) >= materialLimit
		notice := "共享给所有完整权限设备，包括以后配对的设备。"
		if full {
			notice = "共享素材已满"
		}
		ui.Text(c, locale.T(c, notice)).FontSize(13).TextColor(p.ink2)
		ui.Row(c).Gap(5).Wrap().Children(func() {
			m.actionButton(c, p, locale.T(c, "取消"), nil, false, false, func() { l.publish = "" })
			m.actionButton(c, p, locale.T(c, "确认"), iconCheck, true, full || m.creative.cancel != nil, func() { l.publish = ""; m.approveMaterial(name, digest) })
		})
	})
}
