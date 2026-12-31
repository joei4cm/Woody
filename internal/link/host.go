package link

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Device struct {
	waitingCanvas     string
	receipt           Receipt
	displayID         string
	subscription      Subscription
	route             string
	ctx               context.Context
	cancel            context.CancelFunc
	pushFailed        bool
	Name              string
	Control, Full     bool
	Expires, LastSeen time.Time
	digest            [32]byte
	revoked           bool
}

// DisplayID is a non-secret label to tell equally named devices apart.
// Generated independently of credentials, accessed under the host lock.
func (d *Device) DisplayID() string {
	if d.displayID == "" {
		d.displayID = rand.Text()[:6]
	}
	return d.displayID
}

func (d *Device) CanReceiveDraft() bool {
	return d != nil && d.Control && d.Full && !d.revoked && time.Now().Before(d.Expires)
}

// The supplied lock also guards the host project. Authentication, scope
// checks, action admission and disconnect are serialized with local input.
// Request and response I/O always happen outside that lock.
type Host struct {
	PreviewNode            func(*Device, OutputRead) (NodePreview, error)
	previewActive          bool
	canvasChanged          map[string]chan struct{}
	Push                   PushStatus
	Key                    ed25519.PrivateKey
	Pool                   PoolHandler
	lock                   sync.Locker
	serve                  *http.Server
	nearby, tailnet        *nearbyServer
	directory              directoryState
	Discover               func(context.Context) ([]Peer, bool)
	Address                string
	Code                   string
	Until                  time.Time
	control, full, trusted bool
	SaveTrusted            func([]TrustedDevice) error
	GitHub                 func(*Device, GitHubRequest) (GitHubView, error)
	CanvasSync             func(*Device, CanvasSync) (LiveCanvas, error)
	ReadOutput             func(*Device, OutputRead) ([]byte, error)
	OnRevoke               func(*Device)
	WorkView               func(Snapshot) *Workbench
	WorkAction             func(*Device, Operation) error
	DeviceView             func(*Device, *Workbench)
	devices                []*Device
	closed                 bool
	snapshot               func() Snapshot
	apply                  func(Command) bool
	notify                 func()
	LastAction             string
}

func Listen(lock sync.Locker, snapshot func() Snapshot, apply func(Command) bool, notify func()) (*Host, error) {
	return ListenPort("0", lock, snapshot, apply, notify)
}
func ListenPort(port string, lock sync.Locker, snapshot func() Snapshot, apply func(Command) bool, notify func()) (*Host, error) {
	ln, e := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", port))
	if e != nil {
		return nil, e
	}
	h := &Host{lock: lock, Address: "http://" + ln.Addr().String(), snapshot: snapshot, apply: apply, notify: notify}
	h.serve = &http.Server{Handler: h, ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192}
	go func() { _ = h.serve.Serve(ln) }()
	return h, nil
}

// Call host management methods while holding the host lock.
func (h *Host) Close() {
	h.closed = true
	h.StopNearby()
	for _, d := range h.devices {
		h.release(d)
	}
	h.devices = nil
	h.Code = ""
	h.serve.Close()
}
func (h *Host) Invite(control bool) {
	h.Code = rand.Text()
	h.Until = time.Now().Add(5 * time.Minute)
	h.control, h.full, h.trusted = control, false, false
}
func (h *Host) InviteFull() { h.Invite(true); h.full = true }
func (h *Host) release(d *Device) {
	if d.waitingCanvas != "" {
		h.CanvasChanged(d.waitingCanvas)
	}
	d.cancelPush()
	if !d.revoked && h.OnRevoke != nil {
		h.OnRevoke(d)
	}
}
func (h *Host) Revoke(d *Device) error {
	// Stop access immediately. Keep the row available for retry until
	// removal has also reached disk.
	h.release(d)
	d.revoked = true
	if Trusted(d.Expires) {
		if err := h.persist(); err != nil {
			return err
		}
	}
	h.devices = slices.DeleteFunc(h.devices, func(item *Device) bool { return item == d })
	return nil
}
func (h *Host) Devices() []*Device {
	now := time.Now()
	h.devices = slices.DeleteFunc(h.devices, func(item *Device) bool {
		if !now.Before(item.Expires) {
			h.release(item)
			return true
		}
		return false
	})
	if !now.Before(h.Until) {
		h.Code = ""
	}
	return h.devices
}

func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.serveHTTP(w, r, "")
}
func (h *Host) serveHTTP(w http.ResponseWriter, r *http.Request, pin string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if r.Method == "GET" && r.URL.Path == path+"invite" && r.Header.Get("Origin") == "" && r.URL.RawQuery == "" {
		h.preview(w, r, pin)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(token) != 26 || r.Header.Get("Origin") != "" || r.URL.RawQuery != "" {
		w.WriteHeader(401)
		return
	}
	var cmd Command
	var canvas CanvasSync
	var read OutputRead
	var gh GitHubRequest
	var pair pairing
	var sub Subscription
	var input any
	limit := int64(32 << 10)
	switch r.Method + " " + r.URL.Path {
	case "POST " + path + "canvas":
		input = &canvas
		limit = 256 << 10
	case "POST " + path + "output", "POST " + path + "node-preview":
		input = &read
	case "POST " + path + "pool":
		h.pool(w, r, token)
		return
	case "GET " + path + "directory":
		h.directoryRequest(w, r, token, pin)
		return
	case "GET " + path + "snapshot":
	case "POST " + path + "result":
		input = &gh
		limit = 256 << 10
	case "POST " + path + "github":
		input = &gh
	case "POST " + path + "push":
		input = &sub
	case "POST " + path + "pair":
		input = &pair
	case "POST " + path + "control":
		input = &cmd
		limit = 256 << 10 // bounded graph with per-node masks
	case "POST " + path + "disconnect":
		input = &struct{}{}
	default:
		w.WriteHeader(404)
		return
	}
	if input != nil {
		reader := &io.LimitedReader{R: http.MaxBytesReader(w, r.Body, limit), N: limit + 1}
		d := json.NewDecoder(reader)
		d.DisallowUnknownFields()
		if d.Decode(input) != nil || d.Decode(new(any)) != io.EOF ||
			input == &cmd && !validControlPayload(cmd.Op, limit+1-reader.N) {
			w.WriteHeader(400)
			return
		}
	}
	if r.Context().Err() != nil {
		return
	}
	status, data := h.handle(token, r.URL.Path, pair, cmd, gh, sub, read, canvas)
	if work, ok := data.(previewRequest); ok {
		status, data = h.renderNodePreview(r.Context(), work)
	}
	if wait, ok := data.(canvasWait); ok {
		h.waitCanvas(r.Context(), wait)
		if r.Context().Err() != nil {
			return
		}
		canvas.Wait, canvas.Track = false, false
		status, data = h.handle(token, r.URL.Path, pair, cmd, gh, sub, read, canvas)
	}
	w.WriteHeader(status)
	if data != nil {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(data)
	}
}

func validControlPayload(op *Operation, size int64) bool {
	if op != nil && op.Canvas != nil {
		return op.Kind == "workflow" && op.Mode == "canvas-save"
	}
	return size <= 32<<10
}

func (h *Host) handle(token, op string, pair pairing, cmd Command, gh GitHubRequest, sub Subscription, read OutputRead, canvas CanvasSync) (status int, result any) {
	h.lock.Lock()
	defer h.lock.Unlock()
	if h.closed {
		return 401, nil
	}
	clients := h.Devices()
	now := time.Now()
	if op == path+"pair" {
		if subtle.ConstantTimeCompare([]byte(token), []byte(h.Code)) != 1 || len(clients) >= 16 {
			return 401, nil
		}
		if pair.Scope != "" && pair.Scope != h.scope() {
			return 409, nil
		}
		name := strings.TrimSpace(pair.Name)
		if name == "" || len(name) > 96 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return 400, nil
		}
		h.Code = ""
		g := grant{Token: rand.Text(), Expires: now.Add(TemporaryGrant), Paths: h.paths()}
		if g.Paths != nil && (!h.control || !h.full) {
			g.Paths.Directory = false
		}
		if h.trusted {
			g.Expires = permanent
		}
		h.devices = append(clients, &Device{Name: name, Control: h.control, Full: h.full, Expires: g.Expires, LastSeen: now, digest: sha256.Sum256([]byte(g.Token))})
		if h.trusted && h.persist() != nil {
			h.devices = clients
			h.notify()
			return 503, nil
		}
		h.notify()
		return 200, g
	}
	digest := sha256.Sum256([]byte(token))
	for _, device := range clients {
		if device.revoked || subtle.ConstantTimeCompare(digest[:], device.digest[:]) != 1 {
			continue
		}
		device.LastSeen = now
		ticket := cmd.Ticket
		if op == path+"github" {
			ticket = gh.Ticket
		}
		if ticket != nil {
			if !device.Full || !device.Control {
				return 403, nil
			}
			if op == path+"control" && cmd.Action == CheckReceipt {
				// Fence a delayed request under the same lock that admits it.
				if device.receipt.WriteTicket == *ticket {
					return 204, nil
				}
				if status := h.reserve(device, *ticket, NotAccepted); status != 0 {
					return status, nil
				}
				return 204, nil
			}
			if status := h.reserve(device, *ticket, Uncertain); status != 0 {
				return status, nil
			}
			defer func() {
				// A persisted reservation remains uncertain if the process
				// exits before recording the outcome. Never infer success.
				if status == 0 {
					return
				}
				device.receipt.State = NotAccepted
				if status >= 200 && status < 300 {
					device.receipt.State = Admitted
				}
				if Trusted(device.Expires) && h.persist() != nil {
					device.receipt.State = Uncertain
				}
			}()
		}
		switch op {
		case path + "canvas":
			if !device.CanReceiveDraft() || h.CanvasSync == nil {
				return 403, nil
			}
			view, err := h.CanvasSync(device, canvas)
			if err == ErrAccess {
				return 403, nil
			}
			if err != nil {
				return 409, nil
			}
			if canvas.Wait && !canvas.Compare && !canvas.History && canvas.Preview == "" && canvas.Graph == nil &&
				canvas.Version == view.Version && (canvas.Meta == "" || canvas.Meta == view.Meta) &&
				canvas.Submitted == view.Submitted && (!(canvas.Track || canvas.Presence != "") || canvas.Presence == view.Presence) && device.waitingCanvas == "" {
				if h.canvasChanged == nil {
					h.canvasChanged = make(map[string]chan struct{})
				}
				if h.canvasChanged[view.ID] == nil {
					h.canvasChanged[view.ID] = make(chan struct{})
				}
				device.waitingCanvas = view.ID
				return 200, canvasWait{h.canvasChanged[view.ID], device}
			}
			if view.Applied {
				h.notify()
			}
			return 200, view
		case path + "node-preview":
			if !device.CanReceiveDraft() || h.PreviewNode == nil {
				return 403, nil
			}
			if h.previewActive && (read.Poster || read.Audio != nil) {
				return 429, nil
			}
			if h.previewActive || read.Offset != 0 {
				return 409, nil
			}
			work, err := h.PreviewNode(device, read)
			if err != nil || work.Render == nil || work.Current == nil {
				return 409, nil
			}
			h.previewActive = true
			return 200, previewRequest{work, device}
		case path + "output":
			if !device.CanReceiveDraft() || h.ReadOutput == nil {
				return 403, nil
			}
			data, err := h.ReadOutput(device, read)
			if err != nil {
				return 409, nil
			}
			return 200, data
		case path + "push":
			return h.setPush(device, sub, token), nil
		case path + "result", path + "github":
			if op == path+"result" && gh.Action != "receive" && gh.Action != "work-receive" && gh.Action != "peer-start" && gh.Action != "transfer" {
				return 400, nil
			}
			if !device.Control || !device.Full || h.GitHub == nil {
				return 403, nil
			}
			view, err := h.GitHub(device, gh)
			if err != nil {
				return 422, err.Error()
			}
			if gh.Action != "" && gh.Action != "peer-read" && gh.Action != "transfer" && gh.Action != "diff-page" {
				audit := now.Format("15:04:05") + " · " + device.Name + " · "
				switch gh.Action {
				case "peer-start", "peer-stop", "peer-allow", "peer-deny", "work-receive", "work-takeover":
					h.LastAction = audit + "Woody · " + gh.Action
				case "takeover", "receive", "confirm", "allow", "deny", "cancel":
					h.LastAction = audit + "GitHub · " + gh.Action
				}
				h.notify()
			}
			return 200, view
		case path + "snapshot":
			view := h.snapshot()
			view.Paths = h.paths()
			if view.Paths != nil && !device.CanReceiveDraft() {
				view.Paths.Directory = false
			}
			view.Control = device.Control
			view.Receipt = nil
			if device.Full && device.Control {
				copy := device.receipt
				view.Receipt = &copy
			}
			if device.Full && h.WorkView != nil {
				view.Work = h.WorkView(view)
				if view.Work != nil && Trusted(device.Expires) {
					view.Work.Push = h.pushStatus(device)
				}
				if view.Work != nil && h.DeviceView != nil {
					h.DeviceView(device, view.Work)
				}
			}
			if !device.Control {
				view.CanPlan, view.CanConfirm, view.CanCancel = false, false, false
			}
			return 200, view
		case path + "disconnect":
			if h.Revoke(device) != nil {
				return 503, nil
			}
			h.notify()
			return 204, nil
		case path + "control":
			if !device.Control {
				return 403, nil
			}
			if cmd.Op != nil {
				if !device.Full || h.WorkAction == nil {
					return 403, nil
				}
				if (cmd.Op.Kind == "workflow" || cmd.Op.Kind == "learning" || cmd.Op.Kind == "arena") && ticket == nil {
					return 409, nil
				}
				label, ok := Actions[cmd.Op.Kind]
				if !ok || cmd.Action != "" || cmd.Op.Revision == "" {
					return 409, nil
				}
				if err := h.WorkAction(device, *cmd.Op); err != nil {
					return 422, err.Error()
				}
				h.LastAction = now.Format("15:04:05") + " · " + device.Name + " · " + label
				h.notify()
				return 204, nil
			}
			if cmd.Action != Plan && cmd.Action != Confirm && cmd.Action != Cancel {
				return 409, nil
			}
			if cmd.Action == Plan && (strings.TrimSpace(cmd.Goal) == "" || len(cmd.Goal) > 6000) {
				return 400, nil
			}
			if cmd.Version == "" || !h.apply(cmd) {
				return 409, nil
			}
			h.LastAction = now.Format("15:04:05") + " · " + device.Name + " · " + map[string]string{Plan: "提交计划", Confirm: "确认执行", Cancel: "请求停止"}[cmd.Action]
			h.notify()
			return 204, nil
		}
	}
	return 401, nil
}
