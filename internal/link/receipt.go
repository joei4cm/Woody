package link

import "regexp"

// One independent, monotonic admission slot per grant. A stale request
// cannot run even after subsequent receipts have replaced its identifier.
// The receipt attests to admission only, never to completion of a job.
type WriteTicket struct {
	Sequence uint64
	ID       string
}
type Receipt struct {
	WriteTicket
	State string
}

const (
	CheckReceipt = "check-receipt"
	Admitted     = "admitted"
	NotAccepted  = "not-accepted"
	Uncertain    = "uncertain"
)

var ticketID = regexp.MustCompile("^[A-Z2-7]{26}$")

func (h *Host) reserve(d *Device, t WriteTicket, state string) int {
	if !ticketID.MatchString(t.ID) || t.Sequence == 0 || t.Sequence != d.receipt.Sequence+1 {
		return 409
	}
	previous := d.receipt
	d.receipt = Receipt{t, state}
	if Trusted(d.Expires) && h.persist() != nil {
		d.receipt = previous
		return 503
	}
	return 0
}
