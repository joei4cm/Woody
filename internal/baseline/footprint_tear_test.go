package baseline

import (
	"testing"
)

// A sample taken between a write's truncate and its write shows an empty
// file. That torn sample must never become the owned bytes, and the
// completed content that follows must not clash against its own
// attribution.
func TestFootprintTornSampleDoesNotClash(t *testing.T) {
	base := Baseline{Files: map[string]File{
		"add.go": {Mode: 0o644, Content: []byte("base")},
	}}
	fp := NewFootprint(base)
	fp.Observe(base)
	fp.NoteStep()

	// The write truncates, the sampler lands inside the empty window.
	torn := Baseline{Files: map[string]File{
		"add.go": {Mode: 0, Content: nil},
	}}
	fp.Observe(torn)

	// The write completes: full bytes, one counted close.
	full := Baseline{Files: map[string]File{
		"add.go": {Mode: 0o644, Content: []byte("agent")},
	}}
	fp.RecordDiskWrite("add.go", []byte("agent"))
	fp.Observe(full)

	if clashes := fp.Clashes(); len(clashes) != 0 {
		t.Fatalf("torn sample produced clashes %v", clashes)
	}
	exit := fp.Exit()
	if got := string(exit.Files["add.go"].Content); got != "agent" {
		t.Fatalf("owned content %q, want agent", got)
	}
}

// A file the agent created and later deleted stays deleted even though an
// earlier write left a snapshot behind.
func TestFootprintReconcileDeletedPathStaysDeleted(t *testing.T) {
	base := Baseline{Files: map[string]File{}}
	fp := NewFootprint(base)
	fp.SetChildTracing(true)
	fp.Observe(base)
	fp.NoteAgentWrite("gen.go")
	fp.RecordDiskWrite("gen.go", []byte("v1"))
	// A sample holds the file before the rename, then it is gone.
	fp.Observe(Baseline{Files: map[string]File{"gen.go": {Mode: 0o644, Content: []byte("v1")}}})
	// The agent renames the file away: no content at event time, and the
	// last sample no longer holds the path.
	fp.RecordDiskWrite("gen.go", nil)
	delete(fp.last, "gen.go")
	fp.NoteAgentWrite("gen.go")
	fp.Reconcile()
	exit := fp.Exit()
	if _, exists := exit.Files["gen.go"]; exists {
		t.Fatal("a deleted agent file was resurrected from its snapshot")
	}
}

// A torn final sample must not make Reconcile own empty bytes when the
// close-time snapshot holds the complete write.
func TestFootprintReconcilePrefersCompleteSnapshot(t *testing.T) {
	base := Baseline{Files: map[string]File{
		"out.txt": {Mode: 0o644, Content: []byte("old")},
	}}
	fp := NewFootprint(base)
	fp.SetChildTracing(true)
	// Observe a copy: the first Observe aliases the base map, and this test
	// mutates last directly.
	first := Baseline{Files: map[string]File{
		"out.txt": {Mode: 0o644, Content: []byte("old")},
	}}
	fp.Observe(first)
	fp.NoteAgentWrite("out.txt")
	fp.RecordDiskWrite("out.txt", []byte("complete bytes"))
	// Final sample raced the write: empty content, mode not yet readable.
	fp.last["out.txt"] = File{Mode: 0, Content: nil}
	fp.Reconcile()
	exit := fp.Exit()
	if got := string(exit.Files["out.txt"].Content); got != "complete bytes" {
		t.Fatalf("owned content %q, want the complete snapshot", got)
	}
	if exit.Files["out.txt"].Mode != 0o644 {
		t.Fatalf("mode %o, want the base mode", exit.Files["out.txt"].Mode)
	}
}
