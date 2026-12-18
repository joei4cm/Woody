package app

import (
	"context"
	"strings"
	"testing"
	"time"
	"woody/internal/core"
	"woody/internal/link"
)

type capturedPush struct {
	event       link.Alert
	body, route string
}
type pushPipe chan capturedPush

func (p pushPipe) Status() link.PushStatus { return link.PushStatus{FCM: true} }
func (p pushPipe) Send(ctx context.Context, d link.Delivery, a link.Alert, body string) error {
	select {
	case p <- capturedPush{a, body, d.Route}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func TestPushHeadlessApprovalAndReview(t *testing.T) {
	m := workspaceModel(t)
	m.ConfigureResident(false, nil, nil)
	messages := make(pushPipe, 4)
	m.resident.sender = messages
	c := trustedPair(t, m, true)
	if err := c.SetPush(t.Context(), link.Subscription{Platform: "fcm", Token: strings.Repeat("f", 100), Language: "zh-Hans"}); err != nil {
		t.Fatal(err)
	}
	a := consentAgent{model: m, result: make(chan bool, 1)}
	m.session.SetAgent(a, core.AgentRef{ID: "ask", Name: "Test", Kind: core.AgentLocalInstalled})
	if err := m.session.DraftTask("sensitive-task"); err != nil {
		t.Fatal(err)
	}
	if err := m.session.Plan(t.Context()); err != nil {
		t.Fatal(err)
	}
	m.ConfirmPlan()
	next := func(state string) link.Alert {
		t.Helper()
		select {
		case got := <-messages:
			if got.route != c.PushRoute() || got.event.State != state || got.body != got.event.Label() || got.event.Task == "" {
				t.Fatal("unexpected push", got)
			}
			return got.event
		case <-time.After(8 * time.Second):
			t.Fatal("missing push for", state)
			return link.Alert{}
		}
	}
	approval := next("approval")
	v := fetchWork(t, c).Work
	if v.Permission == nil || v.Permission.ID != approval.Request || v.Alerts[0].ID != approval.ID {
		t.Fatal("approval mismatch")
	}
	if err := c.Send(t.Context(), link.Command{Op: &link.Operation{Kind: "allowOnce", Target: approval.Request, Revision: v.Revision, Confirmed: true}}); err != nil {
		t.Fatal(err)
	}
	if !<-a.result {
		t.Fatal("permission denied")
	}
	done := next("reviewing")
	if v := fetchWork(t, c).Work; v.Permission != nil || done.Task != v.CurrentTask || v.Alerts[0].ID != done.ID {
		t.Fatal("receipt mismatch")
	}
	m.mu.Lock()
	m.alert("failed", 0)
	m.mu.Unlock()
	next("failed")
}
