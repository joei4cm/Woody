package link

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestPoolAuthentication(t *testing.T) {
	var lock sync.Mutex
	h, e := Listen(&lock, nil, nil, func() {})
	if e != nil {
		t.Fatal(e)
	}
	defer h.Close()
	_, target, _ := ed25519.GenerateKey(nil)
	_, sender, _ := ed25519.GenerateKey(nil)
	lock.Lock()
	h.Key = target
	h.Pool = func(_ context.Context, from string, q Query) (Reply, error) {
		if from != identity(sender) || q.Op != "probe" {
			return Reply{}, ErrAccess
		}
		return Reply{State: "ok"}, nil
	}
	lock.Unlock()
	v, e := Direct(t.Context(), h.Address, identity(target), sender, Query{Op: "probe"})
	if e != nil || v.State != "ok" {
		t.Fatal(v, e)
	}
	if _, e := Direct(t.Context(), h.Address, identity(sender), sender, Query{Op: "probe"}); !errors.Is(e, ErrAccess) {
		t.Fatal("wrong destination", e)
	}
	p := packet{From: identity(sender), To: identity(target), Nonce: rand.Text(), Sent: time.Now().Unix(), Query: Query{Op: "probe"}}
	reject := func() {
		if e := request(t.Context(), h.Address, "pool", p.Nonce, p, &answer{}); !errors.Is(e, ErrAccess) {
			t.Fatal("accepted packet", e)
		}
	}
	p.Signature = ed25519.Sign(sender, p.message())
	p.Query.ID = rand.Text()
	reject()
	p.Sent -= 300
	p.Signature = ed25519.Sign(sender, p.message())
	reject()
}
