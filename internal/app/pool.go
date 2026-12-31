package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"woody/internal/fleet"
	"woody/internal/link"
)

// This grant belongs to two projects, not to a phone. Only an explicit
// full-access action on each host creates it. Pairing alone never links two hosts.
type trust struct {
	Lending, Grant, Binding, Epoch string `json:",omitempty"`
	Node, Name, Endpoint           string
	Until                          time.Time
}
type config struct {
	Paused    bool `json:",omitempty"`
	Direct    [2]*directRoute
	ResumeKey []byte `json:",omitempty"`
	Trusted   []link.TrustedDevice
	Key       ed25519.PrivateKey
	Port      string
	Links     map[string]trust
}
type pool struct {
	config
	store    *fleet.Store
	ctx      context.Context
	stop     context.CancelFunc
	closing  bool
	warning  string
	status   map[string]link.Machine
	reserved map[string]string
	used     map[string]int
	inbox    map[string]*received
	active   map[string]context.CancelFunc
	queue    *journal
}

func (m *Model) poolDir() string {
	return fleet.Path(filepath.Dir(m.appearancePath), m.repoPath)
}

// Resume only an explicitly linked project already in the local registry.
// An explicit --repo always wins. Never take a checkout path from a peer.
func (m *Model) SharedProject() string {
	var newest time.Time
	var project string
	for _, entry := range m.projects {
		path, err := filepath.Abs(entry.RootPath)
		if err != nil {
			continue
		}
		dir := fleet.Path(filepath.Dir(m.appearancePath), path)
		stat, e := os.Stat(filepath.Join(dir, "config.json"))
		if e != nil || !stat.ModTime().After(newest) {
			continue
		}
		store, e := fleet.Open(dir)
		var c config
		if e != nil || store.Load("config", &c) != nil || c.Paused {
			continue
		}
		if len(c.Trusted) > 0 || c.hasDirect() {
			project, newest = path, stat.ModTime()
			continue
		}
		for _, t := range c.Links {
			if time.Now().Before(t.Until) {
				project = path
				newest = stat.ModTime()
				break
			}
		}
	}
	return project
}
func (m *Model) restorePool() {
	if m.opening || m.scanning || m.sharing.host != nil || m.repoPath == "" || m.appearancePath == "" {
		return
	}
	dir := m.poolDir()
	if _, e := os.Stat(filepath.Join(dir, "config.json")); e != nil {
		return
	}
	store, e := fleet.Open(dir)
	var c config
	if e != nil || store.Load("config", &c) != nil || len(c.Key) != ed25519.PrivateKeySize || !slices.Equal(ed25519.NewKeyFromSeed(c.Key.Seed()), c.Key) {
		return
	}
	for k, v := range c.Links {
		if !time.Now().Before(v.Until) {
			delete(c.Links, k)
		}
	}
	if len(c.Links) == 0 && len(c.Trusted) == 0 && !c.hasDirect() {
		store.Drop("config")
		return
	}
	m.listen(c.Port, c.Key)
	if m.sharing.host == nil {
		return
	}
	if c.Paused {
		c.Paused = false
		if store.Save("config", c) != nil {
			m.stopSharing()
			m.sharing.problem = "无法保存设置"
			return
		}
	}
	m.sharing.host.RestoreTrusted(c.Trusted)
	defer m.wakeDirector()
	p := m.newPool(c, store)
	if e := store.Load("inbox", &p.inbox); e != nil && !os.IsNotExist(e) {
		p.warning = "请重新核对任务"
		p.inbox = nil
	}
	var interrupted []string
	for _, r := range p.inbox {
		if r.Result.State == "running" {
			r.Result.State = "interrupted"
			interrupted = append(interrupted, r.Job.ID)
		}
	}
	if len(interrupted) > 0 {
		if p.store.Save("inbox", p.inbox) != nil {
			p.warning = errInterrupted.Error()
		}
		for _, id := range interrupted {
			m.publishAlert(link.Alert{State: "interrupted", Task: id, Peer: true}, nil)
		}
	}
	m.recoverQueue(p)
	if len(c.ResumeKey) == 0 && hasTrustedEditor(c.Trusted) {
		if m.saveTrusted(c.Trusted) != nil {
			return
		}
	}
	m.loadContinuity(p)
	m.restoreDirect(p)
}
func (m *Model) newPool(c config, store *fleet.Store) *pool {
	ctx, stop := context.WithCancel(context.Background())
	p := &pool{config: c, store: store, ctx: ctx, stop: stop, status: map[string]link.Machine{}, reserved: map[string]string{}, used: map[string]int{}, inbox: map[string]*received{}, active: map[string]context.CancelFunc{}}
	m.sharing.pool = p
	m.sharing.host.Key = c.Key
	m.sharing.host.Pool = func(ctx context.Context, sender string, q link.Query) (link.Reply, error) {
		return m.servePeer(ctx, p, sender, q)
	}
	go m.discoverPool(p)
	return p
}
func (m *Model) poolAction(d *link.Device, q link.GitHubRequest) error {
	if q.Revision != m.sharing.node || !nodeKey.MatchString(q.Base) || q.Base == m.sharing.node {
		return changed
	}
	p := m.sharing.pool
	switch q.Action {
	case "pool-remove":
		if p == nil {
			return changed
		}
		return m.unlink(p, q.Base)
	case "pool-join", "pool-allow":
	default:
		return changed
	}
	if len(q.Title) > 120 || q.Title == "" || scrub(q.Title) != q.Title || strings.ContainsAny(q.Title, "\n\r") {
		return changed
	}
	t := trust{Node: q.Base, Name: q.Title, Until: d.Expires}
	if q.Action == "pool-join" {
		address, e := link.Endpoint(q.Body)
		if e != nil {
			return changed
		}
		u, _ := url.Parse(address)
		if u.Hostname() != "127.0.0.1" && !strings.HasSuffix(u.Hostname(), ".ts.net") {
			return changed
		}
		t.Endpoint = address
		t.Epoch = rand.Text()
	}
	var err error
	p, err = m.ensurePool()
	if err != nil {
		return err
	}
	if len(p.Links) >= 16 || p.Links[t.Node].Node != "" {
		return changed
	}
	p.Links[t.Node] = t
	if e := p.store.Save("config", p.config); e != nil {
		delete(p.Links, t.Node)
		return fleet.ErrStore
	}
	if t.Endpoint != "" {
		go m.probe(p, t)
	}
	return nil
}
func (m *Model) unlink(p *pool, node string) error {
	t, ok := p.Links[node]
	if !ok {
		return changed
	}
	delete(p.Links, node)
	if e := p.store.Save("config", p.config); e != nil {
		p.Links[node] = t
		return fleet.ErrStore
	}
	delete(p.status, node)
	if t.Endpoint != "" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = link.Direct(ctx, t.Endpoint, t.Node, p.Key, link.Query{Op: "unlink"})
		}()
	}
	for id, r := range p.inbox {
		if r.From == node {
			if stop := p.active[id]; stop != nil {
				stop()
			}
		}
	}
	return nil
}
func (m *Model) discoverPool(p *pool) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		m.mu.Lock()
		if m.sharing.pool != p || p.closing {
			m.mu.Unlock()
			return
		}
		for k, t := range p.Links {
			if time.Now().After(t.Until) {
				_ = m.unlink(p, k)
				continue
			}
			if t.Endpoint != "" {
				go m.probe(p, t)
			}
		}
		m.mu.Unlock()
		select {
		case <-p.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (m *Model) probe(p *pool, t trust) {
	v, e := link.Direct(p.ctx, t.Endpoint, t.Node, p.Key, link.Query{Op: "probe", ID: "loan-v1"})
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sharing.pool != p || p.Links[t.Node] != t {
		return
	}
	info := p.status[t.Node]
	info.Online = false
	info.Ready = false
	if e == nil && v.Info != nil && v.Info.Node == t.Node && len(v.Info.Writers) <= 32 {
		info = *v.Info
		if a := info.Loan; a != nil && (!peerKey.MatchString(a.ID) || len(a.Name) > 160 || scrub(a.Name) != a.Name || strings.ContainsAny(a.Name, "\n\r")) {
			info.Loan = nil
		}
		info.Online = true
	}
	p.status[t.Node] = info
}
func (p *pool) machines() []link.Machine {
	var list []link.Machine
	for k, t := range p.Links {
		if time.Now().After(t.Until) {
			continue
		}
		v := p.status[k]
		v.Name = t.Name
		v.Node = k
		v.Until = t.Until
		v.Incoming = t.Endpoint == ""
		v.Lending = t.Lending
		if p.reserved[k] != "" {
			v.Ready = false
		}
		list = append(list, v)
	}
	slices.SortFunc(list, func(a, b link.Machine) int { return strings.Compare(a.Node, b.Node) })
	return list
}
func (p *pool) view() *link.Cluster {
	if p == nil {
		return nil
	}
	v := &link.Cluster{Nodes: p.machines(), Bytes: p.store.Size(), Warning: p.warning}
	v.Tasks = p.activities()
	return v
}

// Workspace navigation needs only live jobs, never an artifact store scan.
func (p *pool) activities() []link.Activity {
	if p == nil {
		return nil
	}
	var tasks []link.Activity
	if p.queue != nil {
		tasks = p.queue.activities()
	}
	for _, r := range p.inbox {
		if (r.Result.State == "running" || r.Result.State == "interrupted") && time.Now().Before(r.Until) && time.Now().Before(p.Links[r.From].Until) {
			a := link.Activity{ID: r.Job.ID, Name: p.Links[r.From].Name, Scope: r.Job.Scope, Member: r.Job.Member, State: r.Result.State}
			if r.Result.State == "interrupted" {
				a.Retry = r.Job.Mode != "loan"
				a.Goal = limited(r.Job.Goal, 500)
			}
			tasks = append(tasks, a)
		}
	}
	return tasks
}

var errInterrupted = errors.New("请重新核对任务")

func (m *Model) ensurePool() (*pool, error) {
	p := m.sharing.pool
	if p == nil {
		dir := m.poolDir()
		if m.appearancePath == "" || strings.HasPrefix(dir, m.repoPath+string(filepath.Separator)) {
			return nil, changed
		}
		s, e := fleet.Open(dir)
		if e != nil {
			return nil, fleet.ErrStore
		}
		u, _ := url.Parse(m.sharing.host.Address)
		p = m.newPool(config{Key: m.sharing.signer, Port: u.Port(), Links: map[string]trust{}}, s)
	}

	return p, nil
}
func (m *Model) saveTrusted(records []link.TrustedDevice) error {
	p, err := m.ensurePool()
	if err == nil {
		c := p.config
		c.Trusted = records
		if !hasTrustedEditor(records) {
			c.ResumeKey = nil
		} else if len(c.ResumeKey) == 0 {
			c.ResumeKey = make([]byte, 32)
			rand.Read(c.ResumeKey)
		}
		if err = p.store.Save("config", c); err == nil {
			p.config = c
			if len(c.ResumeKey) == 0 {
				// No trusted editor remains. A later pairing gets a fresh key.
				if l := &m.sharing.live; l.store != nil {
					_ = l.forget()
				}
				m.closeContinuity(false)
			} else if m.sharing.resume.store == nil {
				m.openContinuity(p)
				m.scheduleContinuity()
			} else {
				m.saveContinuity()
			}
			if m.sharing.problem == "无法保存设置" {
				m.sharing.problem = ""
			}
			return nil
		}
	}
	m.sharing.problem = "无法保存设置"
	return err
}
