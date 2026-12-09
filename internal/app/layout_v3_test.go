package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestV3FrameBreakpoints(t *testing.T) {
	for _, tc := range []struct{ width, left, dm, ratio float32 }{
		{960, 216, 308, .44}, {1119, 216, 308, .44},
		{1120, 244, 356, .46}, {1399, 244, 356, .46}, {1400, 264, 392, .45},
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
		{densityCompact, 44, 40, 48}, {densityStandard, 48, 44, 52}, {densityComfortable, 52, 48, 56},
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
	send, ok := tt.Find("发送任务")
	if !ok {
		t.Fatal("send button missing")
	}
	confirm, ok := tt.Find("确认并执行")
	if !ok {
		t.Fatal("footer button missing")
	}
	if d := (send.Y + send.H/2) - (confirm.Y + confirm.H/2); d < -1 || d > 1 {
		t.Fatalf("button centers differ by %g dp", d)
	}
	if center := confirm.Y + confirm.H/2; center < 773 || center > 775 {
		t.Fatalf("footer center is %g, want 774 dp", center)
	}
}

func TestV3ReviewFooterFits(t *testing.T) {
	for _, width := range []int{1024, 1280, 1440} {
		m := NewModel(filepath.Join(t.TempDir(), "providers.json"))
		m.SetDemo("review")
		tt := ui.NewTester(m.View, width, 800)
		for _, label := range []string{"运行测试", "撤销改动", "保留改动"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.X+r.W > float32(width) || r.Y+r.H > 800 {
				t.Errorf("width %d: %q bounds %+v, found %v", width, label, r, ok)
			}
		}
	}
}
