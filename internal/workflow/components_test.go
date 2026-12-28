package workflow

import (
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestComponentLibraryPersistence(t *testing.T) {
	g := twoFrames()
	raw, err := g.Fragment(g.Selected)
	if err != nil {
		t.Fatal(err)
	}
	root := versionRoot(t, t.TempDir())
	var l ComponentLibrary
	save := func(next ComponentLibrary) error { return next.Save(root) }
	if err := l.Change("  Lighthouse  ", raw, save); err != nil {
		t.Fatal(err)
	}
	l, err = ReadLibrary(root)
	if err != nil || len(l) != 1 || l[0].Name != "Lighthouse" {
		t.Fatal(err, l)
	}
	if l.Change("lighthouse", raw, save) == nil || l.Change("other", "{}", save) == nil || len(l) != 1 {
		t.Fatal("replaced saved component")
	}
	if l.Change("Lighthouse", "", func(ComponentLibrary) error { return ErrStore }) == nil || len(l) != 1 {
		t.Fatal("failed write mutated library")
	}
	if l.Change("Lighthouse", "", save) != nil || len(l) != 0 {
		t.Fatal("delete")
	}
	if err := root.WriteFile(componentFile, []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadLibrary(root); !errors.Is(err, ErrStore) {
		t.Fatal(err)
	}
}
func TestRepaintHistory(t *testing.T) {
	var s Sampling
	var undo, redo []MaskState
	var a Mask
	a.Paint(3, 6, 3, 2, false)
	s.Mask, s.Denoise = a.Encode(), .45
	undo = s.Remember(undo)
	s.InvertMask()
	if b, ok := DecodeMask(s.Mask); !ok || b.At(3, 6) || !b.At(60, 60) {
		t.Fatal("invert")
	}
	s.Denoise = .91
	s.RestoreMask(&undo, &redo)
	if s.Mask != a.Encode() || s.Denoise != .45 {
		t.Fatal("undo")
	}
	s.RestoreMask(&redo, &undo)
	if s.Mask == a.Encode() || s.Denoise != .91 {
		t.Fatal("redo")
	}
}
func TestCloudBudgetResume(t *testing.T) {
	dir := versionRoot(t, t.TempDir())
	g := twoFrames()
	r, _, err := g.Compile()
	if err != nil {
		t.Fatal(err)
	}
	r.Created, r.Due, r.ID, r.Trigger, r.State, r.CloudApproved = time.Now(), time.Now(), rand.Text(), "now", Running, true
	r.Budget = CloudBudget{Enabled: true, Limit: 1}
	c := Cloud{}.WithHiggsfield("test")
	posts, polls := 0, 0
	pic := cloudPNG(t)
	c.transport = cloudHTTP(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/higgsfield-ai/soul/v2/standard":
			posts++
			return cloudResponse(200, `{"request_id":"receipt"}`)
		case "/requests/receipt/status":
			polls++
			if polls == 1 {
				return cloudResponse(503, "offline")
			}
			return cloudResponse(200, `{"status":"completed","images":[{"url":"https://static.example.org/shot"}]}`)
		case "/shot":
			return cloudResponse(200, pic)
		}
		t.Fatal(req.URL)
		return nil, ErrCloud
	})
	save := func(p Routine) error { return (Journal{Tasks: []Routine{p}}).Save(dir) }
	if err := Run(t.Context(), dir, &r, Local().WithCloud(c), save); !errors.Is(err, ErrCloud) || r.Steps[0].Pending == nil {
		t.Fatal(err)
	}
	j, err := LoadJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	r = j.Tasks[0]
	if err := Run(t.Context(), dir, &r, Local().WithCloud(c), save); !errors.Is(err, ErrBudget) || !r.Budget.Blocked || posts != 1 || polls != 2 || r.Completed() != 1 {
		t.Fatal(err, posts, polls, r.Budget)
	}
	r.Budget = CloudBudget{Enabled: true, Limit: 0}
	if err := Run(t.Context(), dir, &r, Local().WithCloud(c), save); !errors.Is(err, ErrBudget) || posts != 1 {
		t.Fatal(err)
	}
}
func TestBudgetAtomicPair(t *testing.T) {
	r := Routine{Wired: true, CloudApproved: true, State: Running, Budget: CloudBudget{Enabled: true, Limit: 1}}
	for _, model := range []string{SeedanceText, "TapNow.ai · Video"} {
		r.Steps = append(r.Steps, Step{Model: model, Idea: Idea{Tool: "video", Text: "night"}})
	}
	if err := Run(t.Context(), versionRoot(t, t.TempDir()), &r, nil, func(Routine) error { return nil }); !errors.Is(err, ErrBudget) || r.HasUnconfirmed() || r.Budget.Used != 0 {
		t.Fatal(err, r)
	}
	if slices.ContainsFunc(r.Steps, func(n Step) bool { return n.Pending != nil }) {
		t.Fatal("partial spend")
	}
}
