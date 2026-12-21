package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/locale"
	"woody/internal/runner"
	"woody/internal/workflow"
)

// The conversation owns references only. A text reply cannot synthesize
// an attachment, authorize a transfer or read a host path.
type chatMedia struct {
	parent  *mediaInput
	raw     []runner.Media
	dir     *os.Root
	names   []string
	files   []studioContent
	skipped int
}

func (a *chatMedia) accept(raw []runner.Media, skipped int) {
	a.raw, a.skipped = raw, skipped
}

// Run codec work off the UI thread. Keep the root until the originating
// turn commits, so cancellation can remove already written files.
func (a *chatMedia) store(ctx context.Context, m *Model, text string) string {
	if len(a.raw) > 0 {
		m.mu.Lock()
		a.dir, _ = m.outputRoot(true)
		m.mu.Unlock()
	}
	var formats []string
	for _, item := range a.raw {
		if ctx.Err() != nil {
			break
		}
		if a.dir == nil {
			a.skipped++
			continue
		}
		name, data, err := workflow.ImportMedia(a.dir, item.MIME, item.Data)
		if err != nil {
			a.skipped++
			continue
		}
		if a.parent != nil && filepath.Ext(a.parent.name) == ".png" && filepath.Ext(name) == ".png" {
			if workflow.RecordParent(a.dir, name, a.parent.name) != nil {
				a.skipped++
			}
		}
		a.names = append(a.names, name)
		a.files = append(a.files, describeStudio(data))
		formats = append(formats, strings.ToUpper(filepath.Ext(name)[1:]))
	}
	a.raw = nil
	if strings.TrimSpace(text) != "" {
		return text
	}
	if len(formats) > 0 {
		return "ACP · " + strings.Join(formats, " · ")
	}
	if a.skipped > 0 {
		return "ACP · ⚠"
	}
	return ""
}

func (a *chatMedia) publish(m *Model, device *link.Device) string {
	if device != nil && len(a.names) > 0 {
		// Route only to the still-authorized grant that issued the prompt.
		if s := m.studioFor(device); s != nil {
			for i, name := range a.names {
				if s.add(name, a.files[i], "") != nil {
					s.problem = "保存失败，请检查目录权限"
				}
			}
		}
	}
	if a.skipped > 0 {
		a.names = append(a.names, "!")
	}
	files := strings.Join(a.names, " ")
	a.names = nil
	return files
}

func (a *chatMedia) discard() {
	if a.dir != nil {
		for _, name := range a.names {
			_ = workflow.Remove(a.dir, name)
		}
		a.dir.Close()
	}
}

type mediaPreviews struct {
	viewer imageViewer
	active string
	order  []string
	images map[string]ui.ImageSource
}

func (m *Model) thumbnail(name string) (ui.ImageSource, bool) {
	p := &m.previews
	if img, ok := p.images[name]; ok {
		return img, true
	}
	if p.active != "" {
		return nil, false
	}
	p.active = name
	dir, err := m.outputRoot(false)
	go func() {
		var img ui.ImageSource
		if err == nil {
			defer dir.Close()
			if data, e := workflow.Read(dir, name); e == nil {
				if b, e := workflow.Thumbnail(data); e == nil {
					img, _ = ui.DecodeBitmap(b)
				}
			}
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if p.active != name {
			return
		}
		p.active = ""
		if p.images == nil {
			p.images = make(map[string]ui.ImageSource)
		}
		if len(p.order) >= 16 {
			delete(p.images, p.order[0])
			p.order = p.order[1:]
		}
		p.images[name] = img
		p.order = append(p.order, name)
		m.poke()
	}()
	return nil, false
}

// Compatibility with stored image-only turns: suppress the synthetic label
// and its text-only actions only when the exact attachment list backs it.
func mediaPlaceholder(answer, files string) bool {
	if files == "" || len(files) > 256 || !strings.HasPrefix(answer, "ACP · ") {
		return false
	}
	var formats []string
	for _, name := range strings.Fields(files) {
		if name == "!" {
			continue
		}
		if !workflow.MediaName(name) || len(formats) >= 4 {
			return false
		}
		formats = append(formats, strings.ToUpper(filepath.Ext(name)[1:]))
	}
	return len(formats) > 0 && answer == "ACP · "+strings.Join(formats, " · ")
}

func (m *Model) mediaCards(c *ui.Context, p paint, files string) {
	if files == "" || len(files) > 256 {
		return
	}
	tr := func(k string) string { return locale.T(c, k) }
	for i, name := range strings.Fields(files) {
		if name == "!" {
			ui.Text(c, tr("部分媒体未保存，请检查格式、大小和本机存储。外部链接不会自动下载。")).FontSize(12).TextColor(p.amber)
			continue
		}
		if !workflow.MediaName(name) || i >= 4 {
			continue
		}
		ext := filepath.Ext(name)
		busy := m.creative.cancel != nil
		card := ui.Column(c.Key(name)).MaxWidth(440).Radius(12).Clip().Background(p.subtle).Border(1, p.line)
		card.Children(func() {
			if ext == ".png" {
				box := assets.Control(c).Label(tr("预览")).Height(218).Center()
				box.Children(func() {
					if !box.InView() {
						return
					}
					if img, done := m.thumbnail(name); img != nil {
						assets.Enter(c, ui.Image(c, img).Fill().Fit(ui.Contain))
					} else if !done {
						assets.Activity(c, p.brand)
					} else {
						ui.Text(c, tr("无效的媒体文件")).FontSize(12).TextColor(p.ink2)
					}
				})
				if box.Clicked() {
					m.inspectImage(name)
				}
			}
			ui.Row(c).AlignItems(ui.Center).Padding(5, 9).Gap(6).Wrap().Children(func() {
				ui.Text(c, fmt.Sprintf("%02d  /  %s", i+1, strings.ToUpper(ext[1:]))).FontSize(12).FontWeight(600).TextColor(p.ink2)
				ui.Spacer(c)
				if ext == ".png" || ext == ".wav" {
					m.actionButton(c, p, tr("引用素材"), iconClipFile, false, busy, func() { m.attachLibrary(name) })
				}
				if ext == ".png" {
					m.actionButton(c, p, tr("图生视频"), iconPlay, false, busy, func() {
						m.routeCreative("", true)
						m.useOutput(name)
					})
				}
				if glyph(c, p, iconHistory, tr("查看交付物"), tr("媒体库"), false, busy, true) {
					m.openCreative("")
					m.creative.mode = libraryMode
					for j, file := range m.creative.files {
						if file == name {
							m.creative.files[0], m.creative.files[j] = file, m.creative.files[0]
							m.creative.selected = file
							break
						}
					}
				}
				if glyph(c, p, iconSave, tr("另存为"), tr("另存为"), false, busy, true) {
					m.exportOutput(name)
				}
			})
		})
	}
}

// Never project a host filename. Match this device's opaque inbox tickets
// against the same thread window that workView projected.
func (m *Model) messageMedia(device *link.Device, w *link.Workbench) {
	if w.InRoom || w.Studio == nil || len(w.Studio.Items) == 0 {
		return
	}
	s := m.sharing.studios[device]
	if s == nil {
		return
	}
	turns := m.thread().turns
	for i := 1; i < len(w.Messages); i += 2 {
		j := (w.MessageBase + i) / 2
		if j >= len(turns) || w.Messages[i].Pending || w.Messages[i].Mine {
			continue
		}
		var ids []string
		for _, name := range strings.Fields(turns[j].Files) {
			for _, item := range s.items {
				if item.Name == name && workflow.MediaName(name) && item.Output.Valid() {
					ids = append(ids, item.Output.ID)
				}
			}
		}
		w.Messages[i].Media = strings.Join(ids, " ")
	}
}

type imageViewer struct {
	open, loading bool
	name          string
	full          ui.ImageSource
}

func (m *Model) inspectImage(name string) {
	if !workflow.MediaName(name) || filepath.Ext(name) != ".png" {
		return
	}
	v := &m.previews.viewer
	*v = imageViewer{open: true, name: name}
	dir, err := m.outputRoot(false)
	if err != nil {
		return
	}
	v.loading = true
	go func() {
		defer dir.Close()
		var img ui.ImageSource
		if data, e := workflow.Read(dir, name); e == nil {
			if b, e := workflow.Frame(data); e == nil {
				img, _ = ui.DecodeBitmap(b)
			}
		}
		m.mu.Lock()
		if v.open && v.name == name {
			v.full, v.loading = img, false
		}
		m.mu.Unlock()
		m.poke()
	}()
}

func (m *Model) imageDialog(c *ui.Context, p paint) {
	v := &m.previews.viewer
	if !v.open {
		v.full = nil
		return
	}
	w, h := c.Size()
	ui.DialogBase(c, &v.open, func(bg, panel ui.Element) {
		bg.Background(ui.RGBA(8, 16, 22, .55))
		assets.Enter(c, panel).Width(min(1200, w-30)).Height(min(960, h-32)).Radius(14).Clip().Background(p.canvas)
		ui.Row(c).Padding(8, 12).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, locale.T(c, "预览")+"  /  PNG").FontSize(13).FontWeight(600).Grow(1)
			if glyph(c, p, iconSave, locale.T(c, "另存为"), v.name, false, v.full == nil || m.creative.cancel != nil, true) {
				m.exportOutput(v.name)
			}
			if glyph(c, p, iconClose, locale.T(c, "关闭"), "Esc", false, false, true) {
				v.open = false
			}
		})
		ui.Box(c).Grow(1).Center().Background(p.subtle).Children(func() {
			if v.full != nil {
				ui.Image(c, v.full).Fill().Fit(ui.Contain)
			} else if v.loading {
				assets.Activity(c, p.brand)
			} else {
				ui.Text(c, locale.T(c, "无效的媒体文件")).TextColor(p.ink2)
			}
		})
	})
}

// An opaque output ticket is scoped to its issuing grant. A peer can never
// choose a host filename or use another client's output as an attachment.
func (m *Model) grantedInput(device *link.Device, id string) *mediaInput {
	if device == nil || !device.CanReceiveDraft() {
		return nil
	}
	s := m.studioFor(device)
	if s == nil {
		return nil
	}
	entry := s.lookup(id)
	item := entry.Output
	if !item.Valid() || item.Size > 8<<20 || item.Format != "png" && item.Format != "wav" || !workflow.MediaName(entry.Name) || filepath.Ext(entry.Name) != "."+item.Format {
		return nil
	}
	return &mediaInput{name: entry.Name, digest: item.Digest}
}

func hasImage(files string) bool {
	if files == "" || len(files) > 256 {
		return false
	}
	for _, name := range strings.Fields(files) {
		if filepath.Ext(name) == ".png" && workflow.MediaName(name) {
			return true
		}
	}
	return false
}
