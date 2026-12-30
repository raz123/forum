package evidence

import (
	"fmt"

	"forum/internal/debate"
	"forum/internal/storage"
)

// ReviewRubric is the evidence-review standard (defined in debate to avoid an import cycle).
const ReviewRubric = debate.ReviewRubric

// ReviewEvidence records the adjudication of one ledger entry. It requires
// phase evidence_review with an unfrozen ledger and an outcome from
// {supports, contradicts, inconclusive, unreviewed}; source defaults to
// the entry's own source when empty. Runs under the session lock, audits
// the event and persists state plus ledger.
func ReviewEvidence(s *debate.Session, id, outcome, source, note string) error {
	return debate.WithLock(s, func() error {
		if s.State.Phase != debate.PhaseEvidenceReview {
			return fmt.Errorf("evidence review requires phase %s, current phase is %s",
				debate.PhaseEvidenceReview, s.State.Phase)
		}
		if s.Ledger.Frozen {
			return fmt.Errorf("evidence ledger is frozen")
		}
		if !validOutcome(outcome) {
			return fmt.Errorf("invalid review outcome %q (want supports|contradicts|inconclusive|unreviewed)", outcome)
		}
		idx := findEntry(s, id)
		if idx < 0 {
			return fmt.Errorf("evidence entry %q not found", id)
		}
		if source == "" {
			source = s.Ledger.Entries[idx].Source
		}
		s.Ledger.Entries[idx].Review = &debate.Review{
			Outcome:    outcome,
			Source:     source,
			Note:       note,
			ReviewedAt: storage.NowUTC(),
		}
		debate.AddAudit(s, "evidence_review", fmt.Sprintf("id=%s outcome=%s", id, outcome))
		return s.Save()
	})
}

// FreezeEvidence freezes the ledger and moves the session to the voting
// phase. It requires phase evidence_review and an unfrozen ledger, runs
// under the session lock, audits the event and persists.
func FreezeEvidence(s *debate.Session) error {
	return debate.WithLock(s, func() error {
		if s.State.Phase != debate.PhaseEvidenceReview {
			return fmt.Errorf("evidence freeze requires phase %s, current phase is %s",
				debate.PhaseEvidenceReview, s.State.Phase)
		}
		if s.Ledger.Frozen {
			return fmt.Errorf("evidence ledger is already frozen")
		}
		s.Ledger.Frozen = true
		s.Ledger.FrozenAt = storage.NowUTC()
		s.State.Phase = debate.PhaseVoting
		debate.AddAudit(s, "evidence_freeze", "ledger frozen; phase=voting")
		return s.Save()
	})
}
