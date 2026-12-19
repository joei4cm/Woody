package companion

import (
	"errors"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"woody/internal/link"
	"woody/internal/locale"
)

type Vault interface {
	Get(string) ([]byte, error)
	Set(string, []byte) error
	Delete(string) error
}
type credentials struct {
	preferred *host
	serial    sync.Mutex
	vault     Vault
	problem   string
}

const hostKey = "trusted-hosts-v1"
const vaultError = "无法访问系统凭据库，请在主机核对授权。"

// RestoreTrusted runs once before the first frame. A locked vault must
// never be overwritten with an empty or partial set of hosts.
func (m *Model) RestoreTrusted(v Vault) {
	m.mu.Lock()
	m.waiting = true
	m.mobile.restoring = true
	m.mu.Unlock()
	go func() {
		data, err := v.Get(hostKey)
		var clients []link.Client
		if errors.Is(err, mygo.ErrSecretNotFound) {
			err = nil
		} else if err == nil {
			clients, err = link.DecodeCredentials(data)
		}
		m.mu.Lock()
		m.waiting = false
		m.mobile.restoring = false
		if err == nil {
			m.credentials.vault = v
			for _, c := range clients {
				m.hosts = append(m.hosts, &host{client: c, pushEnabled: c.PushEnabled()})
			}
			if len(m.hosts) > 0 {
				m.credentials.preferred = m.hosts[0]
				m.selectHost(m.hosts[0])
			}
		} else {
			m.credentials.problem = vaultError
		}
		m.resolveTap()
		m.mu.Unlock()
		m.refresh()
	}()
}

// Serialize vault writes, taking the latest model after entering the
// queue. A slow save can never follow and undo a later disconnect.
func (m *Model) saveTrusted() {
	c := &m.credentials
	if c.vault == nil {
		c.problem = vaultError
		return
	}
	go func() {
		c.serial.Lock()
		defer c.serial.Unlock()
		m.mu.Lock()
		// Keep the last selected trusted host first inside the vault. No host
		// address or device identifier needs to go in the appearance file.
		var clients []link.Client
		if h := c.preferred; h != nil && !h.expired {
			clients = append(clients, h.client.WithPush(h.pushEnabled))
		}
		for _, h := range m.hosts {
			if !h.expired && h != c.preferred {
				clients = append(clients, h.client.WithPush(h.pushEnabled))
			}
		}
		m.mu.Unlock()
		data := link.EncodeCredentials(clients)
		var err error
		if len(data) == 0 {
			err = c.vault.Delete(hostKey)
		} else {
			err = c.vault.Set(hostKey, data)
		}
		m.mu.Lock()
		c.problem = ""
		if err != nil {
			c.problem = vaultError
		}
		m.mu.Unlock()
		m.refresh()
	}()
}

func expiry(c *ui.Context, t time.Time) string {
	if link.Trusted(t) {
		return locale.T(c, "信任至撤销")
	}
	return t.Local().Format("01-02 15:04")
}
func (m *Model) showTrust(c *ui.Context, h *host) {
	if !h.client.Expires.IsZero() {
		muted(c, expiry(c, h.client.Expires))
	}
	r := h.recovery
	switch {
	case r.failed || r.blocked:
		ui.Text(c, locale.T(c, "无法保存接续进度")).TextColor(c.Theme().Danger).FontSize(13)
	case r.partial:
		muted(c, locale.T(c, "部分内容无法恢复，请核对原设备"))
	case r.restored:
		muted(c, locale.T(c, "已恢复接续进度"))
	case r.store != nil:
		muted(c, locale.T(c, "接续进度自动加密保存"))
	}
	if link.Trusted(h.client.Expires) && m.credentials.problem != "" {
		ui.Text(c, locale.T(c, m.credentials.problem)).FontSize(13).TextColor(c.Theme().Danger)
	}
}
