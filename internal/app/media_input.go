package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
	"woody/internal/discover"
	"woody/internal/locale"
	"woody/internal/provider"
	"woody/internal/runner"
	"woody/internal/workflow"
)

const mediaRouteError = "请选择支持媒体的 ACP 成员"
const mediaChanged = "接入已变更，请重新选择"
const mediaInvalid = "对话附件无效或超出限制"

// Only the library reference is staged. The picker path, digest and
// recipient binding stay in memory and are never part of conversation text.
type mediaInput struct {
	name, digest, target, problem string
	loading                       bool
}

func mediaRecipient(member, cli, bin string, cfg provider.ConfiguredAgent) string {
	if _, ok := discover.ACP(cli); !ok || member == "" || cfg.Disabled {
		return ""
	}
	route, err := json.Marshal([]any{member, cli, bin, cfg})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(route))
}

func (m *Model) chatBinary(cli string, cfg provider.ConfiguredAgent) string {
	if cfg.CLIPath != "" {
		return cfg.CLIPath
	}
	if a, ok := m.local(cli); ok && a.BinaryPath != "" {
		return a.BinaryPath
	}
	return cli
}

func (m *Model) inputTarget(n *notebook) (string, string) {
	if n != nil {
		if s, ok := m.readSpeaker(n.member); ok {
			return mediaRecipient(s.id, s.cli, s.bin, s.cfg), s.name
		}
		return "", ""
	}
	cfg, cli, err := m.resolvedChat()
	if err != nil || m.thread().mode != askMode {
		return "", ""
	}
	label := cli
	if model := contextModel(cfg, cli); model != "" && model != cli {
		label += " · " + model
	}
	return mediaRecipient(m.selectedID, cli, m.chatBinary(cli, cfg), cfg), label
}

func (a *mediaInput) check(target string) string {
	switch {
	case a == nil:
		return ""
	case a.loading:
		return "检查中…"
	case a.problem != "":
		return a.problem
	case target == "":
		return mediaRouteError
	case a.target != target:
		return mediaChanged
	}
	return ""
}

func (m *Model) inputDestination() (*notebook, **mediaInput) {
	if m.page == pageDM && m.repoPath != "" && !m.inRoom && canCompose(m.sessionState()) {
		return nil, &m.thread().input
	}
	if m.research.current == nil {
		m.newNotebook()
	}
	n := m.research.current
	return n, &n.input
}

func (m *Model) attachLibrary(name string) {
	if !workflow.MediaName(name) || filepath.Ext(name) == ".mp4" {
		return
	}
	n, slot := m.inputDestination()
	if !m.stageMedia(n, slot, name, "") {
		return
	}
	m.creative.open = false
	if n != nil {
		m.page = pageResearch
		n.focus = true
	} else {
		m.focusDraft = true
	}
}

func readPickedMedia(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 8<<20 {
		return nil, workflow.ErrOutput
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, workflow.ErrOutput
	}
	b, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if err != nil || int64(len(b)) != info.Size() {
		return nil, workflow.ErrOutput
	}
	return b, nil
}

func (m *Model) stageMedia(n *notebook, slot **mediaInput, name, path string) bool {
	if *slot != nil && (*slot).loading || n != nil && n.cancel != nil || n == nil && m.waiting != nil {
		return false
	}
	dir, err := m.outputRoot(true)
	if err != nil {
		if n != nil {
			n.problem = "保存失败，请检查目录权限"
		} else {
			m.toolError = "保存失败，请检查目录权限"
		}
		return false
	}
	if n == nil {
		m.thread().mode = askMode
		m.toolError = ""
	} else {
		n.problem = ""
	}
	target, _ := m.inputTarget(n)
	pending := &mediaInput{loading: true}
	old := *slot
	*slot = pending
	go func() {
		defer dir.Close()
		next := &mediaInput{target: target}
		if name == "" && path == "" {
			paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "PNG · JPEG · WebP · WAV", Filters: []mygo.FileFilter{{Name: "PNG · JPEG · WebP · WAV", Extensions: []string{"png", "jpg", "jpeg", "webp", "wav"}}}})
			if e == nil && len(paths) == 0 {
				next = old
			} else if e != nil || len(paths) != 1 {
				next.problem = mediaInvalid
			} else {
				path = paths[0]
			}
		}
		if path != "" {
			data, e := readPickedMedia(path)
			if e == nil {
				name, e = workflow.ImportInput(dir, data)
			}
			if e != nil {
				next.problem = mediaInvalid
			}
		}
		if name != "" {
			_, data, e := workflow.Input(dir, name)
			if e != nil {
				next.problem = mediaInvalid
			} else {
				next.name, next.digest = name, fmt.Sprintf("%x", sha256.Sum256(data))
			}
		}
		m.mu.Lock()
		if *slot == pending {
			*slot = next
		}
		m.mu.Unlock()
		m.poke()
	}()
	return true
}

// Re-open and verify the exact file at submission. Never silently turn a
// failed attachment into a text-only prompt.
func (a *mediaInput) load(ctx context.Context, m *Model) ([]runner.Media, error) {
	if a == nil {
		return nil, nil
	}
	m.mu.Lock()
	dir, err := m.outputRoot(false)
	m.mu.Unlock()
	if err != nil {
		return nil, errors.New(mediaInvalid)
	}
	defer dir.Close()
	mime, data, err := workflow.Input(dir, a.name)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != a.digest {
		return nil, errors.New(mediaInvalid)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return []runner.Media{{MIME: mime, Data: data}}, nil
}

func (m *Model) mediaBar(c *ui.Context, p paint, n *notebook, slot **mediaInput) {
	a := *slot
	if a == nil {
		return
	}
	target, label := m.inputTarget(n)
	problem := a.check(target)
	tr := func(k string) string { return locale.T(c, k) }
	ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 8).Radius(9).Background(p.subtle).Children(func() {
		if a.loading {
			assets.Activity(c, p.brand)
		} else if filepath.Ext(a.name) == ".png" {
			b := assets.Control(c).Size(44, 36).Clip().Radius(5).Center().Label(tr("预览"))
			b.Children(func() {
				if img, _ := m.thumbnail(a.name); img != nil {
					ui.Image(c, img).Fill().Fit(ui.Contain)
				}
			})
			if b.Clicked() {
				m.inspectImage(a.name)
			}
		}
		desc, color := strings.ToUpper(strings.TrimPrefix(filepath.Ext(a.name), "."))+"  →  "+label, p.ink2
		if problem != "" {
			desc, color = tr(problem), p.amber
			if problem == mediaChanged {
				desc += " · " + label
			}
		}
		ui.Text(c, desc).SingleLine().Grow(1).Basis(0).Tooltip(desc).FontSize(12).TextColor(color)
		if problem == mediaChanged {
			m.actionButton(c, p, tr("确认"), iconForward, false, false, func() { a.target = target })
		}
		if glyph(c, p, iconClose, tr("移除引用"), tr("移除引用"), false, false, true) {
			*slot = nil
		}
	})
}

func (m *Model) readMedia(ctx context.Context, input *mediaInput, cli, bin string, cfg provider.ConfiguredAgent, system, prompt string, delta func(string), accept func([]runner.Media, int)) (provider.CallResult, error) {
	if input != nil {
		if _, ok := discover.ACP(cli); !ok {
			return provider.CallResult{}, errors.New(mediaRouteError)
		}
	}
	blocks, err := input.load(ctx, m)
	if err != nil {
		return provider.CallResult{}, err
	}
	return readResponse(ctx, cli, bin, cfg, system, prompt, delta, accept, blocks)
}
