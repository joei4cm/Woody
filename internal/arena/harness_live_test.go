package arena

import (
	"context"
	"os"
	"testing"
)

func TestDriversOffline(t *testing.T) {
	if os.Getenv("WOODY_TEST_DRIVERS") != "1" {
		t.Skip("requires three locally tagged CLI images")
	}
	drivers := DiscoverDrivers(t.Context())
	if len(drivers) != 3 {
		t.Fatal(drivers)
	}
	for _, d := range drivers {
		t.Run(d.ID, func(t *testing.T) {
			calls := 0
			if !d.Current(t.Context()) {
				t.Fatal("not pinned")
			}
			err := d.Invoke(t.Context(), "model-test", "请只输出JSON。\n{\"Goal\":\"fix sum\",\"Files\":{\"sum.go\":\"return a-b\"}}", func(ctx context.Context, s string) (string, error) {
				calls++
				t.Log("harness system bytes", len(s))
				return `{"edits":[{"path":"sum.go","old":"a-b","new":"a+b"}]}`, nil
			})
			if err != nil || calls != 1 {
				t.Fatal(err, calls)
			}
		})
	}
}
