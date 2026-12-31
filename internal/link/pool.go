package link

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// Pool is an explicit execution policy. A normal host selection still uses
// the interactive, device-mediated protocol.
const Pool = "pool"
const Auto = "auto"
const Borrow = "borrow:"

// A capability identifies a specific grant and member configuration, never
// a portable credential. Requests also require the paired project's key.
type Loan struct{ ID, Name string }

type Machine struct {
	Loan                                *Loan  `json:",omitempty"`
	Lending                             string `json:",omitempty"`
	Node, Name, Platform, Project       string
	Online, Ready, Compatible, Incoming bool
	Writers                             []Preset
	Until                               time.Time
}
type Activity struct {
	Round, Pending, Delivered      int    `json:",omitempty"`
	Steering                       string `json:",omitempty"`
	Retry                          bool   `json:",omitempty"`
	Goal                           string `json:",omitempty"`
	ID, Name, State, Member, Scope string
	Size, Sent                     int
}
type Cluster struct {
	Nodes   []Machine
	Tasks   []Activity
	Bytes   int64
	Warning string
}
type Query struct {
	Op, ID, Base, Repo string
	Job                *Dispatch `json:",omitempty"`
	Block              *Chunk    `json:",omitempty"`
}
type Reply struct {
	Text   string `json:",omitempty"`
	State  string
	Info   *Machine    `json:",omitempty"`
	Result *PeerResult `json:",omitempty"`
	Block  *Chunk      `json:",omitempty"`
}
type packet struct {
	From, To, Nonce string
	Sent            int64
	Query           Query
	Signature       []byte
}
type answer struct {
	Reply     Reply
	Signature []byte
}

func seal(kind string, fields ...any) []byte {
	b, _ := json.Marshal([]any{"woody/pool/v1", kind, fields})
	return b
}
func (p packet) message() []byte           { return seal("request", p.From, p.To, p.Nonce, p.Sent, p.Query) }
func (p packet) response(r Reply) []byte   { return seal("response", p.Signature, r) }
func identity(k ed25519.PrivateKey) string { return hex.EncodeToString(k.Public().(ed25519.PublicKey)) }
func verify(node string, msg, sig []byte) bool {
	k, e := hex.DecodeString(node)
	return e == nil && len(k) == ed25519.PublicKeySize && ed25519.Verify(k, msg, sig)
}

// Only this small protocol is reachable by a project key. It has no
// conversation, approval, member management or publication operations.
func Direct(ctx context.Context, endpoint, node string, key ed25519.PrivateKey, q Query) (Reply, error) {
	base, e := Endpoint(endpoint)
	if e != nil {
		return Reply{}, e
	}
	p := packet{From: identity(key), To: node, Nonce: rand.Text(), Sent: time.Now().Unix(), Query: q}
	p.Signature = ed25519.Sign(key, p.message())
	var a answer
	if e = request(ctx, base, "pool", p.Nonce, p, &a); e != nil {
		return Reply{}, e
	}
	if !verify(node, p.response(a.Reply), a.Signature) {
		return Reply{}, ErrAccess
	}
	return a.Reply, nil
}

type PoolHandler func(context.Context, string, Query) (Reply, error)

func (h *Host) pool(w http.ResponseWriter, r *http.Request, nonce string) {
	var p packet
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	d.DisallowUnknownFields()
	now := time.Now().Unix()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF || p.Nonce != nonce || p.Sent < now-90 || p.Sent > now+90 || !verify(p.From, p.message(), p.Signature) {
		w.WriteHeader(403)
		return
	}
	h.lock.Lock()
	f, key := h.Pool, h.Key
	allowed := !h.closed && f != nil && len(key) == ed25519.PrivateKeySize && p.To == identity(key)
	h.lock.Unlock()
	if !allowed {
		w.WriteHeader(403)
		return
	}
	v, e := f(r.Context(), p.From, p.Query)
	if e != nil {
		w.WriteHeader(403)
		return
	}
	json.NewEncoder(w).Encode(answer{v, ed25519.Sign(key, p.response(v))})
}
