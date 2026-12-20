package baseline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Only prune complete ignored build directories. Never infer authority to
// discard untracked source files from a basename or from .gitignore alone.
type exclusions map[string]bool

func generated(root string) exclusions {
	if _, err := os.Lstat(filepath.Join(root, ".git")); err != nil {
		return nil
	}
	if _, err := os.Lstat(filepath.Join(root, ".gitignore")); err != nil {
		return nil
	}
	listing := func(args ...string) ([]string, error) {
		cmd := exec.Command("git", append([]string{"-c", "core.fsmonitor=false", "ls-files", "-z"}, args...)...)
		cmd.Dir = root
		data, err := cmd.Output()
		return strings.Split(string(data), "\x00"), err
	}
	ignored, err := listing("--others", "--ignored", "--directory", "--exclude-standard")
	if err != nil {
		return nil
	}
	skip := exclusions{}
	for _, s := range ignored {
		if !strings.HasSuffix(s, "/") {
			continue
		}
		path := strings.TrimSuffix(s, "/")
		switch filepath.Base(path) {
		case "dist", "node_modules", "target", ".next", ".gradle", ".venv", "__pycache__", "build", ".cache", "out", "coverage":
			skip[path] = true
		}
	}
	if len(skip) == 0 {
		return nil
	}
	tracked, err := listing("--cached")
	if err != nil {
		return nil
	}
	for _, s := range tracked {
		for i, c := range s {
			if c == '/' {
				delete(skip, s[:i])
			}
		}
	}
	return skip
}
func (x exclusions) contains(name string) bool {
	if len(x) == 0 {
		return false
	}
	for i, c := range name {
		if c == '/' && x[name[:i]] {
			return true
		}
	}
	return x[name]
}

// Sampler is per watcher. Metadata reuse is only for intermediate observations.
// Fingerprints, publication, stop and restore always re-read the actual bytes.
type Sampler struct {
	root     string
	skip     exclusions
	previous map[string]sample
}
type sample struct {
	info os.FileInfo
	file File
}

func NewSampler(root string) *Sampler { return &Sampler{root: root, skip: generated(root)} }
func (s *Sampler) Observe(fp *Footprint) {
	fp.sampleMu.Lock()
	defer fp.sampleMu.Unlock()
	cur, err := captureTree(s.root, s.skip, s)
	if err == nil {
		fp.Observe(cur)
	}
}
