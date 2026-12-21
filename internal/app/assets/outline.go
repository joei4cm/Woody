package assets

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// Outline stores navigation only. The caller supplies the current authorized
// rows on every frame, never a saved transcript or an alternate prompt.
type Outline struct {
	Open  bool
	query string
	first bool
}

type OutlineRow struct {
	Question, Answer, Speaker string
	Media                     bool
	Start, End                int // inclusive one-based message numbers in ReadingPoint
}

var outlineClose = Icon("close")
var OutlineIcon = Icon("chat-outline")
var outlineCode = Icon("agent-local")
var outlineAttach = Icon("attach")
var outlineMarks = strings.NewReplacer("**", "", "~~~", " ", "```", " ")

func (s *Outline) Toggle() {
	*s = Outline{Open: !s.Open, first: !s.Open}
}

func (s *Outline) Button(c *ui.Context, touch bool) bool {
	side := float32(28)
	if touch {
		side = 48
	}
	label := locale.T(c, "对话速览")
	b := Control(c).Size(side, side).Center().Label(label).Tooltip(label)
	b.Children(func() {
		face := Feedback(c, ui.Box(c).Size(26, 26).Radius(6).Center())
		fg := Selection(c, b, face, s.Open)
		face.Children(func() { PressIcon(c, b, OutlineIcon).TextColor(fg) })
	})
	if b.Clicked() {
		s.Toggle()
		return true
	}
	return false
}

// Bound the preview before normalizing whitespace, even for huge pastes.
// The full body stays in the original message and is searchable.
func excerpt(text string) string {
	if len(text) > 640 {
		n := 640
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		text = text[:n]
	}
	text = strings.TrimLeft(text, " \n\t#>*~")
	text = outlineMarks.Replace(text)
	return strings.Join(strings.Fields(text), " ")
}

type outlineIndex struct {
	text    string
	terms   Query
	rows    []OutlineRow
	matches []int
}

func (idx *outlineIndex) filter(rows []OutlineRow, text string) []int {
	if idx.text == text && slices.Equal(rows, idx.rows) {
		return idx.matches
	}
	idx.text, idx.terms, idx.rows = text, SearchTerms(text), rows
	idx.matches = make([]int, 0, len(rows))
	for i, r := range rows {
		if idx.terms.Matches(r.Question, r.Answer, r.Speaker) {
			idx.matches = append(idx.matches, i)
		}
	}
	return idx.matches
}

func (s *Outline) choose(point *ReadingPoint, r OutlineRow, query Query) {
	point.Jump = r.Start
	if r.End != r.Start && len(query) > 0 && !query.Matches(r.Question) && query.Matches(r.Answer, r.Speaker) {
		point.Jump = r.End
	}
	s.Toggle()
}

// View replaces the transcript in place. It never changes the editor or the
// actual scroll state. Only an explicit choice requests a jump to a live row.
func (s *Outline) View(c *ui.Context, rows []OutlineRow, point *ReadingPoint, pad float32, touch bool) {
	t := c.Theme()
	height := float32(30)
	if touch {
		height = 48
	}
	surface := Enter(c, ui.Column(c.Key(s)).Grow(1).Basis(0)).Gap(6).Padding(6, pad)
	list := ui.Local(surface, "outline-list", func() ui.ListState { return ui.ListState{} })
	surface.Children(func() {
		// Cache matches only in the mounted list. Scrolling or playing a
		// transition must not lowercase several megabytes on every frame.
		index := ui.Local(surface, "outline-index", func() outlineIndex { return outlineIndex{} })
		matches := index.filter(rows, s.query)
		selected := slices.IndexFunc(matches, func(i int) bool { return point.Visible >= rows[i].Start && point.Visible <= rows[i].End })
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locale.T(c, "对话速览")).FontSize(14).FontWeight(600).SingleLine().Shrink(1)
			ui.Text(c, fmt.Sprintf("%d / %d", len(matches), len(rows))).FontSize(12).FontFeatures("tnum").TextColor(t.TextMuted)
			ui.Spacer(c)
			b := Control(c).Label(locale.T(c, "关闭")).Size(height, height).Radius(7).Center()
			b.Children(func() { PressIcon(c, b, outlineClose).TextColor(Selection(c, b, b, false)) })
			if b.Clicked() {
				s.Toggle()
			}
		})
		hint := locale.T(c, "搜索当前会话中的提问和回答")
		f := Field(c, &s.query, height).Placeholder(hint).Label(hint)
		if !s.Open {
			return
		}
		if s.first {
			if !touch {
				f.Focus()
			}
			if selected >= 0 {
				list.ScrollTo(selected, ui.Center)
			}
			s.first = false
		}
		if f.Changed() {
			matches = index.filter(rows, s.query)
			selected = -1
			list.ScrollTo(0, ui.Start)
		}
		if len(matches) == 0 {
			ui.Text(c, locale.T(c, "没有匹配的消息")).Padding(16, 0).FontSize(13).TextColor(t.TextMuted)
			return
		}
		if f.Submitted() && len(index.terms) > 0 {
			s.choose(point, rows[matches[0]], index.terms)
			return
		}
		list.Key = func(i int) any { return matches[i] }
		ui.List(c, list, len(matches)).Grow(1).Rows(func(item ui.ListRow) {
			c := item.Context
			i := matches[item.Index]
			r := rows[i]
			title, body := excerpt(r.Question), excerpt(r.Answer)
			if title == "" {
				title = r.Speaker
			}
			if title == "" {
				title = body
				body = ""
			}
			num := fmt.Sprintf("%02d", i+1)
			b := Control(c).Label(num+" · "+title).Margin(2, 0).Padding(8, 10).MinHeight(52).Radius(8).Gap(10).AlignItems(ui.Center)
			active := selected == item.Index
			if active {
				b.Background(t.SurfacePressed)
			} else if b.Hovered() || b.FocusWithin() {
				b.Background(t.SurfaceHover)
			}
			b.Children(func() {
				fg := t.TextMuted
				if active {
					fg = t.Accent
				}
				ui.Text(c, num).FontSize(12).FontWeight(550).FontFeatures("tnum").TextColor(fg)
				ui.Box(c).Width(2).Height(30).Radius(1).Background(fg.Alpha(.42))
				ui.Column(c).Basis(0).Grow(1).Gap(4).Children(func() {
					ui.Text(c, title).SingleLine().FontSize(LabelSize(c, 14)).FontWeight(550)
					if body != "" {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							if r.Question != "" && r.Speaker != "" {
								ui.Text(c, r.Speaker).FontSize(12).MaxWidthPercent(32).SingleLine().TextColor(t.Accent)
							}
							ui.Text(c, body).FontSize(LabelSize(c, 12)).TextColor(t.TextMuted).Grow(1).Basis(0).SingleLine()
						})
					}
				})
				if r.Media {
					Inline(c, outlineAttach).TextColor(t.Accent)
				} else if strings.Contains(r.Answer, "~~~") || strings.Contains(r.Answer, "\x60\x60\x60") || isPatch(r.Answer) {
					Inline(c, outlineCode).TextColor(t.Accent)
				}
				Inline(c, nextChange).TextColor(fg)
			})
			if b.Clicked() && s.Open {
				s.choose(point, r, index.terms)
			}
		})
	})
}
