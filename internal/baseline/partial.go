package baseline

import (
	"bytes"
	"errors"
	"maps"
	"regexp"
	"strconv"
)

var hunkHeader = regexp.MustCompile("(?m)^@@ -([0-9]+)(?:,([0-9]+))? [+]([0-9]+)(?:,([0-9]+))? @@")

// SelectChange builds a new snapshot with exactly one file (hunk = -1)
// or one unified diff hunk taken from the other snapshot. Never apply patch
// text supplied by a model. Regenerate offsets from the two owned snapshots.
func SelectChange(base, exit Baseline, name string, hunk int, accept bool) (Baseline, error) {
	old, hasOld := base.Files[name]
	next, hasNext := exit.Files[name]
	dst, src, exists := exit, old, hasOld
	if accept {
		dst, src, exists = base, next, hasNext
	}
	files := maps.Clone(dst.Files)
	if hunk < 0 {
		if exists {
			files[name] = src
		} else {
			delete(files, name)
		}
	} else {
		if !hasOld || !hasNext || old.IsLink || next.IsLink {
			return Baseline{}, errors.New("新增、删除或链接请按文件处理")
		}
		patch, err := unified("change", old.Content, next.Content)
		if err != nil {
			return Baseline{}, err
		}
		headers := hunkHeader.FindAllStringSubmatch(patch, -1)
		if hunk >= len(headers) {
			return Baseline{}, errors.New("找不到该差异块")
		}
		row := headers[hunk]
		lines := func(b []byte) [][]byte {
			l := bytes.SplitAfter(b, []byte{'\n'})
			if len(l[len(l)-1]) == 0 {
				l = l[:len(l)-1]
			}
			return l
		}
		span := func(start, count string) (int, int) {
			i, _ := strconv.Atoi(start)
			n := 1
			if count != "" {
				n, _ = strconv.Atoi(count)
			}
			if n != 0 {
				i--
			}
			return i, i + n
		}
		a, b := span(row[1], row[2])
		c, d := span(row[3], row[4])
		x, y := lines(old.Content), lines(next.Content)
		if !accept {
			x, y = y, x
			a, b, c, d = c, d, a, b
		}
		if a < 0 || c < 0 || b > len(x) || d > len(y) {
			return Baseline{}, errors.New("差异范围无效")
		}
		f := files[name]
		f.Content = bytes.Join([][]byte{bytes.Join(x[:a], nil), bytes.Join(y[c:d], nil), bytes.Join(x[b:], nil)}, nil)
		files[name] = f
	}
	dst.Files = files
	dst.ID = fingerprint(files)
	return dst, nil
}

// ProtectExternal edits only the undo baseline. When another editor changed
// a file since the review, keep that entire file out of future reversions.
func ProtectExternal(base, reviewed, current Baseline) (Baseline, []string) {
	files := maps.Clone(base.Files)
	var names []string
	for _, name := range union(reviewed.Files, current.Files) {
		old, had := reviewed.Files[name]
		next, has := current.Files[name]
		if had == has && fileEqual(old, next) {
			continue
		}
		names = append(names, name)
		if has {
			files[name] = next
		} else {
			delete(files, name)
		}
	}
	base.Files = files
	base.ID = fingerprint(files)
	return base, names
}
