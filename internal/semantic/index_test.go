package semantic

import (
	"context"
	"strings"
	"testing"
)

func TestTypedIdentity(t *testing.T) {
	src := map[string][]byte{
		"go.mod":              []byte("module demo.local/sample\n"),
		"lib/types.go":        []byte("package lib\ntype A struct{}\ntype B struct{}\nfunc (A) Read() int{return 1}\nfunc (B) Read() string{return \"\"}"),
		"lib/inactive.go":     []byte("//go:build ignore\n\npackage lib\nfunc Wrong(){ A{}.Read() }"),
		"client/main.go":      []byte("package client\nimport x \"demo.local/sample/lib\"\nfunc use() int{return x.A{}.Read()}\nfunc another() string{return x.B{}.Read()}\nfunc shadow(){Read:=4;_=Read}"),
		"client/main_test.go": []byte("package client\nimport x \"demo.local/sample/lib\"\nfunc Example(){x.A{}.Read()}"),
		"lib/bad.go":          []byte("package lib\nvar invalid string=A{}.Read()"),
	}
	idx, err := Build(t.Context(), src, false)
	if err != nil {
		t.Fatal(err)
	}
	got := idx.Lookup("Read", "client/main.go", 3, true)
	for _, v := range []string{"def lib/types.go:4", "call client/main.go:3", "test call client/main_test.go:3"} {
		if !strings.Contains(got, v) {
			t.Fatal(got)
		}
	}
	for _, v := range []string{"inactive", "main.go:4", "main.go:5", "types.go:5"} {
		if strings.Contains(got, v) {
			t.Fatal(got)
		}
	}
	if !idx.Links()["client/main.go"]["lib/types.go"] || !strings.Contains(idx.Diagnostics("lib/bad.go"), "cannot use") {
		t.Fatal(idx.Diagnostics("lib/bad.go"))
	}
}
func TestPartialSnapshot(t *testing.T) {
	files := map[string][]byte{"x.go": []byte("package p\nimport \"elsewhere\"\n//line /other/secret:3\nfunc Hello(){ elsewhere.Read() }")}
	idx, e := Build(t.Context(), files, false)
	if e != nil {
		t.Fatal(e)
	}
	got := idx.Lookup("Hello", "x.go", 4, true)
	if !strings.Contains(got, "partial") || !strings.Contains(got, "def x.go:4") || strings.Contains(got, "secret") {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = Build(ctx, files, false); e == nil {
		t.Fatal("cancellation ignored")
	}
}
