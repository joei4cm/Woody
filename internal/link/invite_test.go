package link

import (
	"crypto/rand"
	"strings"
	"testing"
)

func TestInvitation(t *testing.T) {
	code := rand.Text()
	server := "https://studio.example.ts.net"
	plain := Invitation(server+"/", code)
	addr, got, ok := ParseInvitation(plain + "\n")
	if !ok || addr != server || got != code || strings.Contains(plain, "://") {
		t.Fatal("invitation cannot round trip as plain text")
	}
	for _, addr := range []string{"http://127.0.0.1:3000", "https://other.example", "https://user@studio.example.ts.net", server + "/x", server + "?x", server + "#secret", server + ".example", server + ":8888", "https://-studio.example.ts.net"} {
		if Invitation(addr, code) != "" {
			t.Error("unsafe invite", addr)
		}
	}
	for _, s := range []string{"", "other " + plain, plain + " extra", plain + "\nsecret", "Bullseye/1 studio.example.ts.net ?", strings.Repeat("x", 320)} {
		if _, _, ok := ParseInvitation(s); ok {
			t.Fatal("accepted malformed invite")
		}
	}
}
