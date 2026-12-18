package app

import (
	"bytes"
	"crypto/rand"
	"testing"
	"time"
	"woody/internal/link"
)

func TestDistributedChunks(t *testing.T) {
	var m Model
	m.sharing.incoming = make(map[transferKey]*upload)
	dev := &link.Device{Full: true}
	data := bytes.Repeat([]byte{73}, link.ChunkSize+1)
	a := link.Describe(data, "file")
	b := link.Chunk{ID: rand.Text(), Size: a.Size, Digest: a.Digest, Data: data[:link.ChunkSize]}
	k := transferKey{dev, b.ID, false}
	for range 2 {
		v, err := m.transfer(dev, &b)
		if err != nil || v.Chunk.Offset != link.ChunkSize {
			t.Fatal("first chunk or duplicate", err)
		}
	}
	b.Data = bytes.Repeat([]byte{74}, link.ChunkSize)
	if _, err := m.transfer(dev, &b); err == nil {
		t.Fatal("accepted conflicting replay")
	}
	b.Data = []byte{72}
	b.Offset = link.ChunkSize
	if _, err := m.transfer(dev, &b); err == nil || m.sharing.incoming[k] != nil {
		t.Fatal("corrupt digest kept")
	}
	b.Offset, b.Data = 0, data[:link.ChunkSize]
	if _, err := m.transfer(dev, &b); err != nil {
		t.Fatal(err)
	}
	b.Offset, b.Data = link.ChunkSize, data[link.ChunkSize:]
	if _, err := m.transfer(&link.Device{Full: true}, &b); err == nil {
		t.Fatal("resumed another grant")
	}
	if _, err := m.transfer(dev, &b); err != nil {
		t.Fatal(err)
	}
	if got, ok := m.uploaded(k, a); !ok || !bytes.Equal(got, data) {
		t.Fatal("missing content")
	}
	m.sharing.incoming[k].expires = time.Now().Add(-time.Minute)
	if _, ok := m.uploaded(k, a); ok {
		t.Fatal("expired content")
	}
}
