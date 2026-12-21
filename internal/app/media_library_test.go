package app

import (
	"slices"
	"testing"
)

func TestLibrarySearchAndFormat(t *testing.T) {
	const (
		first  = "Woody-20260302-113245-ABCD234567AB.png"
		second = "Woody-20260303-113245-CDEF234567AB.png"
		audio  = "Woody-20260303-095501-CDEF234567AB.wav"
		video  = "Woody-20260303-095504-CDEF234567AB.mp4"
	)
	files := []string{first, second, audio, video, "draft.md", "plan.ics", "pending.job"}
	before := slices.Clone(files)
	for _, tc := range []struct {
		ext, query string
		want       []string
	}{
		{"", " ", files},
		{".png", "", []string{first, second}},
		{".wav", " CDeF ", []string{audio}},
		{".mp4", "09:55", []string{video}},
		{".png", "2026-03-03", []string{second}},
		{"", "113245", []string{first, second}},
		{"", "2026-03-03 09:55", []string{audio, video}},
		{".png", ".mp4", nil},
		{"", "job", []string{"pending.job"}},
	} {
		l := libraryState{ext: tc.ext, query: tc.query}
		if got := l.matches(files); !slices.Equal(got, tc.want) {
			t.Errorf("filter %q, query %q: got %v, want %v", tc.ext, tc.query, got, tc.want)
		}
	}
	if !slices.Equal(files, before) {
		t.Fatal("search reordered or overwrote deliveries")
	}
}

func TestLibraryPageReset(t *testing.T) {
	m := new(Model)
	m.library = libraryState{ext: ".png", query: "Woody", versions: []string{"parent.png", "child.png"}, index: 1}
	m.creative.limit = 48
	m.creative.sending, m.creative.deleting = "child.png", "parent.png"
	if !m.library.showing("child.png") || m.library.showing("parent.png") {
		t.Fatal("history belongs only to the selected output")
	}
	m.resetLibraryPage()
	if len(m.library.versions) != 0 || m.library.index != 0 || m.creative.limit != 16 ||
		m.creative.deleting != "" || m.creative.sending != "" {
		t.Fatal("stale actions or version after changing filters")
	}
	if m.library.ext != ".png" || m.library.query != "Woody" {
		t.Fatal("page reset cleared the new filter")
	}
}
