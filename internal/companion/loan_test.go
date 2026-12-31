package companion

import (
	"testing"

	"woody/internal/link"
)

func TestBorrowRoute(t *testing.T) {
	m, h := uxHost()
	h.tab = task
	h.view.Agent = "Kai · Claude"
	h.view.Goal = "消除回调重试时的重复入账"
	h.view.State = "running"
	h.view.Work.Ready = false
	x := &link.Cluster{Nodes: []link.Machine{{Name: "Studio", Node: "office", Online: true, Loan: &link.Loan{ID: "key", Name: "Kai · Claude"}}},
		Tasks: []link.Activity{{ID: "round", Name: "Kai · Claude @ Studio → Atlas", Scope: "payments/handler.go", State: "running", Round: 2, Steering: "cursor", Delivered: 1}}}
	h.view.Work.Cluster = x
	peer := link.Borrow + "office/key"
	if !m.routeValid(h, link.Pool, peer) || m.routeValid(h, link.Pool, peer+"old") {
		t.Fatal("wrong grant")
	}
	tt := uxScreens(t, m, "borrow")
	if !tt.HasText("Kai · Claude @ Studio → Atlas") {
		t.Fatal(tt.Texts())
	}
	x.Nodes[0].Online = false
	if m.routeValid(h, link.Pool, peer) {
		t.Fatal("offline")
	}
	x.Nodes[0].Online = true
	x.Nodes[0].Incoming = true
	if m.routeValid(h, link.Pool, peer) {
		t.Fatal("wrong direction")
	}
}
