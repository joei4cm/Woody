package workflow

import "errors"

var ErrBudget = errors.New("cloud submission limit reached")

// A limit applies to generation attempts, not provider-specific currency.
// A zero limit permits only verified hits, existing receipts and local work.
// Older uncapped journals retain their original retry semantics.
type CloudBudget struct {
	Enabled     bool
	Limit, Used int
	Blocked     bool
}

func (b CloudBudget) Valid(count int) bool {
	return b == (CloudBudget{}) || b.Enabled && count > 0 && b.Limit >= 0 && b.Limit <= count && b.Used >= 0 && b.Used <= b.Limit
}

// Reserve all misses in a pair before dispatch. Persist reservations before
// the first upload and retain them after timeouts and ambiguous submissions.
func (r *Routine) reserveCloud(jobs ...int) (bool, error) {
	if !r.Budget.Enabled {
		return false, nil
	}
	needed := 0
	for _, i := range jobs {
		n := r.Steps[i]
		model := n.Model
		if n.Tool == "shot" {
			model = r.Image
		}
		if IsCloud(model) && n.Pending == nil && n.Output == "" {
			needed++
		}
	}
	if needed > r.Budget.Limit-r.Budget.Used {
		r.Budget.Blocked = true
		return false, ErrBudget
	}
	r.Budget.Used += needed
	return needed > 0, nil
}
