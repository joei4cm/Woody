package app

import (
	"context"
	"github.com/egoist/mygo"
	"woody/internal/link"
	"woody/internal/workflow"
)

// Resolve the album again before accepting a draft and for each render,
// including after a restart. A canvas may retain a revoked ID for editing,
// but it does not grant the right to open that file.
func (m *Model) audioReady(r workflow.Routine) bool {
	return r.AudioReady(func(id string) bool {
		a := m.materialLibrary()
		return !a.blocked && a.find(id).Output.Format == "wav"
	})
}
func (m *Model) trackContext(ctx context.Context, owner *link.Device) context.Context {
	return workflow.WithAudio(ctx, func(id string) (string, string) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if ctx.Err() != nil || owner != nil && !owner.CanReceiveDraft() {
			return "", ""
		}
		a := m.materialLibrary()
		e := a.find(id)
		if a.blocked || e.Output.Format != "wav" {
			return "", ""
		}
		return e.Name, e.Output.Digest
	})
}

// Import is private. A second, explicit publication is required before the
// new PCM take appears on the shared timeline or a paired device.
func (m *Model) importWAV() {
	if m.creative.cancel != nil {
		return
	}
	dir, err := m.outputRoot(true)
	if err != nil {
		m.creative.problem = "保存失败，请检查目录权限"
		return
	}
	m.startCreative("选择文件", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "PCM WAV", Filters: []mygo.FileFilter{{Name: "PCM WAV", Extensions: []string{"wav"}}}})
		if err != nil || len(paths) > 1 {
			return nil, workflow.ErrOutput
		}
		if ctx.Err() != nil || len(paths) == 0 {
			return nil, nil
		}
		data, err := readPickedMedia(paths[0])
		if err != nil {
			return nil, workflow.ErrOutput
		}
		name, _, err := workflow.ImportMedia(dir, "audio/wav", data)
		if err != nil {
			return nil, err
		}
		return func() {
			m.library.ext, m.library.query = ".wav", ""
			m.resetLibraryPage()
			m.loadOutputs()
			m.creative.selected = name
		}, nil
	})
}
