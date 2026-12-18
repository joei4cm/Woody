package companion

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

func TestConsult(t *testing.T) {
	for _, width := range []int{320, 390, 820} {
		for _, tag := range locale.Tags() {
			m, a, b := pairedTask()
			a.tab = chat
			a.view.State = "repo-open"
			a.view.CanConfirm = false
			a.view.Work.Ready = true
			b.view.Work.Node = "node"
			f := a.formFor()
			f.route = link.Assignment{Node: "node", Peer: "owner"}
			f.text = "What are the edge cases?"
			f.quote = "Daylight saving transitions"
			f.previewConsult()
			tt := ui.NewTester(m.View, width, 844)
			tt.SetLocale(tag)
			if tag == "ar" {
				tt.SetDirection(ui.RightToLeft)
			}
			tt.Frame()
			if _, ok := tt.Find(locale.Text(tag, "只发送问题和选中的引用")); !ok || f.consult.started || f.consult.job.Context != f.quote || f.consult.job.Goal != f.text {
				t.Fatalf("%s %d missing confirmation or wrong context", tag, width)
			}
			f.consult.started = true
			f.consult.state.result = link.PeerResult{State: "ready", Note: "Check 01:30 twice."}
			f.text = "draft"
			tt.Frame()
			for _, action := range []string{"回复", "引用到会话"} {
				label := locale.Text(tag, action)
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.X+r.W > float32(width+1) || r.H < 38 {
					t.Fatalf("%s %d %s: %+v", tag, width, label, r)
				}
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if f.text != "draft" || f.quote != f.consult.state.result.Note || a.busy || b.busy || (f.route.Node == "node") != (action == "回复") {
					t.Fatalf("%s %d %s draft or destination", tag, width, label)
				}
			}
		}
	}
}

func TestConsultCredential(t *testing.T) {
	f := compose{text: "check", quote: "Bearer private123456789"}
	f.previewConsult()
	if f.consult.state.problem == "" || f.consult.started || f.text != "check" {
		t.Fatal("unsafe draft")
	}
}
