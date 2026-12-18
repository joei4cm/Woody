package link

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"unicode/utf8"
)

const ChunkSize = 96 << 10

type Artifact struct {
	Size          int
	Digest, Files string
}

func Describe(p []byte, files string) Artifact {
	if len(p) == 0 {
		return Artifact{}
	}
	h := sha256.Sum256(p)
	return Artifact{len(p), hex.EncodeToString(h[:]), files}
}

// Output travels in the reverse direction to the dependencies. Chunks
// never include credentials, nor does either host receive its peer's URL.
type Chunk struct {
	ID, Digest   string
	Output, Read bool
	Size, Offset int
	Data         []byte `json:",omitempty"`
}

func (c Client) block(ctx context.Context, b Chunk) (Chunk, error) {
	v, e := c.GitHub(ctx, GitHubRequest{Action: "transfer", Chunk: &b})
	if e != nil {
		return Chunk{}, e
	}
	if v.Chunk == nil || v.Chunk.ID != b.ID || v.Chunk.Digest != b.Digest || v.Chunk.Size != b.Size || v.Chunk.Output != b.Output {
		return Chunk{}, ErrConflict
	}
	return *v.Chunk, nil
}

// CopyArtifact resumes at the receiver's committed byte offset. A dropped
// response never triggers a second execution, approval or publication.
func CopyArtifact(ctx context.Context, from, to Client, id string, output bool, a Artifact, progress func(int)) error {
	if a.Size < 0 || a.Size > 24<<20 {
		return ErrConflict
	}
	if a.Size == 0 {
		return nil
	}
	b := Chunk{ID: id, Digest: a.Digest, Size: a.Size, Output: output}
	state, e := to.block(ctx, b)
	if e != nil {
		return e
	}
	if state.Offset < 0 || state.Offset > a.Size {
		return ErrConflict
	}
	for b.Offset = state.Offset; b.Offset < a.Size; {
		b.Read = true
		src, e := from.block(ctx, b)
		if e != nil {
			return e
		}
		if src.Offset != b.Offset || len(src.Data) != min(ChunkSize, a.Size-b.Offset) {
			return ErrConflict
		}
		b.Read = false
		b.Data = src.Data
		ack, e := to.block(ctx, b)
		if e != nil {
			return e
		}
		if ack.Offset != b.Offset+len(b.Data) {
			return ErrConflict
		}
		b.Offset = ack.Offset
		b.Data = nil
		if progress != nil {
			progress(b.Offset)
		}
	}
	return nil
}

// Diff pages are byte-bounded for the transport. Move both sides of every
// boundary to the same rune start, including for single-line generated files.
func DiffPage(text string, page int) (string, int) {
	const size = 32 << 10
	pages := max(1, (len(text)+size-1)/size)
	if page < 1 || page > pages {
		return "", pages
	}
	boundary := func(i int) int {
		for i < len(text) && i > 0 && !utf8.RuneStart(text[i]) {
			i--
		}
		return i
	}
	return text[boundary((page-1)*size):boundary(min(page*size, len(text)))], pages
}
