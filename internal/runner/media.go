package runner

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
)

// Media is a candidate, not a trusted file. The destination must validate
// its contents before publication. Never resolve an adapter-supplied URI.
type Media struct {
	MIME string
	Data []byte
}

type contentBlock struct {
	Type, Text, Data, MimeType string
	Resource                   struct{ MimeType, Blob string }
}

type mediaCollector struct {
	items   []Media
	skipped int
	bytes   int
	seen    map[[32]byte]bool
}

func (m *mediaCollector) tool(raw json.RawMessage) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('[') {
		return
	}
	for i := 0; dec.More() && i < 64; i++ {
		var item struct {
			Type    string
			Content contentBlock
		}
		if dec.Decode(&item) != nil {
			return
		}
		if item.Type == "content" && item.Content.Type != "text" {
			m.add(item.Content)
		}
	}
}

func (m *mediaCollector) add(b contentBlock) {
	const limit = 8 << 20
	switch b.Type {
	case "resource":
		b.MimeType, b.Data = b.Resource.MimeType, b.Resource.Blob
	case "image", "audio", "video":
		if !strings.HasPrefix(b.MimeType, b.Type+"/") {
			m.skipped++
			return
		}
	default:
		m.skipped++
		return
	}
	switch b.MimeType {
	case "image/png", "image/jpeg", "image/webp", "audio/wav", "audio/x-wav", "video/mp4":
	default:
		m.skipped++
		return
	}
	if len(b.Data) == 0 || len(b.Data) > base64.StdEncoding.EncodedLen(limit) || len(m.items) >= 4 {
		m.skipped++
		return
	}
	data, err := base64.StdEncoding.Strict().DecodeString(b.Data)
	if err != nil || len(data) == 0 || len(data) > limit || m.bytes+len(data) > 16<<20 {
		m.skipped++
		return
	}
	hash := sha256.Sum256(data)
	if m.seen == nil {
		m.seen = make(map[[32]byte]bool)
	}
	if !m.seen[hash] {
		m.seen[hash] = true
		m.items = append(m.items, Media{b.MimeType, data})
		m.bytes += len(data)
	}
}
