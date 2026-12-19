package companion

import (
	"context"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/camera"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/ui"

	"woody/internal/link"
)

type pairingFlow struct {
	window                                      *mygo.Window
	search                                      func(context.Context, func(string))
	stopSearch, stopCheck                       context.CancelFunc
	results                                     []string
	searched, manual, scanning, asking, granted bool
	serial                                      uint64
	camera                                      *camera.Camera
	preview                                     *link.Preview
}

func (m *Model) EnableJoining(w *mygo.Window) {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		m.join.window = w
	}
}

func (m *Model) stopSearch() {
	j := &m.join
	if j.stopSearch != nil {
		j.stopSearch()
		j.stopSearch = nil
	}
}
func (m *Model) cancelJoin() {
	j := &m.join
	m.stopSearch()
	j.serial++
	if j.stopCheck != nil {
		j.stopCheck()
		j.stopCheck = nil
	}
	if j.camera != nil {
		j.camera.Destroy()
		j.camera = nil
	}
	j.scanning, j.asking, j.granted = false, false, false
	j.preview = nil
	m.inviteAddress, m.code, m.problem = "", "", ""
}

func (m *Model) discover() {
	j := &m.join
	m.stopSearch()
	m.problem = ""
	j.results = nil
	j.searched = true
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	j.stopSearch = cancel
	j.serial++
	id, search := j.serial, j.search
	go func() {
		defer cancel()
		search(ctx, func(address string) {
			if !link.DirectAddress(address) {
				return
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if j.serial != id || ctx.Err() != nil || len(j.results) >= 12 || slices.Contains(j.results, address) {
				return
			}
			for _, h := range m.hosts {
				if h.client.Endpoint == address {
					return
				}
			}
			j.results = append(j.results, address)
			m.refresh()
		})
		m.mu.Lock()
		if j.serial == id {
			j.stopSearch = nil
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

// Request the permission before creating the native surface. The permission
// sheet may briefly deactivate the app. Only open the camera on an active frame.
func (m *Model) scan() {
	m.cancelJoin()
	j := &m.join
	j.asking, j.scanning = true, true
	id := j.serial
	go func() {
		state, err := permissionflow.Request(context.Background(), permissionflow.Camera)
		m.mu.Lock()
		if id == j.serial && j.asking {
			j.asking = false
			j.granted = err == nil && state == permissionflow.Granted
			if !j.granted {
				j.scanning = false
				m.problem = "相机不可用，请检查权限或手动输入"
			}
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

func (m *Model) scanResult(id uint64, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.pairing || m.suspended || !m.join.scanning || m.join.serial != id {
		return
	}
	address, code, ok := link.ParseInvitation(text)
	if !ok {
		m.problem = "配对信息无效或主机地址不匹配"
	} else {
		m.cancelJoin()
		m.endpoint, m.inviteAddress, m.code = address, address, code
		m.pair()
	}
	m.refresh()
}

func (m *Model) cameraPage(c *ui.Context) {
	j := &m.join
	if j.granted && j.camera == nil {
		id := j.serial
		cam, err := camera.New(j.window, camera.Options{OnCode: func(code camera.Code) { m.scanResult(id, code.Text) }})
		if err != nil {
			m.cancelJoin()
			m.problem = "相机不可用，请检查权限或手动输入"
			c.After(0)
			return
		}
		j.camera = cam
	}
	m.cameraContent(c)
}

func (m *Model) pair() {
	if m.waiting || m.join.stopCheck != nil || !m.pairing {
		return
	}
	base, e := link.Endpoint(m.endpoint)
	if m.inviteAddress != "" && base != m.inviteAddress {
		m.cancelJoin()
		m.problem = "配对信息无效或主机地址不匹配"
		return
	}
	if e != nil {
		m.problem = e.Error()
		return
	}
	for _, h := range m.hosts {
		if h.client.Endpoint == base {
			m.cancelJoin()
			m.problem = "已添加此主机，请先断开旧连接"
			return
		}
	}
	m.stopSearch()
	j := &m.join
	j.serial++
	id := j.serial
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	j.stopCheck = cancel
	m.endpoint = base
	code := m.code
	m.code, m.problem, m.inviteAddress = "", "", ""
	go func() {
		defer cancel()
		p, err := link.Inspect(ctx, base, code)
		m.mu.Lock()
		if j.serial == id && m.pairing && !m.suspended {
			j.stopCheck = nil
			if err != nil {
				m.problem = err.Error()
			} else {
				j.preview = &p
			}
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

func (m *Model) confirmPair() {
	if m.waiting || m.suspended || !m.pairing || m.join.preview == nil || strings.TrimSpace(m.name) == "" {
		return
	}
	p, name := *m.join.preview, m.name
	if p.Address() != m.endpoint || !time.Now().Before(p.Until) {
		m.cancelJoin()
		m.problem = link.ErrAccess.Error()
		return
	}
	m.waiting = true
	m.join.preview = nil
	go func() {
		client, err := p.Confirm(context.Background(), name)
		m.mu.Lock()
		m.waiting = false
		if err != nil {
			m.problem = err.Error()
		} else {
			h := &host{client: client, rechecking: m.suspended}
			m.hosts = append(m.hosts, h)
			m.selectHost(h)
		}
		m.mu.Unlock()
		m.refresh()
	}()
}
