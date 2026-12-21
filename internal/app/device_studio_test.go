package app

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"woody/internal/link"
	"woody/internal/workflow"
)

func studioCommand(t *testing.T, c link.Client, op link.Operation) link.Command {
	t.Helper()
	v := fetchWork(t, c)
	op.Kind = "workflow"
	op.Confirmed = true
	op.Revision = v.Work.Revision
	return link.Command{Op: &op, Ticket: &link.WriteTicket{Sequence: v.Receipt.Sequence + 1, ID: rand.Text()}}
}

func TestStudioGrantAndRestart(t *testing.T) {
	m := workspaceModel(t)
	phone := trustedPair(t, m, true)
	reader := grantWork(t, m, false)
	other := trustedPair(t, m, true)
	m.openCreative("never project")
	m.saveOutput()
	if len(m.creative.files) != 1 {
		t.Fatal(m.creative.problem)
	}
	if v := fetchWork(t, phone).Work.Studio; v == nil || len(v.Items) != 0 {
		t.Fatal(v)
	}
	cmd := studioCommand(t, phone, link.Operation{Mode: "ics", Text: "2027-04-03 12:12-12:30 Phone plan"})
	if err := reader.Send(t.Context(), cmd); !errors.Is(err, link.ErrAccess) {
		t.Fatal(err)
	}
	if err := phone.Send(t.Context(), link.Command{Op: cmd.Op}); !errors.Is(err, link.ErrConflict) {
		t.Fatal("missing ticket", err)
	}
	if err := phone.Send(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}
	if err := phone.Send(t.Context(), cmd); !errors.Is(err, link.ErrConflict) {
		t.Fatal("duplicate", err)
	}
	waitFor(t, func() bool { return fetchWork(t, phone).Work.Studio.Active == "" })
	snap := fetchWork(t, phone)
	if snap.Receipt.State != link.Admitted || len(snap.Work.Studio.Items) != 1 {
		t.Fatal(snap.Work.Studio, snap.Receipt)
	}
	b, _ := json.Marshal(snap.Work.Studio)
	if bytes.Contains(b, []byte("Phone plan")) || bytes.Contains(b, []byte("Woody-")) {
		t.Fatal("leaked prompt or filename")
	}
	file := snap.Work.Studio.Items[0]
	if file.Format != "ics" || !file.Valid() {
		t.Fatal(file)
	}
	if len(fetchWork(t, other).Work.Studio.Items) > 0 {
		t.Fatal("cross-grant projection")
	}
	var out bytes.Buffer
	if err := other.FetchOutput(t.Context(), file, &out, nil); !errors.Is(err, link.ErrConflict) {
		t.Fatal("other", err)
	}
	if err := reader.FetchOutput(t.Context(), file, &out, nil); !errors.Is(err, link.ErrAccess) {
		t.Fatal("reader", err)
	}
	m.CloseSharing()
	next := NewModel(filepath.Join(filepath.Dir(m.appearancePath), "providers.json"))
	t.Cleanup(next.CloseSharing)
	if err := next.StartHost(t.Context()); err != nil {
		t.Fatal(err)
	}
	if v := fetchWork(t, phone).Work.Studio; v == nil || len(v.Items) != 1 || v.Items[0] != file {
		t.Fatal("lost index", v)
	}
	if err := phone.FetchOutput(t.Context(), file, &out, nil); err != nil || !strings.Contains(out.String(), "SUMMARY:Phone plan") {
		t.Fatal(err, out.String())
	}
	if len(fetchWork(t, other).Work.Studio.Items) != 0 {
		t.Fatal("different grant after restart")
	}
}

func TestStudioTransferRevocation(t *testing.T) {
	m := workspaceModel(t)
	client := grantWork(t, m, true)
	other := grantWork(t, m, true)
	dir, err := m.outputRoot(true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	name := "Woody-20261222-070000-ABCDEF234567.mp4"
	data := bytes.Repeat([]byte{37}, link.OutputBlock*2+300)
	if err = dir.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	d := m.sharing.host.Devices()[0]
	m.sendOutput(name, d)
	m.mu.Unlock()
	waitFor(t, func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.creative.cancel == nil })
	items := fetchWork(t, client).Work.Studio.Items
	if len(items) != 1 || len(fetchWork(t, other).Work.Studio.Items) != 0 {
		t.Fatal(items)
	}
	item := items[0]
	var buf bytes.Buffer
	if err = client.FetchOutput(t.Context(), item, &buf, nil); err != nil || !bytes.Equal(data, buf.Bytes()) {
		t.Fatal(err)
	}
	buf.Reset()
	data[0]++
	if err = dir.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = client.FetchOutput(t.Context(), item, &buf, nil); !errors.Is(err, link.ErrConflict) || buf.Len() != 0 {
		t.Fatal("file swapped", err, buf.Len())
	}
	data[0]--
	if err = dir.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	err = client.FetchOutput(t.Context(), item, &buf, func(n int) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if e := m.sharing.host.Revoke(d); e != nil {
			t.Error(e)
		}
	})
	if !errors.Is(err, link.ErrAccess) || buf.Len() != link.OutputBlock {
		t.Fatal(err, buf.Len())
	}
	if _, err = workflow.Block(dir, "../"+name, len(data), 0, 50); err == nil {
		t.Fatal("non-library path")
	}
	if _, err = workflow.Block(dir, name, len(data), -1, 50); err == nil {
		t.Fatal("negative offset")
	}
	if _, err = os.Stat(filepath.Join(dir.Name(), name)); err != nil {
		t.Fatal("deleted host file")
	}
}

func TestStudioRejectUnapproved(t *testing.T) {
	m := workspaceModel(t)
	c := grantWork(t, m, true)
	for _, o := range []link.Operation{
		{Mode: "png", Text: "example", Model: "unknown.safetensors"},
		{Mode: "mp4", Target: "Woody-20261222-070000-ABCDEF234567.png"},
		{Mode: "ics", Text: "2027-01-01 09:15-09:30 valid\ninvalid"},
		{Mode: "resume", Target: "../local.job"},
		{Mode: "md", Text: ""},
	} {
		if err := c.Send(t.Context(), studioCommand(t, c, o)); err == nil {
			t.Fatal(o)
		}
	}
	if v := fetchWork(t, c).Work.Studio; v.Active != "" || len(v.Items) > 0 {
		t.Fatal(v)
	}
}
