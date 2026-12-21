package computer

import (
	"errors"
	"testing"
	"time"
)

func TestComputerBoundaries(t *testing.T) {
	f := Frame{Width: 10, Height: 15, Stamp: "stale", At: time.Now().Add(-3 * time.Minute)}
	for _, raw := range []string{
		`{"kind":"click","x":10,"y":1,"reason":"outside"}`,
		`{"kind":"down","x":1,"y":-1,"reason":"outside"}`,
		`{"kind":"click","reason":"missing"}`,
		`{"kind":"type","text":"ok\r","reason":"enter"}`,
		`{"kind":"type","text":"ok\t","reason":"tab"}`,
		`{"kind":"type","text":"abc","shell":"run","reason":"unknown"}`,
		`{"kind":"type","text":"abc","x":0,"reason":"extra"}`,
		`{"kind":"done","reason":"done"} {}`,
		`{"kind":"key","text":"Enter","reason":"submit"}`,
	} {
		if _, err := Parse(raw, f); err == nil {
			t.Error(raw)
		}
	}
	a, err := Parse(`{"kind":"click","x":0,"y":14,"reason":"select"}`, f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = (Native{}).Apply(t.Context(), f, a); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
}
