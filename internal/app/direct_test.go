package app

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"woody/internal/link"
)

func TestRestoreOriginalNetworkOnly(t *testing.T) {
	saved := directRoute{IP: netip.MustParseAddr("192.168.0.7"), Identity: strings.Repeat("a", 64)}
	nets := []link.Network{{IP: netip.MustParseAddr("192.168.0.5")}, {IP: saved.IP}}
	id := saved.Identity
	check := func(ctx context.Context, n link.Network) string { return id }
	if n, ok := verifiedRoute(t.Context(), saved, nets, check); !ok || n.IP != saved.IP {
		t.Fatal("original address missed")
	}
	if _, ok := verifiedRoute(t.Context(), saved, nets[:1], check); ok {
		t.Fatal("substituted address")
	}
	for _, id = range []string{"", "other network"} {
		if _, ok := verifiedRoute(t.Context(), saved, nets, check); ok {
			t.Fatal("wrong network accepted")
		}
	}
	id = saved.Identity
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ok := verifiedRoute(ctx, saved, nets, check); ok {
		t.Fatal("stopped route resumed")
	}
}
func TestDirectRecoveryLifecycle(t *testing.T) {
	m := workspaceModel(t)
	m.mu.Lock()
	m.startSharing()
	routes := [2]*directRoute{
		{IP: netip.MustParseAddr("192.168.99.200"), Identity: strings.Repeat("a", 64)},
		{IP: netip.MustParseAddr("100.78.99.200"), Identity: strings.Repeat("b", 64), Directory: false, Advertise: true},
	}
	ok := m.saveRoutes(routes)
	m.sharing.host.InviteFull()
	m.mu.Unlock()
	if !ok {
		t.Fatal("could not persist direct consent")
	}
	next := reopenPool(t, m)
	next.mu.Lock()
	defer next.mu.Unlock()
	d := &next.sharing
	if d.host.Code != "" || len(d.host.Devices()) != 0 || d.host.NearbyAddress() != "" || d.shareDirectory || !d.announceMobile || d.jobs[0] == nil || d.jobs[1] == nil {
		t.Fatal("unsafe startup")
	}
	next.stopDirect(0)
	if d.pool.Direct[0] != nil || d.pool.Direct[1] == nil || d.jobs[0] != nil || d.jobs[1] == nil {
		t.Fatal("did not stop only LAN")
	}
	d.announceMobile = false
	next.saveTailOptions()
	var stored config
	if d.pool.store.Load("config", &stored) != nil || stored.Direct[1] == nil || stored.Direct[1].Advertise || stored.Direct[0] != nil {
		t.Fatal("privacy choice not persisted")
	}
	next.setRemember(false)
	if next.SharedProject() != "" || d.jobs[1] != nil || d.pool.hasDirect() {
		t.Fatal("stale startup consent")
	}
	next.stopSharing()
}
