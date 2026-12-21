package assets

import (
	"context"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"woody/internal/locale"
	"woody/internal/upgrade"
)

type Updates struct {
	done     chan updateResult
	cancel   context.CancelFunc
	stable   bool
	checked  bool
	download bool
	last     updateResult
}

type updateResult struct {
	release upgrade.Result
	file    string
	err     error
}

// Only the view consumes results. Closing the panel never leaves a goroutine
// waiting for the next frame or starts an installer in the background.
func (u *Updates) start(product string, download bool) {
	if u.done != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan updateResult, 1)
	next, preview := u.last.release, !u.stable
	u.done, u.cancel, u.download = done, cancel, download
	go func() {
		defer cancel()
		var r updateResult
		if download {
			r.release = next
			r.file, r.err = next.Download(ctx)
		} else {
			r.release, r.err = upgrade.Check(ctx, product, runtime.GOOS, runtime.GOARCH, preview)
		}
		done <- r
	}()
}

func (u *Updates) View(c *ui.Context, product string, touch bool, mark func(*ui.Context, float32)) {
	tr := func(key string) string { return locale.T(c, key) }
	t := c.Theme()
	height := float32(30)
	if touch {
		height = 48
	}
	button := func(label string, primary bool) bool {
		bg, ink := t.SurfaceHover, t.Text
		if primary {
			ink = t.Accent
		}
		b := Control(c).Label(label).Height(height).Padding(0, 10).Center().Radius(7).Background(bg)
		b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(550).TextColor(ink) })
		return b.Clicked()
	}
	select {
	case u.last = <-u.done:
		u.done, u.cancel, u.checked = nil, nil, true
	default:
	}
	name, role := "Woody", tr("桌面主机")
	if product == "bullseye" {
		name, role = "Bullseye", tr("远程客户端")
	}
	ui.Column(c).Gap(10).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			mark(c, 36)
			ui.Column(c).Basis(0).Grow(1).Gap(2).Children(func() {
				ui.Text(c, name+"  ·  "+role).FontSize(15).Bold()
				ui.Text(c, upgrade.Current()+"   /   "+runtime.GOOS+" · "+runtime.GOARCH).FontSize(12).TextColor(t.TextMuted)
			})
		})
		if u.done != nil {
			c.After(200 * time.Millisecond)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				Activity(c, t.Accent)
				label := tr("检查更新")
				if u.download {
					label = tr("下载并校验")
				}
				ui.Text(c, label+"…").FontSize(13).Grow(1)
				if button(tr("取消"), false) {
					u.cancel()
					u.cancel, u.done = nil, nil
				}
			})
			return
		}
		ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
			if button(tr("检查更新"), true) {
				u.start(product, false)
				c.After(100 * time.Millisecond)
			}
			mode := tr("含预发布版")
			if u.stable {
				mode = tr("仅正式版")
			}
			if button(mode, false) {
				u.stable = !u.stable
				u.checked, u.last = false, updateResult{}
			}
			if button("GitHub ↗", false) {
				c.OpenURL(upgrade.Page)
			}
		})
		if !u.checked {
			return
		}
		r := u.last
		if r.err != nil {
			msg := tr("检查失败")
			if u.download {
				msg = tr("下载或校验失败，请重试")
			}
			ui.Text(c, msg).FontSize(13).TextColor(t.Danger)
		}
		if r.release.Tag == "" {
			if r.err == nil {
				ui.Text(c, tr("未发现更新")).FontSize(13).TextColor(t.TextMuted)
			}
			return
		}
		ui.Text(c, r.release.Tag).FontSize(15).Bold()
		if r.file != "" {
			ui.Text(c, tr("已校验，请手动安装")).FontSize(13).TextColor(t.Accent)
			ui.Text(c, r.file).FontSize(12).Selectable()
			if button(tr("打开文件夹"), true) {
				path := filepath.ToSlash(filepath.Dir(r.file))
				if !strings.HasPrefix(path, "/") {
					path = "/" + path
				}
				c.OpenURL((&url.URL{Scheme: "file", Path: path}).String())
			}
			return
		}
		a := r.release.Asset
		if a.Name == "" {
			ui.Text(c, tr("此平台需前往发布页查看")).FontSize(13)
			if button("GitHub · "+r.release.Tag+" ↗", true) {
				c.OpenURL(upgrade.Page + "/tag/" + r.release.Tag)
			}
			return
		}
		ui.Text(c, a.Name).FontSize(13).Selectable()
		if runtime.GOOS == "android" {
			ui.Text(c, a.Digest).FontSize(12).Selectable()
			if button(tr("下载")+" APK ↗", true) {
				c.OpenURL(a.URL)
			}
		} else if button(tr("下载并校验"), true) {
			u.start(product, true)
			c.After(100 * time.Millisecond)
		}
	})
}
