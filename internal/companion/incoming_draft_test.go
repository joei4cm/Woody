package companion

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"woody/internal/link"
)

func TestReceiveDesktopDraft(t *testing.T) {
	for _, lost := range []bool{false, true} {
		t.Run(map[bool]string{true: "lost reply", false: "success"}[lost], func(t *testing.T) {
			var lock sync.Mutex
			a := link.DraftOffer{ID: "offer", Member: "owner", Text: "private desktop body"}
			srv, err := link.Listen(&lock, func() link.Snapshot {
				return link.Snapshot{Version: "v", Project: "Atlas", Agent: "Kai", State: "repo-open"}
			}, func(link.Command) bool { return false }, func() {})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { lock.Lock(); defer lock.Unlock(); srv.Close() }()
			var calls []link.Operation
			srv.WorkView = func(link.Snapshot) *link.Workbench {
				w := &link.Workbench{Ready: true, CanChat: true, Member: a.Member, Revision: "a"}
				if len(calls) == 0 {
					w.Offer = &a
					w.HasDraft = true
				} else {
					w.TakenDraft = a.ID
					w.Revision = "b"
				}
				return w
			}
			srv.WorkAction = func(_ *link.Device, o link.Operation) error { calls = append(calls, o); return nil }
			srv.InviteFull()
			client, err := link.Pair(t.Context(), srv.Address, srv.Code, "mobile")
			if err != nil {
				t.Fatal(err)
			}
			if lost {
				// Process the command, drop its acknowledgement, then allow a fresh read.
				proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasSuffix(r.URL.Path, "/control") {
						srv.ServeHTTP(httptest.NewRecorder(), r)
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					srv.ServeHTTP(w, r)
				}))
				defer proxy.Close()
				client.Endpoint = proxy.URL
			}
			v, err := client.Fetch(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			h := &host{view: v, client: client, next: time.Now().Add(time.Hour)}
			m := &Model{selected: h, hosts: []*host{h}}
			m.panels.Input.Hidden = true
			f := h.formFor()
			f.text = "phone edits"
			tt := ui.NewTester(m.View, 360, 740)
			tt.Frame()
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				tt.Frame()
			}
			if tt.HasText(a.Text) {
				t.Fatal("draft revealed before preview")
			}
			click("接收桌面草稿")
			if !tt.HasText(a.Text) || h.pending == nil || h.pending.Text != "" || h.busy {
				t.Fatal("incomplete preview")
			}
			click("取消")
			if f.text != "phone edits" || h.busy {
				t.Fatal("cancel changed draft")
			}
			click("接收桌面草稿")
			click("确认接收桌面草稿")
			for range 300 {
				m.mu.Lock()
				done := !h.busy
				m.mu.Unlock()
				if done {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if h.busy || h.claim != nil || m.panels.Input.Hidden || h.pending != nil || f.text != "phone edits\n"+a.Text || h.notice != "" || f.mode != "ask" {
				t.Fatalf("missing or duplicate text: %q, %q, %q", f.text, h.notice, h.problem)
			}
			lock.Lock()
			defer lock.Unlock()
			if len(calls) != 1 || calls[0].Kind != "takeDraft" || !calls[0].Confirmed || calls[0].Target != a.ID || calls[0].Text != "" {
				t.Fatal("unexpected command or replay")
			}
		})
	}
}

func TestReceiveDesktopGuards(t *testing.T) {
	m, _, h := pairedTask()
	m.selected = h
	w := h.view.Work
	a := link.DraftOffer{ID: "one", Member: w.Member, Text: "desktop"}
	w.Offer = &a
	f := h.formFor()
	if !h.canTakeDraft(a.ID) {
		t.Fatal("unavailable")
	}
	for _, block := range []func(*compose){
		func(f *compose) { f.path = "private" },
		func(f *compose) { f.route.Node = "other" },
		func(f *compose) { f.separate("aside", "someone", "", "") },
	} {
		saved := *f
		block(f)
		if h.canTakeDraft(a.ID) {
			t.Fatal("mixed draft destination")
		}
		*f = saved
	}
	h.claim = &draftClaim{offer: a, local: f.text}
	f.text = "typed during transfer"
	m.receiveDraft(h)
	if f.text != "typed during transfer" || h.notice == "" {
		t.Fatal("lost intervening edit")
	}
	if h.canTakeDraft("old") {
		t.Fatal("stale ID accepted")
	}
	h.view.Control = false
	if h.canTakeDraft(a.ID) {
		t.Fatal("reader accepted draft")
	}
}

func TestDraftRefreshScroll(t *testing.T) {
	_, _, h := pairedTask()
	f := h.formFor()
	f.updateViewport(380, 700)
	f.scroll.Y = 120
	f.scroll.MaxY = 1000
	h.view.Work.Waiting = true
	h.syncDesk(h.view)
	if !f.followTail || f.scroll.Y != 120 {
		t.Fatal("refresh accessed UI position")
	}
	f.updateViewport(380, 460)
	if f.scroll.Y != 120 {
		t.Fatal("refresh jumped past older messages")
	}
	f.scroll.Y = 980
	h.syncDesk(h.view)
	if f.scroll.Y != 980 {
		t.Fatal("background refresh moved the viewport")
	}
	f.updateViewport(380, 460)
	if f.scroll.Y <= 1000 {
		t.Fatal("did not follow new messages at bottom")
	}
}
