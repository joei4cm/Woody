package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"woody/internal/link"
	"woody/internal/workflow"
)

// The album contains explicitly published files only. It does not enumerate
// the host output directory, private device inboxes, or node cache tickets.
const materialIndex = "materials.json"
const materialLimit = 32
const materialBytes = 2 << 20

type materialCollection struct {
	loaded, blocked bool
	entries         []studioEntry
}

func (a *materialCollection) find(id string) studioEntry {
	if a != nil {
		for _, item := range a.entries {
			if item.Output.ID == id {
				return item
			}
		}
	}
	return studioEntry{}
}
func (a *materialCollection) outputs() []link.Output {
	var list []link.Output
	for _, e := range a.entries {
		list = append(list, e.Output)
	}
	return list
}
func validMaterials(entries []studioEntry) bool {
	if len(entries) > materialLimit {
		return false
	}
	seen := map[string]bool{}
	for _, item := range entries {
		o := item.Output
		if !validReferences(item) || !o.Valid() || o.Format != "png" && o.Format != "mp4" && o.Format != "wav" || !workflow.MediaName(item.Name) || filepath.Ext(item.Name) != "."+o.Format || seen[o.ID] || seen[o.Digest] || len(item.Blocks) != (o.Size+link.OutputBlock-1)/link.OutputBlock {
			return false
		}
		seen[o.ID], seen[o.Digest] = true, true
	}
	return true
}
func (m *Model) materialLibrary() *materialCollection {
	a := &m.director.materials
	if a.loaded {
		return a
	}
	a.loaded, a.blocked = true, true
	dir, err := m.directorRoot()
	if err != nil {
		return a
	}
	defer dir.Close()
	st, err := dir.Lstat(materialIndex)
	if errors.Is(err, os.ErrNotExist) {
		a.blocked = false
		return a
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > materialBytes {
		return a
	}
	f, err := dir.Open(materialIndex)
	if err != nil {
		return a
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, materialBytes+1))
	var entries []studioEntry
	if err == nil && len(data) <= materialBytes && json.Unmarshal(data, &entries) == nil && validMaterials(entries) {
		a.entries, a.blocked = entries, false
	}
	return a
}
func (m *Model) commitMaterials(entries []studioEntry) error {
	a := m.materialLibrary()
	if a.blocked || !validMaterials(entries) {
		return changed
	}
	b, err := json.Marshal(entries)
	if err != nil || len(b) > materialBytes {
		return workflow.ErrStore
	}
	dir, err := m.directorRoot()
	if err != nil {
		return workflow.ErrStore
	}
	defer dir.Close()
	tmp := rand.Text() + ".stage"
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return workflow.ErrStore
	}
	defer dir.Remove(tmp)
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if closed := f.Close(); err != nil || closed != nil || dir.Rename(tmp, materialIndex) != nil {
		return workflow.ErrStore
	}
	a.entries = entries
	m.bumpCache()
	return nil
}
func (m *Model) publishMaterial(item studioEntry) error {
	item.Output.ID, item.Output.Created = rand.Text(), time.Now().UTC()
	return m.commitMaterials(slices.Insert(slices.Clone(m.materialLibrary().entries), 0, item))
}
func (m *Model) unpublishMaterial(id string) error {
	a := m.materialLibrary()
	i := slices.IndexFunc(a.entries, func(item studioEntry) bool { return item.Output.ID == id })
	if i < 0 {
		return changed
	}
	return m.commitMaterials(slices.Delete(slices.Clone(a.entries), i, i+1))
}
func (m *Model) forgetMaterial(name string) {
	a := m.materialLibrary()
	entries := slices.DeleteFunc(slices.Clone(a.entries), func(item studioEntry) bool { return item.Name == name })
	if len(entries) != len(a.entries) && m.commitMaterials(entries) != nil {
		// Never continue to serve removed handles even when the disk is full.
		a.entries, a.blocked = entries, true
		m.creative.problem = "保存失败，请检查目录权限"
	}
}

func materialEntry(name string, data []byte) studioEntry {
	c := describeStudio(data)
	return studioEntry{Output: link.Output{Digest: c.Digest, Size: c.Size, Format: strings.TrimPrefix(filepath.Ext(name), ".")}, Name: name, Blocks: c.blocks}
}

func (m *Model) approveMaterial(name, digest string) {
	if m.creative.cancel != nil || !workflow.MediaName(name) {
		return
	}
	root, err := m.outputRoot(false)
	if err != nil {
		m.creative.problem = "缺少文件"
		return
	}
	m.startCreative("收藏并共享", func(ctx context.Context) (func(), error) {
		defer root.Close()
		data, err := workflow.Read(root, name)
		if err != nil {
			return nil, err
		}
		item := materialEntry(name, data)
		if digest != "" && item.Output.Digest != digest {
			return nil, workflow.ErrOutput
		}
		return func() {
			if ctx.Err() == nil {
				if m.publishMaterial(item) != nil {
					m.creative.problem = "保存失败，请检查目录权限"
				} else {
					m.creative.status = "已共享文件"
				}
			}
		}, nil
	})
}

func (m *Model) deviceMaterial(d *link.Device, s *deviceStudio, op link.Operation) error {
	if s == nil || !d.CanReceiveDraft() || !op.Confirmed || op.Target == "" || m.materialLibrary().blocked {
		return changed
	}
	switch op.Mode {
	case "material-card", "material-unpin-card":
		if op.Reference != nil && op.Target == op.Reference.ID {
			return m.editReference(*op.Reference, op.Mode == "material-unpin-card")
		}
	case "material-share":
		// Inbox authorization is stronger than permission to preview a node.
		for _, item := range s.items {
			if item.Output.ID == op.Target {
				return m.publishMaterial(item)
			}
		}
	case "material-remove":
		return m.unpublishMaterial(op.Target)
	case "material-frame":
		return m.captureMaterial(d, s, op.Target, op.MaterialFrame)
	}
	return changed
}

func (m *Model) captureMaterial(dev *link.Device, grant *deviceStudio, id string, index int) error {
	a := m.materialLibrary()
	item := a.find(id)
	if item.Output.Format != "mp4" || index < 0 || index >= 30 || len(a.entries) >= materialLimit || m.creative.cancel != nil {
		return changed
	}
	dir, err := m.outputRoot(false)
	if err != nil {
		return changed
	}
	if grant != nil {
		grant.active, grant.problem = "material-frame", ""
	}
	m.startCreative("提取当前帧", func(ctx context.Context) (func(), error) {
		defer dir.Close()
		data, err := workflow.SampleFrame(ctx, dir, workflow.Step{Output: item.Name, Digest: item.Output.Digest}, index)
		var frame studioEntry
		if err == nil {
			var ref workflow.Reference
			ref, err = workflow.ImportReference(dir, data)
			if err == nil {
				raw, e := ref.Read(dir)
				err = e
				frame = materialEntry(ref.Name, raw)
			}
		}
		return func() {
			if grant != nil {
				grant.active = ""
			}
			valid := ctx.Err() == nil && a.find(id).Output == item.Output && (grant == nil || dev.CanReceiveDraft() && m.sharing.studios[dev] == grant)
			if err != nil || !valid || m.publishMaterial(frame) != nil {
				if frame.Name != "" {
					if root, e := m.outputRoot(false); e == nil {
						workflow.Remove(root, frame.Name)
						root.Close()
					}
				}
				if valid {
					note := "请检查 FFmpeg 和 FFprobe"
					if err == nil {
						note = "保存失败，请检查目录权限"
					}
					if grant != nil {
						grant.problem = note
					} else {
						m.creative.problem = note
					}
				}
				return
			}
			m.loadOutputs()
		}, nil
	})
	return nil
}
