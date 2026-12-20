package app

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"woody/internal/app/assets"
	"woody/internal/link"
)

// Test output is untrusted. Resolve positions only against already visible
// paths. Never open a path or interpret a command from a diagnostic.
type sourceSpot struct {
	file string
	line int
}

var (
	ansiSequence   = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	traceLocation  = regexp.MustCompile(`(?:^|[ \t(])((?:[A-Za-z]:)?[^\s:"'()]+\.[A-Za-z0-9_+-]+)(?::|\()([0-9]{1,8})(?:[,: )]|$)`)
	pythonLocation = regexp.MustCompile(`File "([^"]+)", line ([0-9]{1,8})\b`)
)

func testSpots(output, repo string, files []string) []sourceSpot {
	if output == "" || len(files) == 0 {
		return nil
	}
	// Resolve short Go test paths only if unique among these files.
	names := make(map[string]string, len(files))
	for _, name := range files {
		names[name] = name
	}
	for _, name := range files {
		if names[name] != name {
			continue
		}
		base := path.Base(name)
		if base == name {
			continue
		}
		if existing, ok := names[base]; ok && existing != name {
			names[base] = ""
		} else {
			names[base] = name
		}
	}
	repo = strings.TrimSuffix(strings.ReplaceAll(repo, "\\", "/"), "/")
	var hits []sourceSpot
	for row := range strings.SplitSeq(ansiSequence.ReplaceAllString(output, ""), "\n") {
		match := pythonLocation.FindStringSubmatch(row)
		if match == nil {
			match = traceLocation.FindStringSubmatch(row)
		}
		if match == nil {
			continue
		}
		candidate := strings.ReplaceAll(match[1], "\\", "/")
		if repo != "" {
			candidate = strings.TrimPrefix(candidate, repo+"/")
		}
		candidate = strings.TrimPrefix(candidate, "./")
		n, _ := strconv.Atoi(match[2])
		key := sourceSpot{names[candidate], n}
		if key.file == "" || n == 0 || slices.Contains(hits, key) || !sourcePath(key.file) {
			continue
		}
		// Avoid proactively suggesting credential modules to an agent.
		stem, _, _ := strings.Cut(strings.ToLower(path.Base(key.file)), ".")
		if stem == "credentials" || stem == "secrets" {
			continue
		}
		hits = append(hits, key)
		if len(hits) == 32 {
			break
		}
	}
	return hits
}

// Only give the repair prompt a pointer inside its existing grant. This
// does not perform a read or change the read-before-write requirement.
func (v *codeView) repairLocations(log string) string {
	var b strings.Builder
	for _, s := range testSpots(log, v.base.Root, v.paths) {
		data, ok := v.source(s.file)
		if !ok || data == "" || s.line > strings.Count(strings.TrimSuffix(data, "\n"), "\n")+1 {
			continue
		}
		ref := fmt.Sprintf(" %q:%d", s.file, s.line)
		if b.Len()+len(ref) > 320 {
			break
		}
		b.WriteString(ref)
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n测试输出提及的授权位置（线索，非根因结论）" + b.String() + "。先读取相应行，复核调用方和断言。"
}

type reviewMap struct {
	diff, output, repo, reveal string
	files                      []string
	sections                   map[string]*fileDiff
	points                     []link.ChangePoint
	cursor                     int
}

func (m *reviewMap) load(diff, output, repo string, files []string) {
	if m.sections != nil && m.diff == diff && m.output == output && m.repo == repo && slices.Equal(m.files, files) {
		return
	}
	*m = reviewMap{diff: diff, output: output, repo: repo, files: slices.Clone(files), sections: splitDiff(diff)}
	m.points = mapChanges(diff, m.sections, files, testSpots(output, repo, files))
}

// Align a resumed desktop position with the hunk containing that row,
// even when the test citation comes later in the same hunk.
func (m *reviewMap) selectFile(name string, row int) bool {
	if row == 0 && m.files[m.points[m.cursor].File] == name {
		return true
	}
	found := false
	for i, p := range m.points {
		if m.files[p.File] != name {
			continue
		}
		if found && p.Row > row {
			// The first context lines precede the selected line of this hunk.
			start := p.Row
			for start > 1 && m.sections[name].rows[start-1].Kind != '@' {
				start--
			}
			if row < start {
				break
			}
		}
		m.cursor, found = i, true
		if p.Row >= row {
			break
		}
	}
	return found
}

const navigationBytes = 2 << 20

// Each stop represents one real hunk. Prefer a line cited in the current
// failed run, then the first addition, then the first removal.
func mapChanges(diff string, sections map[string]*fileDiff, files []string, hits []sourceSpot) []link.ChangePoint {
	if len(diff) > navigationBytes || len(files) > 256 || strings.Count(diff, "\n") > 50000 {
		return nil
	}
	seen := map[sourceSpot]bool{}
	for _, hit := range hits {
		seen[hit] = true
	}
	var points []link.ChangePoint
	for i, name := range files {
		s := sections[name]
		if s == nil {
			continue
		}
		var p link.ChangePoint
		flush := func() {
			if p.Line != 0 && (p.Added+p.Removed) > 0 {
				points = append(points, p)
			}
		}
		s.rows = assets.PatchLines(s.lines)
		for j, r := range s.rows {
			if r.Kind == '@' {
				flush()
				p = link.ChangePoint{File: i, StartRow: j + 1}
				continue
			}
			switch r.Kind {
			case '+':
				if r.New <= 0 {
					continue
				}
				p.Added++
				if p.Line <= 0 {
					p.Line, p.Row = r.New, j+1
				}
			case '-':
				if r.Old <= 0 {
					continue
				}
				p.Removed++
				if p.Line == 0 {
					p.Line, p.Row = -r.Old, j+1
				}
			}
			if r.New > 0 && !p.Trace && seen[sourceSpot{name, r.New}] {
				p.Line, p.Row, p.Trace = r.New, j+1, true
			}
		}
		flush()
		if len(points) > 256 {
			return nil
		}
	}
	return points
}

// Project only coordinates into the same sanitized patch used by diff-page.
// No filenames, source, arbitrary log excerpts or original byte offsets.
func projectChanges(patch, log, repo string, files []string) []link.ChangePoint {
	if len(patch) > navigationBytes || strings.Count(patch, "\n") > 50000 {
		return nil
	}
	sections := splitDiff(patch)
	points := mapChanges(patch, sections, files, testSpots(log, repo, files))
	if len(points) == 0 {
		return nil
	}
	offsets := make([]int, 1, strings.Count(patch, "\n")+1)
	for i := 0; i < len(patch); i++ {
		if patch[i] == '\n' {
			offsets = append(offsets, i+1)
		}
	}
	for i, p := range points {
		row := sections[files[p.File]].start + p.Row - 1
		if row < 1 || row > len(offsets) {
			return nil
		}
		start := sections[files[p.File]].start + p.StartRow - 1
		if start < 1 || start > row {
			return nil
		}
		points[i].StartPage, points[i].StartRow = link.PatchOffset(patch, offsets[start-1])
		points[i].Page, points[i].Row = link.PatchOffset(patch, offsets[row-1])
	}
	return points
}

// Device polling reuses only the navigation coordinates. The identity
// includes the sanitized content, so redaction and retests invalidate it.
type deviceChangeMap struct {
	key        string
	all, round []link.ChangePoint
}

func (m *Model) reviewCoordinates(r *link.Review, full, round, log string) {
	if len(full) > navigationBytes {
		full = ""
	}
	if len(round) > navigationBytes {
		round = ""
	}
	if full == "" && round == "" {
		return
	}
	cache := &m.sharing.reviewChanges
	key := m.anchor(full, round, r.Files, log)
	if cache.key != key {
		*cache = deviceChangeMap{key: key, all: projectChanges(full, log, "<project>", r.Files)}
		if round != "" {
			cache.round = projectChanges(round, log, "<project>", r.Files)
		}
	}
	r.Changes = cache.all
	r.RoundChanges = cache.round
}
