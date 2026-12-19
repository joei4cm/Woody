package link

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// A discovery record is only a routing hint. The unauthenticated exchange
// carries a random challenge, never the invitation, device name or token.
// Only the two holders of the one-time code can verify the advertised grant.
type Preview struct {
	address                string
	Full, Control, Trusted bool
	Until                  time.Time
	code, pin, scope       string
}

func (p Preview) Fingerprint() string { return p.pin }
func (p Preview) Address() string     { return p.address }

type proof struct {
	Until int64
	MAC   []byte
}

func (h *Host) scope() string {
	s := "read"
	if h.full {
		s = "full"
	} else if h.control {
		s = "control"
	}
	if h.trusted {
		s += "+trusted"
	}
	return s
}

func invitationMAC(code, nonce, pin, scope string, until int64) []byte {
	mac := hmac.New(sha256.New, []byte(code))
	fmt.Fprintf(mac, "Woody/invite/1\n%s\n%s\n%s\n%d", nonce, pin, scope, until)
	return mac.Sum(nil)
}

func (h *Host) preview(w http.ResponseWriter, r *http.Request, pin string) {
	nonce := r.Header.Get("Woody-Challenge")
	if len(nonce) != 26 || !inviteCode.MatchString(nonce) {
		w.WriteHeader(400)
		return
	}
	h.lock.Lock()
	if h.closed || h.Code == "" || !time.Now().Before(h.Until) {
		h.lock.Unlock()
		w.WriteHeader(401)
		return
	}
	until := h.Until.Unix()
	answer := proof{until, invitationMAC(h.Code, nonce, pin, h.scope(), until)}
	h.lock.Unlock()
	_ = json.NewEncoder(w).Encode(answer)
}

func keyPin(der []byte) string {
	digest := sha256.Sum256(der)
	return hex.EncodeToString(digest[:])
}

// Direct listeners have no public CA. Bootstrap is used ONLY for an
// anonymous challenge. Every credentialed request verifies the public key
// authenticated by the challenge before writing a single HTTP byte.
func directHTTP(pin string, bootstrap bool) *http.Client {
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(s tls.ConnectionState) error {
		if len(s.PeerCertificates) != 1 {
			return ErrAccess
		}
		if !bootstrap && keyPin(s.PeerCertificates[0].RawSubjectPublicKeyInfo) != pin {
			return ErrAccess
		}
		return nil
	}}
	return &http.Client{Timeout: 8 * time.Second, CheckRedirect: transport.CheckRedirect, Transport: &http.Transport{TLSClientConfig: cfg, IdleConnTimeout: 20 * time.Second, DisableKeepAlives: bootstrap}}
}

func Inspect(ctx context.Context, address, code string) (Preview, error) {
	base, err := Endpoint(address)
	if err != nil {
		return Preview{}, err
	}
	code = strings.TrimSpace(code)
	if len(code) != 26 || !inviteCode.MatchString(code) {
		return Preview{}, ErrAccess
	}
	nonce := rand.Text()
	req, err := http.NewRequestWithContext(ctx, "GET", base+path+"invite", nil)
	if err != nil {
		return Preview{}, ErrNetwork
	}
	req.Header.Set("Woody-Challenge", nonce)
	direct := DirectAddress(base)
	client := transport
	if direct {
		client = directHTTP("", true)
	}
	resp, err := client.Do(req)
	if err != nil {
		return Preview{}, ErrNetwork
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return Preview{}, ErrAccess
	}
	var p proof
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&p) != nil {
		return Preview{}, ErrNetwork
	}
	pin := ""
	if direct {
		pin = keyPin(resp.TLS.PeerCertificates[0].RawSubjectPublicKeyInfo)
	}
	until := time.Unix(p.Until, 0)
	if !until.After(time.Now()) {
		return Preview{}, ErrAccess
	}
	for _, scope := range []string{"read", "full", "control", "read+trusted", "full+trusted"} {
		if hmac.Equal(p.MAC, invitationMAC(code, nonce, pin, scope, p.Until)) {
			return Preview{address: base, Full: strings.HasPrefix(scope, "full"), Control: !strings.HasPrefix(scope, "read"), Trusted: strings.HasSuffix(scope, "+trusted"), Until: until, code: code, pin: pin, scope: scope}, nil
		}
	}
	return Preview{}, ErrAccess
}

func (p Preview) Confirm(ctx context.Context, name string) (Client, error) {
	if p.scope == "" || !time.Now().Before(p.Until) || DirectAddress(p.address) != (p.pin != "") {
		return Client{}, ErrAccess
	}
	return pairWith(ctx, p.address, p.code, name, p.scope, p.pin)
}
