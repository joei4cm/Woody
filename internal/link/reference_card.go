package link

import "woody/internal/workflow"

// ReferenceCard is bound to an existing shared PNG, never a host path or
// another grant's inbox. Revision is issued by Woody on publication.
type ReferenceCard struct {
	ID, Revision string
	Scene        bool
	Card         workflow.Cue
}

func (r ReferenceCard) Valid() bool {
	return ticketID.MatchString(r.ID) && ticketID.MatchString(r.Revision) && r.Card.Name != "" && r.Card.Valid()
}
