package nearby

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"woody/internal/link"
)

// NetworkID is used only in the private project store. IP and interface
// name alone recur across unrelated home, office and guest networks.
func NetworkID(ctx context.Context, n link.Network) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if link.TailIP(n.IP) {
		id := TailIdentity(ctx, n.IP)
		if id == "" {
			return ""
		}
		return fingerprint(n.IP.String(), id)
	}
	if !n.IP.IsPrivate() || len(n.Iface.HardwareAddr) == 0 {
		return ""
	}
	return lanID(n, gatewayMAC(ctx, n.Iface))
}
func fingerprint(fields ...string) string {
	hash := sha256.Sum256([]byte(strings.Join(fields, "\x00")))
	return hex.EncodeToString(hash[:])
}
func lanID(n link.Network, gateway string) string {
	// macOS arp may omit leading zeros.
	fields := strings.Split(strings.ReplaceAll(gateway, "-", ":"), ":")
	if len(fields) != 6 {
		return ""
	}
	var mac net.HardwareAddr
	for _, f := range fields {
		b, e := strconv.ParseUint(f, 16, 8)
		if e != nil || len(f) > 2 {
			return ""
		}
		mac = append(mac, byte(b))
	}
	if mac[0]&1 != 0 || slices.Equal([]byte(mac), make([]byte, 6)) || len(n.Iface.HardwareAddr) == 0 {
		return ""
	}
	return fingerprint(n.IP.String(), n.Iface.Name, n.Iface.HardwareAddr.String(), mac.String())
}
func output(ctx context.Context, bin string, args ...string) string {
	if !filepath.IsAbs(bin) {
		return ""
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	quiet(cmd)
	data, e := cmd.Output()
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
func gatewayMAC(ctx context.Context, iface net.Interface) string {
	switch runtime.GOOS {
	case "linux":
		routes, _ := os.ReadFile("/proc/net/route")
		arp, _ := os.ReadFile("/proc/net/arp")
		return linuxGateway(iface.Name, string(routes), string(arp))
	case "darwin":
		route := strings.Fields(output(ctx, "/sbin/route", "-n", "get", "-ifscope", iface.Name, "default"))
		i := slices.Index(route, "gateway:")
		if i < 0 || i+1 >= len(route) {
			return ""
		}
		addr, err := netip.ParseAddr(route[i+1])
		if err != nil || !addr.Is4() {
			return ""
		}
		fields := strings.Fields(output(ctx, "/usr/sbin/arp", "-n", addr.String()))
		if len(fields) >= 6 && fields[2] == "at" && fields[5] == iface.Name {
			return fields[3]
		}
	case "windows":
		// An integer interface index is the only substitution.
		script := fmt.Sprintf(`$i=%d; $g=Get-NetRoute -InterfaceIndex $i -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Sort-Object RouteMetric | Select-Object -First 1; if ($g) { (Get-NetNeighbor -InterfaceIndex $i -IPAddress $g.NextHop -ErrorAction Stop).LinkLayerAddress }`, iface.Index)
		return output(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	}
	return ""
}
func linuxGateway(iface, routes, arp string) string {
	for line := range strings.SplitSeq(routes, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 || fields[0] != iface || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		b, err := hex.DecodeString(fields[2])
		if err != nil || len(b) != 4 {
			continue
		}
		gateway := netip.AddrFrom4([4]byte{b[3], b[2], b[1], b[0]}).String()
		for row := range strings.SplitSeq(arp, "\n") {
			a := strings.Fields(row)
			if len(a) == 6 && a[0] == gateway && a[5] == iface && a[2] == "0x2" {
				return a[3]
			}
		}
	}
	return ""
}
