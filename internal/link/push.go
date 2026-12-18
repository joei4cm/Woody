package link

import (
	"context"
	"crypto/sha256"
	"encoding/base32"
	"regexp"
	"time"
)

// A route is an opaque hint, never accepted as a capability by the host.
func route(token string) string {
	hash := sha256.Sum256([]byte("woody/push/v1\x00" + token))
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(hash[:16])
}
func (c Client) PushRoute() string { return route(c.token) }

type Subscription struct {
	Platform, Token, Language string
}
type PushStatus struct {
	APNs, FCM bool
	Platform  string `json:",omitempty"`
	Failed    bool   `json:",omitempty"`
}

func (s PushStatus) Supports(platform string) bool {
	return platform == "apns" && s.APNs || platform == "fcm" && s.FCM
}

var appleToken = regexp.MustCompile("^[a-f0-9]{64,256}$")
var firebaseToken = regexp.MustCompile("^[A-Za-z0-9_:-]{24,}$")
var language = regexp.MustCompile("^[A-Za-z-]{2,16}$")

func (s Subscription) Valid() bool {
	return language.MatchString(s.Language) && (s.Platform == "apns" && appleToken.MatchString(s.Token) && len(s.Token)%2 == 0 || s.Platform == "fcm" && len(s.Token) <= 2048 && firebaseToken.MatchString(s.Token))
}
func (c Client) SetPush(ctx context.Context, s Subscription) error {
	return request(ctx, c.Endpoint, "push", c.token, s, nil)
}

// Device identifiers and tokens must never appear in a snapshot. Only the
// owner can change the registration attached to their own grant.
func (h *Host) pushStatus(d *Device) PushStatus {
	s := h.Push
	s.Platform = d.subscription.Platform
	s.Failed = d.pushFailed
	return s
}
func (h *Host) setPush(d *Device, s Subscription, token string) int {
	if !d.Full || !d.Control || !Trusted(d.Expires) {
		return 403
	}
	if s != (Subscription{}) && (!s.Valid() || !h.Push.Supports(s.Platform)) {
		return 400
	}
	// A cold launch refreshes the current token. Repeating a registration
	// must not cancel another notification already on its way.
	if d.subscription == s && !d.pushFailed {
		return 204
	}
	old, prev := d.subscription, d.route
	d.route, d.subscription = route(token), s
	if err := h.persist(); err != nil {
		d.route, d.subscription = prev, old
		return 503
	}
	d.cancelPush()
	d.pushFailed = false
	h.notify()
	return 204
}
func (d *Device) cancelPush() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
}

type Delivery struct {
	Subscription
	Route   string
	Context context.Context
	device  *Device
}

func (d Delivery) Owner() *Device { return d.device }
func (h *Host) Deliveries() []Delivery {
	var out []Delivery
	for _, d := range h.Devices() {
		if d.revoked || !d.Full || !d.Control || !Trusted(d.Expires) || !d.subscription.Valid() || !h.Push.Supports(d.subscription.Platform) {
			continue
		}
		if d.cancel == nil {
			d.ctx, d.cancel = context.WithCancel(context.Background())
		}
		out = append(out, Delivery{d.subscription, d.route, d.ctx, d})
	}
	return out
}

// Ignore late receipts for a revoked or rotated registration.
func (h *Host) PushResult(out Delivery, failed, invalid bool) {
	d := out.device
	if h.closed || d == nil || out.Context.Err() != nil || d.ctx != out.Context {
		return
	}
	d.pushFailed = failed
	if invalid {
		d.cancelPush()
		d.subscription = Subscription{}
		if err := h.persist(); err != nil {
			d.pushFailed = true
		}
	}
	h.notify()
}

func (a Alert) Expires() time.Time {
	if a.State == "approval" {
		return a.When.Add(2 * time.Minute)
	}
	return a.When.Add(12 * time.Hour)
}
