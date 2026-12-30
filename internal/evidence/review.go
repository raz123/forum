package evidence

import (
	"fmt"

	"forum/internal/debate"
	"forum/internal/storage"
	"strings"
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
		var unreviewed []string
		for _, e := range s.Ledger.Entries {
			if e.Review == nil {
				unreviewed = append(unreviewed, e.ID)
			}
		}
		if len(unreviewed) > 0 {
			listed := unreviewed
			suffix := ""
			if len(listed) > 10 {
				suffix = fmt.Sprintf(", ... (+%d more)", len(listed)-10)
				listed = listed[:10]
			}
			return fmt.Errorf("cannot freeze: %d unreviewed evidence entries: %s%s", len(unreviewed), strings.Join(listed, ", "), suffix)
		}
		s.Ledger.Frozen = true
		s.Ledger.FrozenAt = storage.NowUTC()
		s.State.Phase = debate.PhaseVoting
		debate.AddAudit(s, "evidence_freeze", "ledger frozen; phase=voting")
		return s.Save()
	})
}

// ApplyReviews applies reviews in order via ReviewEvidence. On the first
// error it stops and returns the count applied so far plus the wrapped
// error; earlier reviews remain applied (partial apply).
func ApplyReviews(s *debate.Session, reviews []debate.ReviewInput) (int, error) {
	applied := 0
	for _, r := range reviews {
		if err := ReviewEvidence(s, r.ID, r.Outcome, r.Source, r.Note); err != nil {
			return applied, fmt.Errorf("review %s: %w", r.ID, err)
		}
		applied++
	}
	return applied, nil
}
