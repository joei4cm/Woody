package app

import (
	"encoding/hex"
	"testing"

	"woody/internal/workflow"
)

func TestTracksAlbumGrant(t *testing.T) {
	m := workspaceModel(t)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	pcm, _ := hex.DecodeString("524946462600000057415645666d74201000000001000100401f0000803e00000200100064617461020000000000")
	name, _, err := workflow.ImportMedia(dir, "audio/wav", pcm)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.materialLibrary().entries) > 0 {
		t.Fatal("private input exposed")
	}
	if err = m.publishMaterial(materialEntry(name, pcm)); err != nil {
		t.Fatal(err)
	}
	id := m.materialLibrary().entries[0].Output.ID
	var video, join workflow.Step
	video.Tool = "video"
	video.Trim.Track.Voice = workflow.Voice{ID: id, Gain: 80}
	join.Tool = "join"
	join.Inputs = []int{0}
	r := workflow.Routine{Steps: []workflow.Step{video, join}}
	m.director.materials = materialCollection{}
	if !m.audioReady(r) {
		t.Fatal("lost persisted album grant")
	}
	if err = m.unpublishMaterial(id); err != nil || m.audioReady(r) {
		t.Fatal("revocation failed", err)
	}
	if err = m.publishMaterial(materialEntry(name, pcm)); err != nil || m.audioReady(r) {
		t.Fatal("reused old grant", err)
	}
}
