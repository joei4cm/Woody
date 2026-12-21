package link

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"time"
)

type Launch struct {
	ID, Title    string
	Created      time.Time
	Steps, Done  int
	State        string
	Video, Image bool
}

// Never project a host path, prompt, ComfyUI ID or another grant's history.
type StudioView struct {
	Items           []Output
	Plans           []Launch
	Models          []string
	Active, Problem string
}

type Output struct {
	ID, Format, Digest string
	Created            time.Time
	Size               int
}

const OutputBlock = 384 << 10

type OutputRead struct {
	ID, Digest string
	Offset     int
}

func (o Output) Valid() bool {
	limit := 0
	switch o.Format {
	case "md", "ics":
		limit = 256 << 10
	case "png", "wav":
		limit = 16 << 20
	case "mp4":
		limit = 96 << 20
	}
	_, err := hex.DecodeString(o.Digest)
	return o.Size > 0 && o.Size <= limit && len(o.Digest) == 64 && err == nil && ticketID.MatchString(o.ID)
}

// FetchOutput streams to a private staging file. Each block re-checks the
// grant. Do not reveal the file to a picker until the digest matches.
func (c Client) FetchOutput(ctx context.Context, o Output, w io.Writer, progress func(int)) error {
	if !o.Valid() {
		return ErrConflict
	}
	hash := sha256.New()
	dst := io.MultiWriter(w, hash)
	for off := 0; off < o.Size; {
		var data []byte
		if err := c.call(ctx, "output", OutputRead{o.ID, o.Digest, off}, &data); err != nil {
			return err
		}
		if len(data) != min(OutputBlock, o.Size-off) {
			return ErrConflict
		}
		if _, err := dst.Write(data); err != nil {
			return err
		}
		off += len(data)
		if progress != nil {
			progress(off)
		}
	}
	if hex.EncodeToString(hash.Sum(nil)) != o.Digest {
		return ErrConflict
	}
	return ctx.Err()
}
