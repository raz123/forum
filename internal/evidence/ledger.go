// Package evidence implements the evidence review steps of the debate
// protocol: adjudicating ledger entries during the evidence_review phase
// and freezing the ledger before voting. All mutations go through
// debate.WithLock and persist with Session.Save while holding the lock.
package evidence

import "forum/internal/debate"

// reviewOutcomes is the frozen set of admissible review outcomes.
var reviewOutcomes = map[string]bool{
	"supports":     true,
	"contradicts":  true,
	"inconclusive": true,
	"unreviewed":   true,
}

func validOutcome(outcome string) bool { return reviewOutcomes[outcome] }

// findEntry returns the index of the ledger entry with the given id, or -1.
func findEntry(s *debate.Session, id string) int {
	for i := range s.Ledger.Entries {
		if s.Ledger.Entries[i].ID == id {
			return i
		}
	}
	return -1
}
