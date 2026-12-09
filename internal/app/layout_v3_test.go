package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestV3FrameBreakpoints(t *testing.T) {
	for _, tc := range []struct{ width, left, dm, ratio float32 }{
		{960, 212, 312, .44}, {1119, 212, 312, .44},
		{1120, 240, 356, .45}, {1399, 240, 356, .45}, {1400, 260, 396, .44},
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
		{densityCompact, 38, 34, 44}, {densityStandard, 40, 36, 48}, {densityComfortable, 44, 40, 52},
	} {
		if tc.density.headerHeight() != tc.header || tc.density.subHeaderHeight() != tc.sub || tc.density.footerHeight() != tc.footer {
			t.Errorf("unexpected geometry for density %v", tc.density)
		}
	}
	if columnPadX != 16 {
		t.Fatalf("column axis is %v", columnPadX)
	}
}

func TestV3FooterButtonAlignment(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("dm")
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	var send ui.AccessInfo
	var ok bool
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == "发送任务" && info.Bounds.Y > 700 {
			send, ok = info, true
			break
		}
	}
	if !ok {
		t.Fatal("send button missing")
	}
	confirm, ok := tt.Find("确认并执行")
	if !ok {
		t.Fatal("footer button missing")
	}
	sendCenter := send.Bounds.Y + send.Bounds.H/2
	confirmCenter := confirm.Y + confirm.H/2
	if d := sendCenter - confirmCenter; d < -1 || d > 1 {
		t.Fatalf("button centers differ by %g dp", d)
	}
	if center := confirm.Y + confirm.H/2; center < 775 || center > 777 {
		t.Fatalf("footer center is %g, want 776 dp", center)
	}
}

func TestV4FormAndFooterLayout(t *testing.T) {
	m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
	m.SetDemo("provider")
	tt := ui.NewTester(m.View, 1280, 800)
	tt.Frame()
	label, okLabel := tt.Find("代理名称")
	name := fieldByPlaceholder(tt, "例如 reviewer").Bounds
	if !okLabel || label.Y >= name.Y {
		t.Fatalf("agent name label is not above its input: label %+v input %+v", label, name)
	}
	left := fieldByPlaceholder(tt, "搜索模型，例如 claude / gemini").Bounds
	right := fieldByPlaceholder(tt, "例如 reviewer").Bounds
	if left.H < 31 || left.H > 33 || right.H < 31 || right.H > 33 {
		t.Fatalf("input heights are left %g right %g", left.H, right.H)
	}
	if left.Y < right.Y-1 || left.Y > right.Y+1 || left.Y+left.H < right.Y+right.H-1 || left.Y+left.H > right.Y+right.H+1 {
		t.Fatalf("inputs are not level: left %+v right %+v", left, right)
	}
	if left.X < 15 || left.X > 17 || right.X < 1280*0.45+15 || right.X > 1280*0.45+17 {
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
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && strings.Contains(info.Name, "Claude Code") {
			rowButton = info.Bounds
			break
		}
	}
	if rowButton.H < 43 || rowButton.H > 45 {
		t.Fatalf("agent row is not 44dp: %+v", rowButton)
	}
	name, ok := tt.Find("Claude Code")
	version, okVersion := tt.Find("v2.0.14")
	var status ui.Rect
	var okStatus bool
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && strings.Contains(info.Name, "已就绪") && info.Bounds.Y >= rowButton.Y && info.Bounds.Y <= rowButton.Y+rowButton.H {
			status, okStatus = info.Bounds, true
			break
		}
	}
	rowCenter := rowButton.Y + rowButton.H/2
	statusCenter := status.Y + status.H/2
	if !ok || !okVersion || !okStatus {
		t.Fatalf("agent row content missing: name %+v version %+v status %+v", name, version, status)
	}
	if statusCenter < rowCenter-2 || statusCenter > rowCenter+2 {
		t.Fatalf("status is not vertically centered: content center %g status %g", rowCenter, statusCenter)
	}
	gutter, ok := tt.Find("   1")
	if !ok || gutter.W < 39 || gutter.W > 41 {
		t.Fatalf("diff number gutter is %+v", gutter)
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
		{"conflict", 1024, 720, []string{"解决冲突前已锁定重试闸门", "修改描述后重试", "已解决冲突，重新建立基准"}},
		{"provider", 1024, 720, []string{"代理名称", "删除", "仅保存", "保存并开启 DM"}},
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
