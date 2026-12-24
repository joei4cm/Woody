package companion

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/workflow"
)

type mobileStudio struct {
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
	cancel  context.CancelFunc
	id      string
	percent int
}

func (s *mobileStudio) stopDownload() {
	s.inline, s.picture = link.Output{}, nil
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
	return slices.Contains(h.view.Work.Studio.Items, item)
}

func (m *Model) fetchOutput(h *host, item link.Output, preview bool) {
	if !item.Valid() || !h.hasOutput(item) || m.selected != h || h.studio.transfer != nil || m.suspended {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	tr := &outputTransfer{cancel: cancel, id: item.ID}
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
			return !m.suspended && m.selected == h && onScreen && h.studio.transfer == tr && h.hasOutput(item) && ctx.Err() == nil
		}
		var picture ui.ImageSource
		var markdown string
		var note string
		err := func() error {
			if preview {
				if item.Format != "png" && item.Format != "md" {
					return link.ErrConflict
				}
				var buf bytes.Buffer
				if err := client.FetchOutput(ctx, item, &buf, progress); err != nil {
					return err
				}
				if item.Format == "md" {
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
		if h.studio.transfer == tr {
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
