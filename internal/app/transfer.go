package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"time"

	"woody/internal/link"
	"woody/internal/team"
)

type transferKey struct {
	owner  *link.Device
	id     string
	output bool
}
type upload struct {
	size    int
	digest  string
	data    []byte
	hash    hash.Hash
	expires time.Time
}

func (m *Model) ticket(device *link.Device, id string) *remoteJob {
	batches := []*team.Batch{m.batch}
	if d := m.sharing.pulls[device]; d != nil && d.working {
		batches = append(batches, d.plan)
	}
	for _, b := range batches {
		if b == nil {
			continue
		}
		for _, j := range b.Jobs {
			if w, ok := j.Worker.(*remoteJob); ok && w.device == device && w.ticket != nil && w.ticket.ID == id {
				return w
			}
		}
	}
	return nil
}

// Host mutex serializes offsets. Bound both incomplete uploads and retained
// worker output per share, independent of the number of grants and IDs.
func (m *Model) transfer(device *link.Device, c *link.Chunk) (link.GitHubView, error) {
	var v link.GitHubView
	if c == nil || !peerKey.MatchString(c.ID) || !nodeKey.MatchString(c.Digest) || c.Offset < 0 || c.Size < 1 || c.Size > team.PeerLimit || c.Offset > c.Size {
		return v, changed
	}
	key := transferKey{device, c.ID, c.Output}
	reply := *c
	reply.Data = nil
	if c.Read {
		var p []byte
		var info link.Artifact
		if c.Output {
			r := m.sharing.peers[c.ID]
			if r == nil || r.device != device || r.result.State != "ready" {
				return v, changed
			}
			p, info = r.large, r.result.Output
		} else {
			w := m.ticket(device, c.ID)
			if w == nil {
				return v, changed
			}
			p, info = w.input, w.ticket.Input
		}
		if len(p) != c.Size || c.Digest != info.Digest || c.Offset >= len(p) || len(c.Data) != 0 {
			return v, changed
		}
		reply.Data = p[c.Offset:min(len(p), c.Offset+link.ChunkSize)]
		v.Chunk = &reply
		return v, nil
	}
	if c.Output && m.ticket(device, c.ID) == nil || !c.Output && m.sharing.peers[c.ID] != nil {
		return v, changed
	}
	now := time.Now()
	stored := 0
	for k, x := range m.sharing.incoming {
		if now.After(x.expires) {
			delete(m.sharing.incoming, k)
		} else {
			stored += x.size
		}
	}
	x := m.sharing.incoming[key]
	if x == nil {
		if len(m.sharing.incoming) >= 16 || stored+c.Size > 4*team.PeerLimit || c.Offset != 0 {
			return v, changed
		}
		x = &upload{size: c.Size, digest: c.Digest, hash: sha256.New()}
		m.sharing.incoming[key] = x
	}
	if c.Size != x.size || c.Digest != x.digest {
		return v, changed
	}
	x.expires = now.Add(10 * time.Minute)
	if len(c.Data) > 0 {
		if len(c.Data) != min(link.ChunkSize, c.Size-c.Offset) {
			return v, changed
		}
		switch {
		case c.Offset == len(x.data):
			x.data = append(x.data, c.Data...)
			x.hash.Write(c.Data)
		case c.Offset+len(c.Data) <= len(x.data) && bytes.Equal(x.data[c.Offset:c.Offset+len(c.Data)], c.Data):
		default:
			return v, changed
		}
	}
	if len(x.data) == x.size && hex.EncodeToString(x.hash.Sum(nil)) != x.digest {
		delete(m.sharing.incoming, key)
		return v, changed
	}
	reply.Offset = len(x.data)
	v.Chunk = &reply
	return v, nil
}
func (m *Model) uploaded(k transferKey, info link.Artifact) ([]byte, bool) {
	x := m.sharing.incoming[k]
	if x == nil || x.size != info.Size || len(x.data) != x.size || x.digest != info.Digest || time.Now().After(x.expires) {
		return nil, false
	}
	return x.data, true
}
