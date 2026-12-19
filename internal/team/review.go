package team

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const pageLimit = 12000
const pageCount = 8

type ReviewSet struct {
	Pages                      []string
	Complete, Partial, Missing int
	Skipped, Incomplete        []string
}

func (r ReviewSet) Summary() string {
	s := fmt.Sprintf("已送审 %d/%d · 部分 %d · 未覆盖 %d", r.Complete, r.Complete+r.Partial+r.Missing, r.Partial, r.Missing)
	if len(r.Incomplete) > 0 {
		s += " · 部分 " + strings.Join(r.Incomplete[:min(6, len(r.Incomplete))], "、")
	}
	if len(r.Skipped) > 0 {
		s += " · 未覆盖 " + strings.Join(r.Skipped[:min(6, len(r.Skipped))], "、")
	}
	return s
}

// ReviewPages packs small diffs first, then splits larger ones on hunk
// or line boundaries. Never count excluded content as reviewed.
func ReviewPages(ctx context.Context, repo string, exclude func(string) bool) (ReviewSet, error) {
	var set ReviewSet
	names, err := paths(ctx, repo, "HEAD")
	if err != nil {
		return set, err
	}
	type patch struct {
		name string
		data []byte
	}
	var patches []patch
	for _, name := range names {
		if exclude(name) {
			set.Missing++
			continue
		}
		data, err := git(ctx, repo, nil, "diff", "--cached", "--no-ext-diff", "--no-textconv", "--no-renames", "--unified=2", "HEAD", "--", ":(literal)"+name)
		if err != nil {
			return set, err
		}
		if len(data) == 0 || bytes.Contains(data, []byte("Binary files ")) || !utf8.Valid(data) {
			set.Missing++
			set.Skipped = append(set.Skipped, name)
			continue
		}
		if len(data) > pageCount*pageLimit {
			// Keep a sentinel byte so the last page is always marked partial.
			data = bytes.Clone(data[:pageCount*pageLimit+1])
		}
		patches = append(patches, patch{name, data})
	}
	slices.SortStableFunc(patches, func(a, b patch) int { return len(a.data) - len(b.data) })
	var page strings.Builder
	flush := func() {
		if page.Len() > 0 {
			set.Pages = append(set.Pages, page.String())
			page.Reset()
		}
	}
	for _, p := range patches {
		data := p.data
		for len(data) > 0 && len(set.Pages) < pageCount {
			header := fmt.Sprintf("\n%q · +%d\n", p.name, len(p.data)-len(data))
			if len(header) > pageLimit/2 {
				break
			}
			available := pageLimit - page.Len() - len(header)
			if available < 512 || len(data) <= pageLimit-len(header) && len(data) > available {
				flush()
				continue
			}
			n := min(available, len(data))
			if n < len(data) {
				cut := bytes.LastIndex(data[:n], []byte("\n@@ "))
				if cut < n/2 {
					cut = bytes.LastIndexByte(data[:n], '\n')
				}
				if cut >= n/2 {
					n = cut + 1
				} else {
					for !utf8.RuneStart(data[n]) {
						n--
					}
				}
			}
			page.WriteString(header)
			page.Write(data[:n])
			data = data[n:]
			if len(data) > 0 {
				flush()
			}
		}
		if len(data) == 0 {
			set.Complete++
		} else {
			if len(data) == len(p.data) {
				set.Missing++
				set.Skipped = append(set.Skipped, p.name)
			} else {
				set.Partial++
				set.Incomplete = append(set.Incomplete, p.name)
			}
		}
	}
	flush()
	return set, nil
}
