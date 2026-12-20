package app

import (
	"strings"

	"woody/internal/app/assets"
)

type fileDiff struct {
	pairs          []assets.Pair
	rows           []assets.PatchLine
	start          int
	lines          []string
	added, removed int
}

// The baseline emits diff -u label pairs for text and a git header for
// symlinks. Index them once per view so the file tabs, rows and delivery
// summary agree. A label pair starts a text section only before a hunk.
func splitDiff(diff string) map[string]*fileDiff {
	files := make(map[string]*fileDiff)
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	var cur *fileDiff
	inHunk := false
	for i, line := range lines {
		name := ""
		switch {
		case strings.HasPrefix(line, "diff --git a/"):
			rest := strings.TrimPrefix(line, "diff --git a/")
			if len(rest) > 3 {
				n := (len(rest) - 3) / 2
				if rest[n:] == " b/"+rest[:n] {
					name = rest[:n]
				}
			}
		case strings.HasPrefix(line, "--- a/") && i+2 < len(lines) && strings.HasPrefix(lines[i+2], "@@ "):
			path := strings.TrimPrefix(line, "--- a/")
			if lines[i+1] == "+++ b/"+path {
				name = path
			}
		case strings.HasPrefix(line, "Binary files a/"):
			rest := strings.TrimPrefix(line, "Binary files a/")
			if path, _, ok := strings.Cut(rest, " and b/"); ok {
				name = path
			}
		}
		if name != "" {
			cur = files[name]
			if cur == nil {
				cur = &fileDiff{start: i + 1}
				files[name] = cur
			}
			inHunk = false
		}
		if cur == nil {
			continue
		}
		cur.lines = append(cur.lines, line)
		if strings.HasPrefix(line, "@@ ") {
			inHunk = true
		}
		if inHunk && line != "" {
			switch line[0] {
			case '+':
				cur.added++
			case '-':
				cur.removed++
			}
		}
	}
	return files
}
