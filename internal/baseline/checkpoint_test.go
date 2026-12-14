package baseline

import "testing"

func TestReverseDelta(t *testing.T) {
	snapshot := func(files map[string]File) Baseline { return Baseline{ID: fingerprint(files), Files: files} }
	older := snapshot(map[string]File{"same": {Content: []byte("private")}, "gone": {Content: []byte("old")}, "changed": {Content: []byte("one")}})
	newer := snapshot(map[string]File{"same": older.Files["same"], "added": {}, "changed": {Content: []byte("two")}})
	d, err := ChangesSince(older, newer)
	if err != nil || len(d.Files) != 3 || d.Files["added"] != nil || d.Files["same"] != nil {
		t.Fatal("incorrect delta", err)
	}
	rebuilt, err := d.Rebuild(newer)
	if err != nil || rebuilt.ID != older.ID || string(newer.Files["changed"].Content) != "two" {
		t.Fatal("failed round trip", err)
	}
	d.Files["gone"].Content = []byte("corrupt")
	if _, err := d.Rebuild(newer); err == nil {
		t.Fatal("accepted corrupt bytes")
	}
	for _, name := range []string{".git/config", "../outside", "./inside", "/outside", "same/child", "a/../b", ""} {
		files := map[string]File{name: {}}
		if _, err := ChangesSince(snapshot(files), newer); err == nil {
			t.Fatalf("unsafe path %q", name)
		}
	}
	if _, err := ChangesSince(snapshot(map[string]File{"link": {IsLink: true, Symlink: "target"}}), newer); err == nil {
		t.Fatal("unsupported link")
	}
}
