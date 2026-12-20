package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestV3FrameBreakpoints(t *testing.T) {
	for _, tc := range []struct{ width, left, dm, ratio float32 }{
		{960, 198, 288, .44}, {1119, 198, 288, .44},
		{1120, 212, 324, .45}, {1399, 212, 324, .45}, {1400, 222, 350, .44},
	} {
		left, dm, ratio := frameFor(tc.width)
		if left != tc.left || dm != tc.dm || ratio != tc.ratio {
			t.Errorf("width %v: got %v %v %v", tc.width, left, dm, ratio)
		}
	}
}

func TestV3DensityGeometry(t *testing.T) {
	for _, tc := range []struct {
		density             density
		header, sub, footer float32
	}{
		{densityCompact, 40, 34, 36}, {densityStandard, 44, 38, 42}, {densityComfortable, 52, 44, 48},
	} {
		if tc.density.headerHeight() != tc.header || tc.density.subHeaderHeight() != tc.sub || tc.density.footerHeight() != tc.footer {
			t.Errorf("unexpected geometry for density %v", tc.density)
		}
	}
	if columnPadX != 16 {
		t.Fatalf("column axis is %v", columnPadX)
	}
}

func TestCommandHeight(t *testing.T) {
	for _, tc := range []struct {
		density      density
		face, target int
	}{
		{densityCompact, 22, 28}, {densityStandard, 24, 32}, {densityComfortable, 26, 36},
	} {
		m := &Model{density: tc.density}
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Center().Background(c.Theme().Surface).Children(func() {
				m.command(c, paint{}, "Save", "Save", nil, true, false)
			})
		}, 120, 80)
		tt.Frame()
		button, ok := tt.AccessByRole(ui.RoleButton, "Save")
		if !ok || button.Bounds.H != float32(tc.target) {
			t.Fatalf("expected %d dp click target, got %+v", tc.target, button.Bounds)
		}
		im := tt.Image()
		bg := im.At(60, 0)
		for y := 0; y < 80; y++ {
			if (im.At(60, y) != bg) != (y >= 40-tc.face/2 && y < 40+tc.face/2) {
				t.Fatalf("expected %d dp face, unexpected pixel at y=%d", tc.face, y)
			}
		}
	}
}

func TestV3FooterButtonAlignment(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("dm")
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	if _, ok := tt.Access("发送任务"); ok {
		t.Fatal("locked draft should not show a send action")
	}
	edit, ok := tt.Find("返回修改描述")
	if !ok {
		t.Fatal("missing edit button")
	}
	confirm, ok := tt.Find("确认并执行")
	if !ok {
		t.Fatal("footer button missing")
	}
	editCenter := edit.Y + edit.H/2
	confirmCenter := confirm.Y + confirm.H/2
	if d := editCenter - confirmCenter; d < -1 || d > 1 {
		t.Fatalf("button centers differ by %g dp", d)
	}
	if center := confirm.Y + confirm.H/2; center < 781 || center > 783 {
		t.Fatalf("footer center is %g, want 782 dp at compact density", center)
	}
}

func TestV4FormAndFooterLayout(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("provider")
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	label, okLabel := tt.Find("成员名称")
	name := fieldByPlaceholder(tt, "例如 reviewer").Bounds
	if !okLabel || label.Y >= name.Y {
		t.Fatalf("member name label is not above its input: label %+v input %+v", label, name)
	}
	// v5.1: search has an explicit FormField label; both first inputs align.
	searchLabel, okSearchLabel := tt.Find("搜索模型")
	left := fieldByPlaceholder(tt, "例如 claude / gemini").Bounds
	right := fieldByPlaceholder(tt, "例如 reviewer").Bounds
	if !okSearchLabel || searchLabel.Y >= left.Y {
		t.Fatalf("search label is not above its input: label %+v input %+v", searchLabel, left)
	}
	if left.H != 28 || right.H != 28 {
		t.Fatalf("input heights are left %g right %g", left.H, right.H)
	}
	if left.Y < right.Y-1 || left.Y > right.Y+1 || left.Y+left.H < right.Y+right.H-1 || left.Y+left.H > right.Y+right.H+1 {
		t.Fatalf("inputs are not level: left %+v right %+v", left, right)
	}
	if left.X < 15 || left.X > 17 || right.X < 416+22+15 || right.X > 416+22+17 {
		t.Fatalf("column insets are left %g right %g", left.X, right.X)
	}
	var leftFooter, rightFooter ui.Rect
	var okLeft, okRight bool
	for _, info := range tt.AccessAll() {
		if strings.Contains(info.Name, "缓存") {
			leftFooter, okLeft = info.Bounds, true
		}
		if info.Role == ui.RoleButton && info.Name == "删除" {
			rightFooter, okRight = info.Bounds, true
		}
	}
	leftCenter := leftFooter.Y + leftFooter.H/2
	rightCenter := rightFooter.Y + rightFooter.H/2
	if !okLeft || !okRight || leftCenter < rightCenter-1 || leftCenter > rightCenter+1 {
		t.Fatalf("provider footers are not level: left %+v right %+v", leftFooter, rightFooter)
	}
}

func TestV4AgentRowAndDiffGutter(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("review")
	tt := ui.NewTester(m.View, 1280, 800)
	var rowButton ui.Rect
	var rowName string
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && strings.Contains(info.Name, "Claude Code") && strings.Contains(info.Name, "本机 CLI") {
			rowButton = info.Bounds
			rowName = info.Name
			break
		}
	}
	if rowButton.H != 40 {
		t.Fatalf("agent row height unexpected: %+v", rowButton)
	}
	if !strings.Contains(rowName, "已就绪") {
		t.Fatalf("agent row missing status: %q", rowName)
	}
	name, ok := tt.Find("Claude Code")
	_, okVersion := tt.Find("本机 CLI · v2.0.14")
	if !ok || !okVersion {
		t.Fatalf("agent row content missing: name %+v versionFound %v", name, okVersion)
	}
	// Check both sides. The demo has three net additions, ending at file lines 18 and 21.
	old, okOld := tt.Find("14")
	next, okNew := tt.Find("21")
	if !okOld || !okNew || old.W < 43 || old.W > 45 || next.W != old.W || old.X+old.W != next.X {
		t.Fatalf("expected adjacent old/new gutters: %+v %+v", old, next)
	}
	if _, ok := tt.Find("18"); !ok {
		t.Fatal("missing last original line number")
	}
}

func indexOf(items []string, want string) int {
	for i, item := range items {
		if strings.Contains(item, want) {
			return i
		}
	}
	return -1
}

func fieldByPlaceholder(tt *ui.Tester, placeholder string) ui.AccessInfo {
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleTextField && info.Placeholder == placeholder {
			return info
		}
	}
	return ui.AccessInfo{}
}

func firstTextAfter(tt *ui.Tester, prefix string) ui.Rect {
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, prefix) {
			r, _ := tt.Find(text)
			return r
		}
	}
	return ui.Rect{}
}

func TestV3ReviewFooterFits(t *testing.T) {
	for _, tc := range []struct {
		shot   string
		width  int
		height int
		labels []string
	}{
		{"review", 1024, 720, []string{"运行测试", "撤销改动", "保留改动"}},
		{"review", 1280, 800, []string{"运行测试", "撤销改动", "保留改动"}},
		{"review", 1440, 800, []string{"运行测试", "撤销改动", "保留改动"}},
		// v5.1: narrow conflict footer uses short copy to avoid clipping.
		{"conflict", 1024, 720, []string{"冲突锁定重试", "修改描述后重试", "已解决冲突，重新建立基准"}},
		{"provider", 1024, 720, []string{"成员名称", "删除", "仅保存", "保存并开启对话"}},
	} {
		m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
		m.SetDemo(tc.shot)
		tt := ui.NewTester(m.View, tc.width, tc.height)
		for _, label := range tc.labels {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.X+r.W > float32(tc.width) || r.Y+r.H > float32(tc.height) {
				t.Errorf("%s %dx%d: %q bounds %+v, found %v", tc.shot, tc.width, tc.height, label, r, ok)
			}
		}
	}
}
