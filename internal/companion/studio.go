package companion

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"woody/internal/app/assets"
	"woody/internal/link"
	"woody/internal/workflow"
)

type mobileStudio struct {
	sound                          assets.SoundSession
	posters                        assets.NodePosters
	album                          assets.MaterialPanel
	publish                        string
	results                        *nodeInspector
	parked                         map[string]*canvasLive
	boardStamp                     uint64
	browser                        boardBrowser
	live                           *canvasLive
	canvas                         canvasSession
	inline                         link.Output
	picture                        ui.ImageSource
	mode                           int
	clear, preview, files          bool
	launch                         link.Launch
	draft, incoming, note, dismiss string
	models                         [2]string
	image                          ui.ImageSource
	frame                          string
	transfer                       *outputTransfer
}

type outputTransfer struct {
	cancel     context.CancelFunc
	id         string
	percent    int
	storyboard bool
}

func (s *mobileStudio) stopDownload() {
	s.inline, s.picture = link.Output{}, nil
	s.album.Pending = false
	s.album.Player.Stop()
	if s.transfer != nil {
		s.transfer.cancel()
		s.transfer = nil
		s.note = ""
	}
}

func (h *host) openStudio(text string) {
	if !fullAccess(h) || h.view.Work.Studio == nil {
		return
	}
	s := &h.studio
	h.panel = "studio"
	s.pauseCanvas()
	s.canvas.open = false
	s.dismiss = ""
	s.clear, s.files, s.launch = false, false, link.Launch{}
	if text != "" {
		s.mode = 0
		s.preview = false
		if s.draft == "" || s.draft == text {
			s.draft, s.incoming = text, ""
		} else {
			s.incoming = text
		}
	}
}

// Give the system back gesture the same one-level behavior as the header.
func (s *mobileStudio) backToEditor() {
	s.stopDownload()
	s.files, s.dismiss, s.launch, s.clear = false, "", link.Launch{}, false
}

func (s *mobileStudio) selectFrame(id string, image ui.ImageSource) {
	s.frame, s.image, s.mode = id, image, 3
	s.files, s.clear, s.dismiss, s.launch = false, false, "", link.Launch{}
}

func (m *Model) studioSend(h *host, op link.Operation) {
	if !fullAccess(h) || h.view.Work.Studio == nil || h.view.Work.Studio.Active != "" && op.Mode != "pause" || h.outstanding != nil || h.view.Receipt == nil || h.busy {
		return
	}
	op.Kind, op.Confirmed = "workflow", true
	h.studio.note, h.studio.dismiss, h.studio.launch = "", "", link.Launch{}
	m.issue(h, op)
}

func (h *host) hasOutput(item link.Output) bool {
	if !fullAccess(h) || h.view.Work.Studio == nil {
		return false
	}
	if l := h.studio.activeLive(); l != nil && h.studio.canvas.open && slices.Contains(l.current.Items, item) {
		return true
	}
	return slices.Contains(h.view.Work.Studio.Items, item) || slices.Contains(h.view.Work.Studio.Materials, item)
}

func (m *Model) fetchOutput(h *host, item link.Output, preview bool) {
	if h == nil {
		return
	}
	viewer := h.studio.results
	album := &h.studio.album
	material := viewer == nil && preview && album.Open && album.Selected == item
	allowed := func() bool {
		if material {
			return fullAccess(h) && h.view.Work.Studio != nil && slices.Contains(h.view.Work.Studio.Materials, item) && album.Open && album.Selected == item
		}
		if viewer != nil {
			return viewer.authorized(h, item)
		}
		return h.studio.results == nil && h.hasOutput(item)
	}
	if !item.Valid() || !allowed() || m.selected != h || h.studio.transfer != nil || m.suspended {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	motion := h.view.Work.Studio != nil && h.view.Work.Studio.MotionPreview
	tr := &outputTransfer{cancel: cancel, id: item.ID, storyboard: (viewer != nil || material) && preview && item.Format == "mp4"}
	h.studio.transfer, h.studio.note = tr, ""
	client := h.client
	inline := h.panel == "" && h.tab == chat
	if inline && h.studio.inline != item {
		h.studio.inline, h.studio.picture = item, nil
	}
	go func() {
		defer cancel()
		progress := func(done int) {
			m.mu.Lock()
			tr.percent = 100 * done / item.Size
			m.mu.Unlock()
			m.refresh()
		}
		valid := func() bool {
			onScreen := !inline && h.panel == "studio" || inline && h.panel == "" && h.tab == chat && h.studio.inline == item
			return !m.suspended && m.selected == h && onScreen && h.studio.transfer == tr && allowed() && ctx.Err() == nil
		}
		var frames assets.Reel
		var picture ui.ImageSource
		var markdown string
		var note string
		err := func() error {
			if tr.storyboard {
				data, err := client.FetchPreview(ctx, item, motion)
				if err != nil {
					return err
				}
				if motion {
					frames, err = assets.DecodeReel(data)
					if err == nil {
						picture = frames[0]
					}
				} else {
					picture, err = ui.DecodeBitmap(data)
				}
				return err
			}
			if preview {
				if item.Format != "png" && item.Format != "md" && !(viewer != nil && item.Format == "ics") {
					return link.ErrConflict
				}
				var buf bytes.Buffer
				if err := client.FetchOutput(ctx, item, &buf, progress); err != nil {
					return err
				}
				if item.Format == "md" || item.Format == "ics" {
					if !utf8.Valid(buf.Bytes()) || bytes.IndexByte(buf.Bytes(), 0) >= 0 {
						return link.ErrConflict
					}
					markdown = buf.String()
					return nil
				}
				data, err := workflow.Frame(buf.Bytes())
				if err != nil {
					return err
				}
				picture, err = ui.DecodeBitmap(data)
				return err
			}
			tmp, err := os.CreateTemp("", "Woody-*."+item.Format)
			if err != nil {
				return err
			}
			defer os.Remove(tmp.Name())
			err = client.FetchOutput(ctx, item, tmp, progress)
			if closed := tmp.Close(); err != nil {
				return err
			} else if closed != nil {
				return closed
			}
			m.mu.Lock()
			ok := valid()
			m.mu.Unlock()
			if !ok {
				return link.ErrAccess
			}
			path, err := mygo.Dialog.SaveCopy(tmp.Name(), fmt.Sprintf("Woody-%s-%s.%s", item.Created.Local().Format("20060102"), item.ID[:6], item.Format))
			if path != "" && err == nil {
				note = "已保存到本机"
			}
			return err
		}()
		m.mu.Lock()
		if h.studio.transfer == tr && material {
			album.Pending = false
			if valid() {
				if err != nil {
					album.Note = "下载或校验失败，请重试"
					if err.Error() == "请检查 FFmpeg 和 FFprobe" {
						album.Note = "请检查 FFmpeg 和 FFprobe"
					}
				} else {
					album.Picture, album.Frames = picture, frames
				}
			}
			h.studio.transfer = nil
		} else if h.studio.transfer == tr && viewer != nil {
			switch {
			case !valid() || errors.Is(err, link.ErrAccess):
				viewer.expire(&h.studio)
			case err != nil && tr.storyboard:
				// The host decoder can be busy or unavailable while the original
				// is still valid. A separate download gets its own authorization.
				viewer.note = "下载或校验失败，请重试"
				if err.Error() == "请检查 FFmpeg 和 FFprobe" {
					viewer.note = "请检查 FFmpeg 和 FFprobe"
				} else if errors.Is(err, link.ErrConflict) {
					h.next = time.Time{}
				}
			case errors.Is(err, link.ErrConflict):
				viewer.expire(&h.studio)
			case err != nil:
				viewer.note = "下载或校验失败，请重试"
			case preview:
				viewer.picture, viewer.text, viewer.frames = picture, markdown, frames
			default:
				viewer.note = note
			}
			h.studio.transfer = nil
		} else if h.studio.transfer == tr {
			if err != nil {
				note = "下载或校验失败，请重试"
			} else if markdown != "" && valid() {
				h.openStudio(markdown)
				h.studio.preview = h.studio.incoming == ""
			} else if picture != nil && valid() {
				if inline {
					h.studio.picture = picture
				} else {
					h.studio.selectFrame(item.ID, picture)
				}
			}
			h.studio.transfer, h.studio.note = nil, note
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

func studioSize(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}
