package link

import (
	"regexp"
	"strings"
)

// A QR invitation is plain text, not a link. Scanning must never put a
// one-time credential into a URL, browser history, or an HTTP request.
// Only accept standard Tailscale Serve names and Woody private listeners. Others keep
// their existing manual pairing path.
var inviteHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.){2}ts\.net$`)
var inviteCode = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)

func Invitation(address, code string) string {
	base, err := Endpoint(address)
	name := strings.ToLower(strings.TrimPrefix(base, "https://"))
	if err != nil || !strings.HasPrefix(base, "https://") || (!inviteHost.MatchString(name) && !DirectAddress(base)) || !inviteCode.MatchString(code) {
		return ""
	}
	return "Bullseye/1 " + name + " " + code
}

func ParseInvitation(text string) (address, code string, ok bool) {
	if len(text) > 256 {
		return "", "", false
	}
	text = strings.TrimSpace(text)
	fields := strings.Split(text, " ")
	if len(fields) != 3 || fields[0] != "Bullseye/1" {
		return "", "", false
	}
	address = "https://" + fields[1]
	if Invitation(address, fields[2]) != text {
		return "", "", false
	}
	return address, fields[2], true
}
