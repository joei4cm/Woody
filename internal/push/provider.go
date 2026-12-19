// Package push delivers only opaque wake-up hints. Provider signing
// credentials and OAuth tokens never leave the host process.
package push

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"woody/internal/link"
)

const oauthURL = "https://oauth2.googleapis.com/token"
const scope = "https://www.googleapis.com/auth/firebase.messaging"

var errConfig = errors.New("invalid or unreadable push credentials")
var errProvider = errors.New("push unavailable")
var identifier = regexp.MustCompile("^[a-zA-Z0-9._-]{1,128}$")

type appleConfig struct {
	KeyID       string `json:"key_id"`
	Team        string `json:"team_id"`
	Bundle      string `json:"bundle_id"`
	Environment string `json:"environment"`
}
type googleConfig struct {
	Project string `json:"project_id"`
	Email   string `json:"client_email"`
	Key     string `json:"private_key"`
}
type provider struct {
	mu                         sync.Mutex
	url, issuer, keyID, bundle string
	apple                      *ecdsa.PrivateKey
	google                     *rsa.PrivateKey
	token                      string
	refresh                    time.Time
}
type Sender struct {
	apns, fcm *provider
	client    *http.Client
}

func read(dir, file string) ([]byte, error) {
	path := filepath.Join(dir, file)
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > 64<<10 || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil, errConfig
	}
	return os.ReadFile(path)
}
func key(data []byte) any {
	b, _ := pem.Decode(data)
	if b == nil {
		return nil
	}
	k, _ := x509.ParsePKCS8PrivateKey(b.Bytes)
	return k
}
func apple(dir string) (*provider, error) {
	data, e := read(dir, "apns.json")
	if e != nil {
		return nil, e
	}
	var a appleConfig
	if json.Unmarshal(data, &a) != nil || !identifier.MatchString(a.Bundle) || !identifier.MatchString(a.Team) || !identifier.MatchString(a.KeyID) {
		return nil, errConfig
	}
	base := "https://api.push.apple.com"
	switch a.Environment {
	case "sandbox":
		base = "https://api.sandbox.push.apple.com"
	case "production":
	default:
		return nil, errConfig
	}
	raw, e := read(dir, "apns.p8")
	k, ok := key(raw).(*ecdsa.PrivateKey)
	if e != nil || !ok || k.Curve != elliptic.P256() {
		return nil, errConfig
	}
	return &provider{apple: k, url: base + "/3/device/", issuer: a.Team, keyID: a.KeyID, bundle: a.Bundle}, nil
}
func google(dir string) (*provider, error) {
	data, e := read(dir, "fcm.json")
	if e != nil {
		return nil, e
	}
	var g googleConfig
	if json.Unmarshal(data, &g) != nil || !identifier.MatchString(g.Project) || !strings.HasSuffix(g.Email, ".gserviceaccount.com") {
		return nil, errConfig
	}
	k, ok := key([]byte(g.Key)).(*rsa.PrivateKey)
	if !ok || k.N.BitLen() < 2048 {
		return nil, errConfig
	}
	// Never follow token_uri or a project-supplied endpoint.
	return &provider{google: k, issuer: g.Email, url: "https://fcm.googleapis.com/v1/projects/" + g.Project + "/messages:send"}, nil
}

// A missing provider is normal. One bad configuration never disables the other.
func Open(dir string) (*Sender, error) {
	a, ae := apple(dir)
	g, ge := google(dir)
	s := &Sender{apns: a, fcm: g, client: &http.Client{
		Timeout: 10 * time.Second, Transport: &http.Transport{ForceAttemptHTTP2: true, IdleConnTimeout: 90 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	if ae != nil && !os.IsNotExist(ae) || ge != nil && !os.IsNotExist(ge) {
		return s, errConfig
	}
	return s, nil
}
func (s *Sender) Status() link.PushStatus {
	return link.PushStatus{APNs: s.apns != nil, FCM: s.fcm != nil}
}

type object = map[string]any

var encode = base64.RawURLEncoding.EncodeToString

func segment(v object) string { b, _ := json.Marshal(v); return encode(b) }
func (p *provider) assertion(now int64) (string, error) {
	header := object{"alg": "ES256", "kid": p.keyID}
	claims := object{"iss": p.issuer, "iat": now}
	if p.google != nil {
		header = object{"alg": "RS256", "typ": "JWT"}
		claims["aud"], claims["exp"], claims["scope"] = oauthURL, now+3600, scope
	}
	msg := segment(header) + "." + segment(claims)
	digest := sha256.Sum256([]byte(msg))
	if p.apple != nil {
		r, s, e := ecdsa.Sign(rand.Reader, p.apple, digest[:])
		if e != nil {
			return "", errProvider
		}
		sig := make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
		return msg + "." + encode(sig), nil
	}
	sig, e := rsa.SignPKCS1v15(rand.Reader, p.google, crypto.SHA256, digest[:])
	if e != nil {
		return "", errProvider
	}
	return msg + "." + encode(sig), nil
}
func (p *provider) bearer(ctx context.Context, c *http.Client) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if now.Before(p.refresh) {
		return p.token, nil
	}
	jwt, e := p.assertion(now.Unix())
	if e != nil {
		return "", e
	}
	if p.apple != nil {
		p.token, p.refresh = jwt, now.Add(45*time.Minute)
		return jwt, nil
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {jwt}}
	req, e := http.NewRequestWithContext(ctx, "POST", oauthURL, strings.NewReader(form.Encode()))
	if e != nil {
		return "", errProvider
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, e := c.Do(req)
	if e != nil {
		return "", errProvider
	}
	defer resp.Body.Close()
	var grant struct {
		Token    string `json:"access_token"`
		Lifetime int    `json:"expires_in"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&grant) != nil || grant.Token == "" || grant.Lifetime < 60 || grant.Lifetime > 3600 {
		return "", errProvider
	}
	p.token, p.refresh = grant.Token, now.Add(time.Duration(grant.Lifetime-60)*time.Second)
	return p.token, nil
}

var ErrUnregistered = errors.New("push registration expired")

func (s *Sender) Send(ctx context.Context, d link.Delivery, a link.Alert, body string) error {
	if !d.Valid() || !s.Status().Supports(d.Platform) {
		return errConfig
	}
	p := s.fcm
	if d.Platform == "apns" {
		p = s.apns
	}
	ctx, cancel := context.WithDeadline(ctx, a.Expires())
	defer cancel()
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		retry, e := s.once(ctx, p, d, a, body)
		if e == nil || retry == 0 || attempt == 2 {
			return e
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(max(retry, time.Second<<attempt)):
		}
	}
	return errProvider
}
func (s *Sender) once(ctx context.Context, p *provider, d link.Delivery, a link.Alert, body string) (time.Duration, error) {
	token, e := p.bearer(ctx, s.client)
	if e != nil {
		return time.Second, e
	}
	expires := a.Expires()
	if until, ok := ctx.Deadline(); ok && until.Before(expires) {
		expires = until
	}
	target := p.url
	hint := object{"woody_alert": a.ID, "woody_route": d.Route}
	alert := object{"title": "Bullseye", "body": body}
	var payload object
	if p.apple != nil {
		target += d.Token
		hint["aps"] = object{"alert": alert, "sound": "default", "thread-id": "woody"}
		payload = hint
	} else {
		ttl := strconv.Itoa(max(0, int(time.Until(expires).Seconds()))) + "s"
		payload = object{"message": object{"token": d.Token, "notification": alert, "data": hint,
			"android": object{"priority": "HIGH", "ttl": ttl, "notification": object{"tag": a.ID, "sound": "default", "visibility": "PRIVATE"}}}}
	}
	data, _ := json.Marshal(payload)
	req, e := http.NewRequestWithContext(ctx, "POST", target, strings.NewReader(string(data)))
	if e != nil {
		return 0, errConfig
	}
	req.Header.Set("Content-Type", "application/json")
	if p.apple != nil {
		req.Header.Set("authorization", "bearer "+token)
		req.Header.Set("apns-topic", p.bundle)
		req.Header.Set("apns-push-type", "alert")
		req.Header.Set("apns-priority", "10")
		req.Header.Set("apns-expiration", strconv.FormatInt(expires.Unix(), 10))
		req.Header.Set("apns-collapse-id", a.ID)
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, e := s.client.Do(req)
	if e != nil {
		return time.Second, errProvider
	}
	defer resp.Body.Close()
	data, _ = io.ReadAll(io.LimitReader(resp.Body, 16384))
	if resp.StatusCode == 200 {
		return 0, nil
	}
	var failure struct {
		Reason string
		Error  struct{ Details []struct{ ErrorCode string } }
	}
	_ = json.Unmarshal(data, &failure)
	if p.apple != nil && (resp.StatusCode == 410 || failure.Reason == "BadDeviceToken") {
		return 0, ErrUnregistered
	}
	for _, detail := range failure.Error.Details {
		if p.google != nil && detail.ErrorCode == "UNREGISTERED" {
			return 0, ErrUnregistered
		}
	}
	if resp.StatusCode == 401 || failure.Reason == "ExpiredProviderToken" {
		p.mu.Lock()
		if p.token == token {
			p.refresh = time.Time{}
		}
		p.mu.Unlock()
		return time.Second, errProvider
	}
	if resp.StatusCode == 429 || resp.StatusCode >= 500 {
		delay := time.Second
		if resp.StatusCode == 429 {
			delay = time.Minute
		}
		v := resp.Header.Get("Retry-After")
		if n, err := strconv.ParseUint(v, 10, 32); err == nil {
			delay = max(delay, time.Duration(n)*time.Second)
		} else if t, err := http.ParseTime(v); err == nil {
			delay = max(delay, time.Until(t))
		}
		return delay, errProvider
	}
	return 0, errProvider
}
