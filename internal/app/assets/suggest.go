package assets

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// NextPrompt lives only in the conversation. Neither model output nor a
// remotely supplied command can become the text offered to the user.
type NextPrompt struct {
	q, a       string
	team       bool
	turn, at   int
	hidden     bool
	ranked     []string
	topic      string
	generation int
}

func excerptEnd(s string) string {
	return s[max(0, len(s)-4096):]
}

func predict(q, a string, team bool) []string {
	text := strings.ToLower(excerptEnd(q) + " " + excerptEnd(a))
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(text, w) {
				return true
			}
		}
		return false
	}
	var choices []string
	if team {
		choices = append(choices, "汇总分歧，建议下一步分工。")
	}
	if !has("已修复", "已解决", "已通过", "fixed the", "resolved the", "all tests passed") && has("报错", "失败", "异常", "错误", "error", "failed", "panic:", "traceback", "fehler", "エラー", "오류", "erreur", "ошиб", "errore", "ошибка", "помилк", "fout", "błąd", "hata", "gagal", "lỗi", "خطأ") {
		choices = append(choices, "怎么复现并定位这个问题？")
	}
	if has("镜头", "视频", "画面", "分镜", "video", "storyboard", "動画", "vidéo", "영상", "видео", "vídeo", "відео", "сценар", "film", "kamera", "фільм", "فيديو", "cảnh") {
		choices = append(choices, "按镜头列出画面、运镜和时长。")
	}
	if has("会议", "日程", "纪要", "meeting", "agenda", "会議", "회의", "réunion", "reunión", "termin ", "riunione", "vergadering", "réunion", "spotkanie", "reunião", "встреч", "зустріч", "toplantı", "rapat", "cuộc họp", "اجتماع") {
		choices = append(choices, "整理决定、负责人和待办。")
	}
	if has("测试", "代码", "修复", "test", "func ", "diff ", "```", "patch", "テスト", "코드", "unit test", "prueba", "codice", "код", "kodu", "kiểm thử", "اختبار") {
		choices = append(choices, "补充边界用例和验证步骤。")
	}
	if has("方案", "权衡", "选择", "对比", "option", "alternativ", "trade-off", "比較", "비교", "opción", "opção", "opzione", "optie", "вариант", "варіант", "seçenek", "opsi", "lựa chọn", "خيارات") {
		choices = append(choices, "比较各方案的代价，给出推荐。")
	}
	return append(choices, "用一个具体例子解释一下。", "拆成步骤，标明依赖和验收标准。", "还有哪些风险容易被忽略？", "总结最重要的三点。")
}

func (s *NextPrompt) Show(c *ui.Context, q, a string, n int, team, touch bool, history ...*Habits) string {
	var h *Habits
	if len(history) > 0 {
		h = history[0]
	}
	q, a = excerptEnd(q), excerptEnd(a)
	if a == "" {
		return ""
	}
	if s.team != team || s.turn != n || s.q != q || s.a != a {
		*s = NextPrompt{team: team, turn: n, q: strings.Clone(q), a: strings.Clone(a), ranked: predict(q, a, team)}
		s.topic = s.ranked[0]
		s.ranked = h.rank(s.ranked)
		if h != nil {
			s.generation = h.generation
		}
	} else if !s.hidden && h != nil && s.generation != h.generation {
		s.ranked = h.rank(predict(q, a, team))
		s.generation = h.generation
		s.at = 0
	}
	if s.hidden {
		return ""
	}
	var keys [3]string
	options := [3]string{}
	count := 0
	for _, k := range s.ranked {
		v := locale.T(c, k)
		if v != strings.TrimSpace(q) {
			options[count] = v
			keys[count] = k
			count++
		}
		if count == len(options) {
			break
		}
	}
	v := options[s.at]
	var result string
	height := float32(28)
	if touch {
		height = 48
	}
	t := c.Theme()
	ui.Row(c).Height(height).Gap(2).AlignItems(ui.Center).Children(func() {
		b := Control(c).Height(height).Basis(0).Grow(1).Radius(7).Padding(0, 6).Gap(6).AlignItems(ui.Center).Label(v).Tooltip(v)
		if b.Hovered() {
			b.Background(t.SurfaceHover)
		}
		b.Children(func() {
			Inline(c, suggestionIcons[2]).TextColor(t.Accent)
			ui.Text(c, v).FontSize(ReadingSize(c, 13)).SingleLine().Shrink(1).TextColor(t.Text)
		})
		if b.Clicked() {
			h.learn(s.topic, keys[s.at], true)
			result = v
			s.hidden = true
		}
		for i := range 2 {
			label := locale.T(c, "换一条")
			if i == 1 {
				label = locale.T(c, "关闭")
			}
			btn := Control(c).Size(height, height).Center().Radius(7).Label(label).Tooltip(label)
			if btn.Hovered() {
				btn.Background(t.SurfaceHover)
			}
			btn.Children(func() { Inline(c, suggestionIcons[i]).TextColor(t.TextMuted) })
			if btn.Clicked() {
				h.learn(s.topic, keys[s.at], false)
				if h != nil {
					s.generation = h.generation
				}
				if i == 1 {
					s.hidden = true
				} else {
					s.at = (s.at + 1) % len(options)
				}
			}
		}
	})
	return result
}

var suggestionIcons = [...]*ui.SVG{Icon("retry"), Icon("close"), Icon("prompt")}
