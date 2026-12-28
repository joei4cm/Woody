package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/locale"
	"woody/internal/workflow"
)

type libraryState struct {
	publish    string
	query, ext string
	versions   []string
	index      int
}

// Keep the order from Recent, including a delivery promoted from chat.
// Search both the stored filename and the date and time shown in the row.
func (l *libraryState) matches(files []string) []string {
	query := strings.ToLower(strings.TrimSpace(l.query))
	if query == "" && l.ext == "" {
		return files
	}
	var matches []string
	for _, name := range files {
		if l.ext != "" && filepath.Ext(name) != l.ext {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(name), query) &&
			!strings.Contains(strings.ToLower(libraryLabel(name)), query) {
			continue
		}
		matches = append(matches, name)
	}
	return matches
}

func libraryLabel(name string) string {
	if len(name) < 26 || !strings.HasPrefix(name, "Woody-") {
		return name
	}
	return name[6:10] + "-" + name[10:12] + "-" + name[12:14] + " " +
		name[15:17] + ":" + name[17:19] + ":" + name[19:21] + "  ·  " + name[22:26]
}

func (m *Model) resetLibraryPage() {
	m.library.versions = nil
	m.library.index = 0
	m.creative.limit = 16
	m.creative.deleting, m.creative.sending = "", ""
}

func (m *Model) libraryFilters(c *ui.Context, p paint) {
	l := &m.library
	w, _ := c.Size()
	search := func() {
		label := locale.T(c, "搜索文件名或日期")
		if singleInput(c, &l.query, m.currentDensity(), p).Label(label).Placeholder(label).Grow(1).Changed() {
			m.resetLibraryPage()
		}
		if l.query != "" || l.ext != "" {
			clear := locale.T(c, "清除筛选")
			if glyph(c, p, iconClose, clear, clear, false, false, true) {
				l.query, l.ext = "", ""
				m.resetLibraryPage()
			}
		}
	}
	ui.Row(c).Gap(4).AlignItems(ui.Center).Wrap().Children(func() {
		for _, ext := range []string{"", ".png", ".wav", ".mp4"} {
			label := strings.ToUpper(strings.TrimPrefix(ext, "."))
			if ext == "" {
				label = locale.T(c, "全部")
			}
			b := assets.Control(c).Label(label).Height(30).Radius(7).Padding(0, 10).Center()
			fg := assets.Selection(c, b, b, l.ext == ext)
			b.Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(550).TextColor(fg)
			})
			if b.Clicked() && l.ext != ext {
				l.ext = ext
				m.resetLibraryPage()
			}
		}
		if w >= 640 {
			ui.Box(c).Width(8)
			search()
		}
	})
	if w < 640 {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(search)
	}
}

func (m *Model) libraryThumbnail(c *ui.Context, p paint, name string, w, h float32) {
	label := locale.T(c, "预览")
	box := assets.Control(c).Size(w, h).Center().Radius(6).Background(p.subtle).Clip().Label(label).Tooltip(name)
	box.Children(func() {
		if !box.InView() {
			return
		}
		if img, done := m.thumbnail(name); img != nil {
			ui.Image(c, img).Fill().Fit(ui.Contain)
		} else if !done {
			assets.Activity(c, p.brand)
		} else {
			assets.Symbol(c, iconPalette).TextColor(p.ink3)
		}
	})
	if box.Clicked() {
		m.inspectImage(name)
	}
}

func (l *libraryState) showing(name string) bool {
	return len(l.versions) > 0 && l.versions[len(l.versions)-1] == name
}

func (m *Model) toggleVersions(name string) {
	l := &m.library
	if l.showing(name) {
		l.versions = nil
		return
	}
	if m.creative.cancel != nil {
		return
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		m.creative.problem = "无效的媒体文件"
		return
	}
	l.versions = nil
	m.creative.deleting, m.creative.sending = "", ""
	m.startCreative("历史记录", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		names, err := workflow.Versions(dir, name)
		if err != nil || len(names) == 0 || names[len(names)-1] != name {
			return nil, workflow.ErrOutput
		}
		return func() {
			if ctx.Err() == nil && m.creative.open {
				l.versions, l.index = names, len(names)-1
			}
		}, nil
	})
}

func (m *Model) libraryVersions(c *ui.Context, p paint) {
	l := &m.library
	tr := func(k string) string { return locale.T(c, k) }
	busy := m.creative.cancel != nil
	ui.Column(c).Padding(10).Gap(8).Radius(10).Border(1, p.line).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if glyph(c, p, iconBack, tr("上一页"), tr("上一页"), false, l.index == 0, true) {
				l.index--
			}
			ui.Text(c, fmt.Sprintf("%s  %d / %d", tr("版本"), l.index+1, len(l.versions))).FontSize(13).FontWeight(550)
			if glyph(c, p, iconForward, tr("下一页"), tr("下一页"), false, l.index+1 == len(l.versions), true) {
				l.index++
			}
			ui.Spacer(c)
			if glyph(c, p, iconClose, tr("关闭"), tr("关闭"), false, false, true) {
				l.versions = nil
			}
		})
		if len(l.versions) == 0 {
			return
		}
		name := l.versions[l.index]
		ui.Row(c.Key(name)).AlignItems(ui.Center).Gap(12).Wrap().Children(func() {
			m.libraryThumbnail(c, p, name, 156, 104)
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, libraryLabel(name)).FontSize(13).TextColor(p.ink2).Tooltip(name)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					m.actionButton(c, p, tr("引用素材"), iconClipFile, true, busy, func() { m.attachLibrary(name) })
					if glyph(c, p, iconSave, tr("另存为"), name, false, busy, true) {
						m.exportOutput(name)
					}
				})
			})
		})
	})
}

func (m *Model) libraryTile(c *ui.Context, p paint, name string, width float32, canShare bool) {
	d := &m.creative
	tile := ui.Column(c).Key(name).Width(width).Padding(9).Gap(8).Radius(12).Border(1, p.line).Background(p.canvas)
	if name == d.selected || m.library.showing(name) || name == d.sending || name == d.deleting {
		tile.Border(1, p.brand).Background(p.active)
	} else if tile.Hovered() || tile.FocusWithin() {
		tile.Background(p.hover)
	}
	tile.Children(func() {
		ext := filepath.Ext(name)
		h := min(204, (width-20)*9/16)
		if ext == ".png" {
			m.libraryThumbnail(c, p, name, width-20, h)
		} else {
			ui.Box(c).Height(h).Center().Radius(6).Background(p.subtle).Children(func() {
				icon := iconComposeNote
				switch ext {
				case ".wav":
					icon = iconClipFile
				case ".mp4":
					icon = iconPlay
				case ".ics":
					icon = iconPlan
				case ".job":
					icon = iconRetry
				}
				assets.Heading(c, icon).TextColor(p.brand)
			})
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			pill(c, strings.ToUpper(ext[1:]), p.brand, p.active, p.line)
			ui.Text(c, libraryLabel(name)).FontSize(12).TextColor(p.ink2).SingleLine().Grow(1).Basis(0).Tooltip(name).Selectable()
		})
		ui.Row(c).Gap(5).Wrap().AlignItems(ui.Center).Children(func() {
			m.deliveryActions(c, p, name, canShare)
		})
	})
}
