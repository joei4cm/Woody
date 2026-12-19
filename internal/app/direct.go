package app

import (
	"context"
	"net/netip"
	"time"

	"woody/internal/link"
	"woody/internal/nearby"
)

// Slots are independent. A missing LAN mustn't hold up the Tailnet path.
type directRoute struct {
	IP                   netip.Addr
	Identity             string
	Advertise, Directory bool
}

func (r *directRoute) valid(slot int) bool {
	return r != nil && len(r.Identity) == 64 && link.LocalAddress(r.IP) != "" && link.TailIP(r.IP) == (slot == 1)
}
func (c config) hasDirect() bool { return c.Direct[0].valid(0) || c.Direct[1].valid(1) }

type directPanel struct {
	autoRestore, announceMobile, shareDirectory, hintFailed bool
	hints                                                   context.CancelFunc
	jobs                                                    [2]context.CancelFunc
	networksInUse                                           [2]link.Network
	unsaved                                                 [2]bool
}

func (d *directPanel) cancelSlot(slot int) {
	if cancel := d.jobs[slot]; cancel != nil {
		cancel()
		d.jobs[slot] = nil
	}
	d.unsaved[slot] = false
}
func (d *directPanel) stopNetworking() {
	for i := range d.jobs {
		d.cancelSlot(i)
	}
	if d.hints != nil {
		d.hints()
		d.hints = nil
	}
}
func (m *Model) announce() {
	d := &m.sharing
	if d.hints != nil {
		d.hints()
		d.hints = nil
	}
	d.hintFailed = false
	if !d.announceMobile || d.host.DirectEndpoint(true) == "" {
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	d.hints = stop
	go nearby.Announce(ctx, d.networksInUse[1].IP, func(ok bool) {
		m.mu.Lock()
		defer m.mu.Unlock()
		failed := !ok
		if ctx.Err() == nil && d.hintFailed != failed {
			d.hintFailed = failed
			m.poke()
		}
	})
}

// Save direct consent with the existing project key and listener port.
// Never persist invitations or convert a temporary grant into a durable one.
func (m *Model) saveRoutes(routes [2]*directRoute) bool {
	p, err := m.ensurePool()
	if err == nil {
		c := p.config
		c.Direct = routes
		if p.store.Save("config", c) == nil {
			p.config = c
			return true
		}
	}
	m.sharing.problem = "无法保存设置"
	return false
}
func (m *Model) savedRoutes() (routes [2]*directRoute) {
	if p := m.sharing.pool; p != nil {
		return p.Direct
	}
	return routes
}
func (m *Model) saveTailOptions() {
	r := m.savedRoutes()
	if r[1] != nil {
		v := *r[1]
		v.Advertise, v.Directory = m.sharing.announceMobile, m.sharing.shareDirectory
		r[1] = &v
		m.saveRoutes(r)
	}
}
func (m *Model) startDirect(n link.Network, restoring bool) bool {
	d := &m.sharing
	ad, err := d.host.StartNearby(n, d.signer)
	if err != nil {
		return false
	}
	slot := 0
	if link.TailIP(n.IP) {
		slot = 1
	}
	d.networksInUse[slot] = n
	if slot == 1 {
		d.host.AllowDirectory(d.shareDirectory)
		m.announce()
	} else {
		d.adFailed = !ad
	}
	if !restoring {
		d.networks = nil
		d.qrTail = slot == 1
		d.problem = ""
		if d.autoRestore {
			m.rememberRoute(slot)
		}
	}
	return true
}
func (m *Model) stopDirect(i int) {
	d := &m.sharing
	d.cancelSlot(i)
	d.host.StopDirect(i == 1)
	d.networksInUse[i] = link.Network{}
	if i == 1 {
		m.announce()
	} else {
		d.adFailed = false
	}
	d.networks = nil
	routes := m.savedRoutes()
	if routes[i] != nil {
		routes[i] = nil
		m.saveRoutes(routes)
	}
}
func (m *Model) setRemember(enable bool) {
	d := &m.sharing
	if !enable && m.savedRoutes() != [2]*directRoute{} && !m.saveRoutes([2]*directRoute{}) {
		return
	}
	d.autoRestore = enable
	for i, n := range d.networksInUse {
		d.cancelSlot(i)
		if enable && n.IP.IsValid() {
			m.rememberRoute(i)
		}
	}
}
func (m *Model) rememberRoute(i int) {
	d := &m.sharing
	d.cancelSlot(i)
	n := d.networksInUse[i]
	ctx, stop := context.WithCancel(context.Background())
	d.jobs[i] = stop
	go func() {
		id := nearby.NetworkID(ctx, n)
		m.mu.Lock()
		defer m.mu.Unlock()
		defer stop()
		if ctx.Err() != nil {
			return
		}
		d.jobs[i] = nil
		if id == "" {
			d.unsaved[i] = true
		} else {
			routes := m.savedRoutes()
			routes[i] = &directRoute{IP: n.IP, Identity: id, Advertise: i == 1 && d.announceMobile, Directory: i == 1 && d.shareDirectory}
			d.unsaved[i] = !m.saveRoutes(routes)
		}
		m.poke()
	}()
}

func verifiedRoute(ctx context.Context, saved directRoute, nets []link.Network, identity func(context.Context, link.Network) string) (link.Network, bool) {
	for _, n := range nets {
		if ctx.Err() != nil {
			break
		}
		if n.IP == saved.IP && saved.Identity != "" && saved.Identity == identity(ctx, n) && ctx.Err() == nil {
			return n, true
		}
	}
	return link.Network{}, false
}
func (m *Model) restoreDirect(p *pool) {
	d := &m.sharing
	for i, r := range p.Direct {
		if !r.valid(i) {
			continue
		}
		if i == 1 {
			d.shareDirectory, d.announceMobile = r.Directory, r.Advertise
		}
		ctx, stop := context.WithCancel(p.ctx)
		d.jobs[i] = stop
		go m.awaitRoute(ctx, stop, i, *r)
	}
}

// Interfaces and the VPN daemon often become ready after the desktop.
// Never substitute a different NIC, an unverified gateway or a wildcard.
func (m *Model) awaitRoute(ctx context.Context, stop context.CancelFunc, i int, saved directRoute) {
	defer stop()
	for delay := time.Second; ctx.Err() == nil; delay = min(delay*2, time.Minute) {
		n, ok := verifiedRoute(ctx, saved, link.Networks(), nearby.NetworkID)
		if ok {
			m.mu.Lock()
			if ctx.Err() != nil {
				m.mu.Unlock()
				return
			}
			started := m.startDirect(n, true)
			if started {
				m.sharing.jobs[i] = nil
				m.poke()
			}
			m.mu.Unlock()
			if started {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
