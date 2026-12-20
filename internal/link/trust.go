package link

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"woody/internal/resume"
)

// Execution and recovery share a deadline. A retry must not renew it.
const TaskWindow = 48 * time.Hour
const TemporaryGrant = 48 * time.Hour

var permanent = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

func Trusted(until time.Time) bool { return until.Equal(permanent) }

// Only a verifier of the access credential is kept. The optional push token
// is a delivery address. Trust duration is a local invitation
// property and can never be requested by a remote client.
type TrustedDevice struct {
	Receipt   Receipt
	DisplayID string `json:",omitempty"`
	Push      Subscription
	Route     string
	Name      string
	Full      bool
	Digest    [32]byte
	LastSeen  time.Time
}

func (h *Host) InviteTrusted(full bool) {
	h.Invite(full)
	h.full, h.trusted = full, true
}
func (h *Host) RestoreTrusted(records []TrustedDevice) {
	for _, r := range records {
		h.devices = append(h.devices, &Device{receipt: r.Receipt, displayID: r.DisplayID, subscription: r.Push, route: r.Route, Name: r.Name, Full: r.Full, Control: r.Full, Expires: permanent, LastSeen: r.LastSeen, digest: r.Digest})
	}
}
func (h *Host) persist() error {
	if h.SaveTrusted == nil {
		return ErrAccess
	}
	var records []TrustedDevice
	for _, d := range h.devices {
		if !d.revoked && Trusted(d.Expires) {
			records = append(records, TrustedDevice{Receipt: d.receipt, DisplayID: d.DisplayID(), Push: d.subscription, Route: d.route, Name: d.Name, Full: d.Full, Digest: d.digest, LastSeen: d.LastSeen})
		}
	}
	return h.SaveTrusted(records)
}

// EncodeCredentials is exclusively for an OS credential vault. Client
// itself must remain safe to marshal into ordinary application state.
type credential struct {
	Endpoint, Token string
	Pin             string `json:",omitempty"`
	Paths           *Paths `json:",omitempty"`
	Push            bool   `json:",omitempty"`
}

func (c Client) WithPush(enabled bool) Client { c.optedIn = enabled; return c }
func (c Client) PushEnabled() bool            { return c.optedIn }

func EncodeCredentials(clients []Client) []byte {
	var list []credential
	for _, c := range clients {
		if Trusted(c.Expires) {
			v := credential{Endpoint: c.Endpoint, Token: c.token, Pin: c.pin, Push: c.optedIn}
			if p := c.Routes(); p.valid() {
				v.Paths = &p
			}
			list = append(list, v)
		}
	}
	if len(list) == 0 {
		return nil
	}
	data, _ := json.Marshal(list)
	return data
}
func DecodeCredentials(data []byte) ([]Client, error) {
	var list []credential
	if json.Unmarshal(data, &list) != nil {
		return nil, ErrAccess
	}
	var clients []Client
	seen := map[string]bool{}
	for _, v := range list {
		base, err := Endpoint(v.Endpoint)
		if err != nil || base != v.Endpoint || DirectAddress(base) && v.Pin == "" || len(v.Token) != 26 || seen[base] {
			return nil, ErrAccess
		}
		seen[base] = true
		c := Client{Endpoint: base, Expires: permanent, token: v.Token, optedIn: v.Push, pin: v.Pin}
		if v.Pin != "" {
			if b, err := hex.DecodeString(v.Pin); err != nil || len(b) != 32 || !DirectAddress(base) {
				return nil, ErrAccess
			}
			c.httpClient = directHTTP(v.Pin, false)
		}
		if v.Paths != nil && (!v.Paths.valid() || v.Pin != "" && v.Pin != v.Paths.Pin || !strings.HasPrefix(base, "https://")) {
			return nil, ErrAccess
		}
		c.initRoutes(v.Paths)
		clients = append(clients, c)
	}
	return clients, nil
}

// ContinuityID binds host-side state to a grant, not the device's editable
// display name or position in the pairing list. Never sent over the wire.
func (d *Device) ContinuityID() string {
	if !d.CanReceiveDraft() || !Trusted(d.Expires) {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(append([]byte("woody/grant/v1/"), d.digest[:]...)))
}

// LocalStore uses a separate key for each credential and host identity.
// Re-pairing at the same endpoint cannot reopen a revoked device's drafts.
func (c Client) LocalStore(dir string) (*resume.Store, error) {
	if !Trusted(c.Expires) || dir == "" {
		return nil, ErrAccess
	}
	return resume.New(dir, "companion/"+c.Endpoint, []byte(c.token))
}
