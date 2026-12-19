package link

import (
	"context"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/libp2p/zeroconf/v2"
)

const NearbyPort = 47731
const Service = "_woody._tcp"

var tailscale = netip.MustParsePrefix("100.64.0.0/10")

func TailIP(ip netip.Addr) bool { return tailscale.Contains(ip) && ip.String() != "100.100.100.100" }

func LocalAddress(ip netip.Addr) string {
	if !ip.Is4() || (!ip.IsPrivate() && !TailIP(ip)) {
		return ""
	}
	return "https://" + netip.AddrPortFrom(ip, NearbyPort).String()
}

func DirectAddress(base string) bool {
	addr, err := netip.ParseAddrPort(strings.TrimPrefix(base, "https://"))
	return err == nil && base != "" && LocalAddress(addr.Addr()) == base
}

type Network struct {
	IP    netip.Addr
	Iface net.Interface
}

func Networks() []Network {
	var choices []Network
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			p, err := netip.ParsePrefix(a.String())
			if err == nil && LocalAddress(p.Addr()) != "" {
				choices = append(choices, Network{p.Addr(), i})
			}
		}
	}
	return choices
}

type nearbyServer struct {
	server  *http.Server
	ad      *zeroconf.Server
	address string
}

func (h *Host) NearbyAddress() string {
	if h.nearby == nil {
		return ""
	}
	return h.nearby.address
}
func (h *Host) StopNearby() {
	if s := h.nearby; s != nil {
		h.nearby = nil
		_ = s.server.Close()
		if s.ad != nil {
			s.ad.Shutdown()
		}
	}
}

// The listener is bound only to the interface the user picked. No wildcard
// bind, firewall changes, persistent exposure or project data in multicast.
func (h *Host) StartNearby(n Network, key ed25519.PrivateKey) (advertised bool, err error) {
	if h.closed || h.nearby != nil || LocalAddress(n.IP) == "" || len(key) != ed25519.PrivateKeySize {
		return false, ErrAccess
	}
	cert, pin, err := nearbyCertificate(n.IP, key)
	if err != nil {
		return false, err
	}
	ln, err := net.Listen("tcp4", netip.AddrPortFrom(n.IP, NearbyPort).String())
	if err != nil {
		return false, err
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || LocalAddress(from.Addr()) == "" || TailIP(from.Addr()) != TailIP(n.IP) {
			w.WriteHeader(403)
			return
		}
		if r.Method == "GET" && r.URL.Path == path+"nearby" && r.Header.Get("Origin") == "" && r.URL.RawQuery == "" {
			w.Header().Set("Woody-Service", "1")
			w.WriteHeader(204)
			return
		}
		h.serveHTTP(w, r, pin)
	})
	s := &nearbyServer{address: LocalAddress(n.IP), server: &http.Server{Handler: handler, ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192}}
	h.nearby = s
	go func() {
		_ = s.server.Serve(tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}))
	}()
	if TailIP(n.IP) {
		return true, nil
	}
	name := "Woody-" + strings.ReplaceAll(n.IP.String(), ".", "-")
	s.ad, _ = zeroconf.RegisterProxy(name, Service, "local", NearbyPort, name, []string{n.IP.String()}, []string{"v=1"}, []net.Interface{n.Iface}, zeroconf.TTL(30))
	return s.ad != nil, nil
}

func nearbyCertificate(ip netip.Addr, key ed25519.PrivateKey) (tls.Certificate, string, error) {
	// Separate key use from the project signer. Existing trusted clients can
	// recognize this project after a certificate renewal or host restart.
	seed, err := hkdf.Key(sha256.New, key.Seed(), nil, "woody/nearby/tls/v1", ed25519.SeedSize)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	k := ed25519.NewKeyFromSeed(seed)
	now := time.Now()
	leaf := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(1, 0, 0), IPAddresses: []net.IP{ip.AsSlice()}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, k.Public(), k)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k, Leaf: parsed}, keyPin(parsed.RawSubjectPublicKeyInfo), nil
}

// IsNearby only checks the public marker on the designated MagicDNS host.
// Never walk the tailnet, try other ports or send credentials on discovery.
func IsNearby(ctx context.Context, ip netip.Addr) bool {
	if !TailIP(ip) {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, "GET", LocalAddress(ip)+path+"nearby", nil)
	if err != nil {
		return false
	}
	resp, err := directHTTP("", true).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 204 && resp.Header.Get("Woody-Service") == "1"
}
