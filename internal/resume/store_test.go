package resume

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStoreAuthenticatedAndScoped(t *testing.T) {
	dir, key := t.TempDir(), make([]byte, 32)
	rand.Read(key)
	makeStore := func(scope string) *Store {
		s, err := New(dir, scope, key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b := makeStore("first"), makeStore("second")
	text := "do not expose my draft"
	name := filepath.Join(dir, a.name)
	if err := a.Save(text); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(name)
	if err != nil || bytes.Contains(data, []byte(text)) {
		t.Fatal("plaintext or missing file")
	}
	if info, err := os.Stat(name); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal("unsafe permissions")
	}
	var restored string
	if makeStore("first").Load(&restored) != nil || restored != text {
		t.Fatal("restart")
	}
	if os.WriteFile(filepath.Join(dir, b.name), data, 0600) != nil || b.Load(&restored) == nil {
		t.Fatal("scope substitution")
	}
	data[len(data)-1] ^= 1
	if os.WriteFile(name, data, 0600) != nil || a.Load(&restored) == nil {
		t.Fatal("tamper")
	}
	if a.Drop() != nil || !os.IsNotExist(a.Load(&restored)) {
		t.Fatal("forget")
	}
}
