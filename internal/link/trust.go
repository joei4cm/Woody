package link

import (
	"encoding/json"
	"time"
)

// Execution and recovery share a deadline. A retry must not renew it.
const TaskWindow = 48 * time.Hour
const TemporaryGrant = 48 * time.Hour

var permanent = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

func Trusted(until time.Time) bool { return until.Equal(permanent) }

// The host stores only a verifier. Trust duration is a local invitation
// property and can never be requested by a remote client.
type TrustedDevice struct {
	Name     string
	Full     bool
	Digest   [32]byte
	LastSeen time.Time
}

func (h *Host) InviteTrusted(full bool) {
	h.Invite(full)
	h.full, h.trusted = full, true
}
func (h *Host) RestoreTrusted(records []TrustedDevice) {
	for _, r := range records {
		h.devices = append(h.devices, &Device{Name: r.Name, Full: r.Full, Control: r.Full, Expires: permanent, LastSeen: r.LastSeen, digest: r.Digest})
	}
}
func (h *Host) persist() error {
	if h.SaveTrusted == nil {
		return ErrAccess
	}
	var records []TrustedDevice
	for _, d := range h.devices {
		if !d.revoked && Trusted(d.Expires) {
			records = append(records, TrustedDevice{d.Name, d.Full, d.digest, d.LastSeen})
		}
	}
	return h.SaveTrusted(records)
}

// EncodeCredentials is exclusively for an OS credential vault. Client
// itself must remain safe to marshal into ordinary application state.
type credential struct{ Endpoint, Token string }

func EncodeCredentials(clients []Client) []byte {
	var list []credential
	for _, c := range clients {
		if Trusted(c.Expires) {
			list = append(list, credential{c.Endpoint, c.token})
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
		if err != nil || base != v.Endpoint || len(v.Token) != 26 || seen[base] {
			return nil, ErrAccess
		}
		seen[base] = true
		clients = append(clients, Client{base, permanent, v.Token})
	}
	return clients, nil
}
