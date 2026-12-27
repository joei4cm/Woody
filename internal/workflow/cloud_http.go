package workflow

import (
	"bytes"
	"context"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// Resolve once and dial the validated address, retaining the original TLS
// server name. Provider-controlled result URLs cannot reach the host, tailnet,
// private IPv6 ranges, cloud metadata, or a proxy inherited from the shell.
func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range []string{"0.0.0.0/8", "100.64.0.0/10", "168.63.129.16/32", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001::/32", "2001:db8::/32", "2002::/16"} {
		if netip.MustParsePrefix(prefix).Contains(ip) {
			return false
		}
	}
	return true
}

var cloudTransport = &http.Transport{IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second, MaxResponseHeaderBytes: 64 << 10, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port != "443" {
		return nil, ErrCloud
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, ErrCloud
	}
	dial := net.Dialer{Timeout: 10 * time.Second}
	for _, ip := range ips {
		if publicIP(ip) {
			if conn, err := dial.DialContext(ctx, network, net.JoinHostPort(ip.String(), port)); err == nil {
				return conn, nil
			}
		}
	}
	return nil, ErrCloud
}}

func cloudURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 8192 || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Fragment != "" || u.Port() != "" && u.Port() != "443" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		return publicIP(ip)
	}
	return strings.Contains(host, ".") && !strings.HasSuffix(host, ".localhost") && !strings.HasSuffix(host, ".local")
}
func (c Cloud) request(req *http.Request, limit int64) ([]byte, error) {
	transport := c.transport
	if transport == nil {
		transport = cloudTransport
	}
	client := http.Client{Transport: transport, Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, ErrCloud
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403:
		return nil, ErrCloudAuth
	case 402, 429:
		return nil, ErrCloudQuota
	}
	if resp.StatusCode/100 != 2 {
		return nil, ErrCloud
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, ErrOutput
	}
	return b, nil
}
func (c Cloud) download(ctx context.Context, raw string, video bool) ([]byte, error) {
	if !cloudURL(raw) {
		return nil, ErrOutput
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, ErrOutput
	}
	limit := MaxPNG
	if video {
		limit = MaxMP4
	}
	b, err := c.request(req, int64(limit))
	if err != nil {
		return nil, err
	}
	if video {
		if !completeMP4(b) {
			return nil, ErrOutput
		}
		return b, nil
	}
	img, err := picture(http.DetectContentType(b), b)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil || out.Len() > MaxPNG {
		return nil, ErrOutput
	}
	return out.Bytes(), nil
}
