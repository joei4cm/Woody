package team

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"woody/internal/agent"
	"woody/internal/deps"
)

func TestDependencyOverlap(t *testing.T) {
	w := worker(func(agent.Request) error { return nil })
	b := Batch{Jobs: []Job{{Member: "A", Goal: "A", Scope: "src", Worker: w}, {Member: "B", Goal: "B", Scope: "src/part.go", Worker: w}}}
	if b.Validate() == nil {
		t.Fatal("undetected overlapping writes")
	}
	b.Jobs[1].After = []int{0}
	if e := b.Validate(); e != nil {
		t.Fatal(e)
	}
}
func TestReviewAfterVerification(t *testing.T) {
	root := repo(t)
	write := worker(func(q agent.Request) error {
		return os.WriteFile(filepath.Join(q.Repo, q.Description), []byte("ready"), 0644)
	})
	review := worker(func(q agent.Request) error {
		if !strings.Contains(q.SystemPrompt, "主机统一验证结果") || !strings.Contains(q.SystemPrompt, "通过 · exit 0") || strings.Contains(q.SystemPrompt, "test -f") {
			t.Error(q.SystemPrompt)
		}
		return nil
	})
	b := &Batch{Jobs: []Job{{Member: "A", Goal: "finished", Worker: write}, {Member: "B", Goal: "other", Worker: write}, {Member: "C", Goal: "review", Role: deps.Review, After: []int{0, 1}, Worker: review}}}
	s := run(t, root, b)
	if s.Review() == nil {
		t.Fatal(s.Failure())
	}
	b.Jobs[2].After = []int{0}
	if b.finalReviews()[2] {
		t.Fatal("partial review got full verification")
	}
}
