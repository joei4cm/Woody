//go:build ios || android

package nearby

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"time"

	"github.com/egoist/mygo"
)

// Use system DNS-SD on phones. Raw multicast on iOS would require an
// additional entitlement. Ignore delayed callbacks from previous searches.
func browse(ctx context.Context, found func(string)) {
	p := mygo.Native("woodyNearby")
	id := rand.Text()
	args := map[string]string{"session": id}
	off := p.On("found", func(data []byte) {
		var e struct{ Session, Name string }
		if json.Unmarshal(data, &e) == nil && e.Session == id && ctx.Err() == nil {
			found(e.Name)
		}
	})
	defer off()
	if p.Call(ctx, "start", args, nil) == nil {
		<-ctx.Done()
	}
	stop, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = p.Call(stop, "stop", args, nil)
}
