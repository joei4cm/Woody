package assets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"
	"woody/internal/locale"
)

// IDs are append-only. Device preferences store bounded counters, never
// questions, answers, filenames, project IDs, model IDs or timestamps.
var intents = [...]string{
	"汇总分歧，建议下一步分工。", "怎么复现并定位这个问题？", "按镜头列出画面、运镜和时长。", "整理决定、负责人和待办。", "补充边界用例和验证步骤。", "比较各方案的代价，给出推荐。", "用一个具体例子解释一下。", "拆成步骤，标明依赖和验收标准。", "还有哪些风险容易被忽略？", "总结最重要的三点。", "基于最初的需求，再给两种视觉方向。",
}

type historyWeights struct {
	Off    bool
	Scores [len(intents)][len(intents)]int8
}

type Habits struct {
	state      historyWeights
	path       string
	problem    bool
	generation int
}

func (h *Habits) Load(base string) {
	*h = Habits{}
	if !filepath.IsAbs(base) {
		return
	}
	h.path = base + ".suggestions"
	if fi, err := os.Lstat(h.path); err == nil && fi.Mode().IsRegular() && fi.Size() < 2048 {
		var s historyWeights
		if data, err := os.ReadFile(h.path); err == nil && json.Unmarshal(data, &s) == nil {
			for i, row := range s.Scores {
				for j, v := range row {
					s.Scores[i][j] = min(12, max(-6, v))
				}
			}
			h.state = s
		}
	}
}
func (h *Habits) save() {
	h.generation++
	if h.path == "" {
		return
	}
	h.problem = true
	d := filepath.Dir(h.path)
	if os.MkdirAll(d, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(d, ".suggest-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(h.state)
	if f.Close() == nil && err == nil && os.Rename(f.Name(), h.path) == nil {
		h.problem = false
	}
}
func (h *Habits) learn(topic, choice string, take bool) {
	if h == nil || h.state.Off {
		return
	}
	i, j := slices.Index(intents[:], topic), slices.Index(intents[:], choice)
	if i < 0 || j < 0 {
		return
	}
	row := &h.state.Scores[i]
	if take {
		for k, v := range row {
			row[k] = int8(int(v) * 7 / 8)
		}
		row[j] = int8(min(12, int(row[j])+4))
	} else {
		row[j] = int8(max(-6, int(row[j])-2))
	}
	h.save()
}
func (h *Habits) rank(choices []string) []string {
	if h == nil || h.state.Off || len(choices) == 0 {
		return choices
	}
	i := slices.Index(intents[:], choices[0])
	if i < 0 {
		return choices
	}
	out := slices.Clone(choices)
	weight := func(k string) int {
		j := slices.Index(intents[:], k)
		if j < 0 {
			return 0
		}
		return int(h.state.Scores[i][j])*2 - slices.Index(choices, k)
	}
	slices.SortStableFunc(out, func(a, b string) int { return weight(b) - weight(a) })
	return out
}
func (h *Habits) Controls(c *ui.Context, touch bool) {
	height := float32(30)
	if touch {
		height = 48
	}
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, locale.T(c, "个性化建议")).FontSize(13).Basis(0).Grow(1)
		button := func(label string) bool {
			b := Control(c).Height(height).Radius(7).MinWidth(height).Padding(0, 8).Center().Background(c.Theme().SurfaceHover).Label(label)
			b.Children(func() { ui.Text(c, label).FontSize(13).TextColor(c.Theme().Accent) })
			return b.Clicked()
		}
		label := locale.T(c, "停用")
		if h.state.Off {
			label = locale.T(c, "启用")
		}
		if button(label) {
			h.state.Off = !h.state.Off
			h.save()
		}
		if button(locale.T(c, "重置")) {
			h.state = historyWeights{Off: h.state.Off}
			h.save()
		}
	})
	if h.problem {
		ui.Text(c, locale.T(c, "保存失败，请检查目录权限")).FontSize(12)
	}
}
