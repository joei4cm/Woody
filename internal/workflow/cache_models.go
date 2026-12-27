package workflow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ComfyUI lists filenames separately from the metadata in its model manager.
// A missing or ambiguous identity disables reuse for the affected branch.
type modelFile struct {
	Name              string
	Size              int64
	PathIndex         int
	Created, Modified float64
}

type modelVersions struct {
	engine  Media
	folders map[string]map[string]string
}

func (v *modelVersions) catalog(ctx context.Context, folder string) map[string]string {
	if files, ok := v.folders[folder]; ok {
		return files
	}
	if v.folders == nil {
		v.folders = make(map[string]map[string]string)
	}
	v.folders[folder] = nil
	e, ok := v.engine.(Engine)
	if !ok {
		if p, yes := v.engine.(*Engine); yes && p != nil {
			e, ok = *p, true
		}
	}
	if !ok || e.client == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for _, prefix := range []string{"/api/experiment/models/", "/experiment/models/"} {
		data, err := e.request(ctx, prefix+folder, "", nil, 4<<20)
		var list []modelFile
		if err != nil || json.Unmarshal(data, &list) != nil {
			continue
		}
		files := make(map[string]string)
		for _, f := range list {
			name := strings.ReplaceAll(f.Name, "\\", "/")
			_, duplicate := files[name]
			if duplicate || f.Modified <= 0 || f.Size <= 0 || f.PathIndex < 0 {
				files[name] = ""
				continue
			}
			stamp, _ := json.Marshal(f)
			files[name] = digest(stamp)
		}
		v.folders[folder] = files
		return files
	}
	return nil
}

func (v *modelVersions) lookup(ctx context.Context, folder, name string) string {
	if !validModel(name) {
		return ""
	}
	name = strings.ReplaceAll(name, "\\", "/")
	if files := v.catalog(ctx, folder); files != nil {
		return files[name]
	}
	// Older hosts may explicitly identify the matching local models root.
	// Never accept a filesystem location from an HTTP response or canvas.
	base := os.Getenv("WOODY_COMFY_MODELS")
	if !filepath.IsAbs(base) {
		return ""
	}
	dir, err := os.OpenRoot(base)
	if err != nil {
		return ""
	}
	defer dir.Close()
	path := filepath.Join(folder, filepath.FromSlash(name))
	st, err := dir.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 {
		return ""
	}
	stamp, _ := json.Marshal([]any{base, path, st.Size(), st.ModTime().UnixNano()})
	return digest(stamp)
}

func (v *modelVersions) revision(ctx context.Context, r Routine, i int) string {
	s := r.Steps[i]
	parts := []string{"woody-render-v1"}
	add := func(folder, name string) {
		if IsCloud(name) {
			parts = append(parts, "woody-cloud-v1", name)
			return
		}
		parts = append(parts, v.lookup(ctx, folder, name))
	}
	switch s.Tool {
	case "shot":
		add("checkpoints", r.Image)
		if s.Sampling.LoRA != "" {
			add("loras", s.Sampling.LoRA)
		}
		if s.Sampling.Control != "" {
			add("controlnet", s.Sampling.Control)
		}
	case "video":
		if profile := VideoProfile(s.Model); profile.Wan {
			add("diffusion_models", s.Model)
			add("text_encoders", wanText)
			add("vae", wanVAE)
			if !profile.TextOnly {
				add("clip_vision", wanVision)
			}
		} else {
			add("checkpoints", s.Model)
		}
	case "md", "join":
	default:
		return ""
	}
	for _, j := range s.Inputs {
		parts = append(parts, r.Steps[j].CacheRevision)
	}
	for _, part := range parts {
		if part == "" {
			return ""
		}
	}
	return digest([]byte(strings.Join(parts, "/")))
}
