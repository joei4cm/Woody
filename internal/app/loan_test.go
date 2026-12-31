package app

import (
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"woody/internal/link"
	"woody/internal/provider"
)

func TestBorrowTextAPIReceipt(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		data, _ := io.ReadAll(r.Body)
		if strings.Contains(string(data), `"tools"`) || strings.Contains(string(data), "private prompt") || !strings.Contains(string(data), "remote code reviewer") {
			t.Error("unexpected tool or context")
		}
		io.WriteString(w, `{"content":[{"type":"text","text":"review"}]}`)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "example")
	a, b := collaborationModel(t), collaborationModel(t)
	b.own = append(b.own, provider.ConfiguredAgent{ID: "review", ModelID: "demo", SystemPrompt: "private prompt"})
	phone, worker := grantWork(t, a, true), grantWork(t, b, true)
	joinPool(t, phone, worker)
	from := fetchWork(t, phone).Work.Node
	operate(t, worker, link.Operation{Kind: "lend", Confirmed: true, Peer: "provider:review", Node: from})
	a.mu.Lock()
	p := a.sharing.pool
	node := a.sharing.pool.machines()[0].Node
	tr := p.Links[node]
	a.mu.Unlock()
	a.probe(p, tr)
	n := fetchWork(t, phone).Work.Cluster.Nodes[0]
	if n.Loan == nil {
		t.Fatal("text model not advertised")
	}
	q := link.Query{Op: "borrow", ID: rand.Text(), Base: n.Loan.ID, Repo: loanDigest("goal"), Job: &link.Dispatch{Context: "goal"}}
	direct := func(q link.Query) (link.Reply, error) {
		return link.Direct(t.Context(), tr.Endpoint, tr.Node, p.Key, q)
	}
	if _, e := direct(q); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool { reply, e := direct(q); return e == nil && reply.Text == "review" })
	if count.Load() != 1 {
		t.Fatal("inference replayed")
	}
	invalid := q
	invalid.Op = "start"
	if _, e := direct(invalid); e == nil {
		t.Fatal("cross-protocol request")
	}
	invalid = q
	invalid.Repo = loanDigest("replacement")
	if _, e := direct(invalid); e == nil {
		t.Fatal("substituted digest")
	}
	t.Setenv("ANTHROPIC_BASE_URL", server.URL+"/changed")
	if _, e := direct(q); e == nil {
		t.Fatal("provider endpoint changed")
	}
}
