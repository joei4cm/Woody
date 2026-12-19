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
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"woody/internal/link"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }
func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}
func credential(t *testing.T, k any) string {
	raw, e := x509.MarshalPKCS8PrivateKey(k)
	if e != nil {
		t.Fatal(e)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}))
}
func fixture(t *testing.T) (*Sender, link.Alert) {
	dir := t.TempDir()
	write := func(file, text string) {
		if e := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); e != nil {
			t.Fatal(e)
		}
	}
	appleKey, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	googleKey, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	write("apns.json", `{"environment":"sandbox","key_id":"kid","team_id":"team","bundle_id":"dev.woody.companion"}`)
	write("apns.p8", credential(t, appleKey))
	b, _ := json.Marshal(object{"token_uri": "https://untrusted.invalid", "private_key": credential(t, googleKey), "client_email": "u@woody.iam.gserviceaccount.com", "project_id": "woody"})
	write("fcm.json", string(b))
	s, e := Open(dir)
	if e != nil || s.apns == nil || s.fcm == nil {
		t.Fatal(e)
	}
	return s, link.Alert{ID: rand.Text(), When: time.Now(), State: "approval", Task: "sensitive-task", Request: "approval-key", Issue: 87655}
}
func verifyJWT(t *testing.T, p *provider, jwt string) {
	split := strings.Split(jwt, ".")
	if len(split) != 3 {
		t.Fatal("missing JWT")
	}
	digest := sha256.Sum256([]byte(split[0] + "." + split[1]))
	sig, _ := base64.RawURLEncoding.DecodeString(split[2])
	claims, _ := base64.RawURLEncoding.DecodeString(split[1])
	var c object
	if json.Unmarshal(claims, &c) != nil || c["iss"] != p.issuer {
		t.Fatal("JWT issuer")
	}
	if p.apple != nil {
		if len(sig) != 64 || !ecdsa.Verify(&p.apple.PublicKey, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
			t.Fatal("ES256 signature")
		}
	} else if rsa.VerifyPKCS1v15(&p.google.PublicKey, crypto.SHA256, digest[:], sig) != nil || c["scope"] != scope || c["aud"] != oauthURL {
		t.Fatal("OAuth assertion")
	}
}
func TestPushProviders(t *testing.T) {
	s, a := fixture(t)
	sub := link.Delivery{Subscription: link.Subscription{Platform: "apns", Language: "en", Token: strings.Repeat("b", 64)}, Route: rand.Text()}
	oauth, events := 0, 0
	s.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == oauthURL {
			oauth++
			verifyJWT(t, s.fcm, req.FormValue("assertion"))
			return response(200, `{"access_token":"private","expires_in":3600}`), nil
		}
		events++
		raw, _ := io.ReadAll(req.Body)
		txt := string(raw)
		for _, word := range []string{a.Task, a.Request, "87655", "private"} {
			if strings.Contains(txt, word) {
				t.Fatal("leaked private context")
			}
		}
		for _, word := range []string{a.ID, sub.Route, "Bullseye", "Tool approval"} {
			if !strings.Contains(txt, word) {
				t.Fatal("missing notification field", word)
			}
		}
		if sub.Platform == "apns" {
			if req.URL.String() != "https://api.sandbox.push.apple.com/3/device/"+sub.Token || req.Header.Get("apns-topic") != "dev.woody.companion" || req.Header.Get("apns-push-type") != "alert" || !strings.Contains(txt, `"aps"`) {
				t.Fatal("invalid APNs request")
			}
			verifyJWT(t, s.apns, strings.TrimPrefix(req.Header.Get("Authorization"), "bearer "))
		} else {
			if req.URL.String() != "https://fcm.googleapis.com/v1/projects/woody/messages:send" || req.Header.Get("Authorization") != "Bearer private" || !strings.Contains(txt, `"priority":"HIGH"`) || !strings.Contains(txt, sub.Token) {
				t.Fatal("invalid FCM request")
			}
		}
		return response(200, "{}"), nil
	})
	for _, platform := range []string{"apns", "fcm", "fcm"} {
		sub.Platform = platform
		if e := s.Send(t.Context(), sub, a, "Tool approval"); e != nil {
			t.Fatal(e)
		}
	}
	if oauth != 1 || events != 3 {
		t.Fatal("unexpected request count", oauth, events)
	}
}
func TestPushFailureAndCancellation(t *testing.T) {
	s, a := fixture(t)
	d := link.Delivery{Subscription: link.Subscription{Platform: "apns", Language: "en", Token: strings.Repeat("a", 64)}}
	s.client.Transport = transport(func(*http.Request) (*http.Response, error) { return response(410, "sensitive response"), nil })
	if !errors.Is(s.Send(t.Context(), d, a, "status"), ErrUnregistered) {
		t.Fatal("stale APNs device")
	}
	d.Platform = "fcm"
	s.fcm.token, s.fcm.refresh = "x", time.Now().Add(time.Hour)
	s.client.Transport = transport(func(*http.Request) (*http.Response, error) {
		return response(404, `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`), nil
	})
	if !errors.Is(s.Send(t.Context(), d, a, "status"), ErrUnregistered) {
		t.Fatal("stale FCM device")
	}
	s.client.Transport = transport(func(*http.Request) (*http.Response, error) { return response(429, ""), nil })
	if delay, _ := s.once(t.Context(), s.fcm, d, a, "status"); delay < time.Minute {
		t.Fatal("provider limit")
	}
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	s.client.Transport = transport(func(*http.Request) (*http.Response, error) { calls++; cancel(); return response(503, ""), nil })
	if !errors.Is(s.Send(ctx, d, a, "status"), context.Canceled) || calls != 1 {
		t.Fatal("canceled push retried")
	}
	a.When = time.Now().Add(-3 * time.Minute)
	if !errors.Is(s.Send(t.Context(), d, a, "status"), context.DeadlineExceeded) || calls != 1 {
		t.Fatal("expired approval sent")
	}
}
