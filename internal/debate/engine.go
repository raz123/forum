package debate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"forum/internal/storage"
)

// Path helpers for the on-disk session layout.
func configPath(dir string) string { return filepath.Join(dir, "config.json") }
func statePath(dir string) string  { return filepath.Join(dir, "state.json") }
func ledgerPath(dir string) string { return filepath.Join(dir, "evidence", "ledger.json") }
func submissionPath(dir string, round int, side string) string {
	return filepath.Join(dir, "inbox", fmt.Sprintf("round-%02d", round), side+".json")
}
func transcriptPath(dir string, round int) string {
	return filepath.Join(dir, "transcript", fmt.Sprintf("round-%02d.json", round))
}
func ballotPath(dir string, side string) string {
	return filepath.Join(dir, "inbox", "ballot", side+".json")
}
func ratificationPath(dir string, side string) string {
	return filepath.Join(dir, "inbox", "ratification", side+".json")
}

func validSide(side string) bool { return side == SideFor || side == SideAgainst }
func validEvaluatorSide(side string, cfg Config) bool {
	if side == SideNeutral {
		return cfg.NeutralEvaluator
	}
	return validSide(side)
}

func requiredEvaluators(cfg Config) []string {
	out := []string{SideFor, SideAgainst}
	if cfg.NeutralEvaluator {
		out = append(out, SideNeutral)
	}
	return out
}

// roundTranscript is the on-disk shape of transcript/round-NN.json.
type roundTranscript struct {
	Round       int                `json:"round"`
	Submissions []StoredSubmission `json:"submissions"`
}

// Create bootstraps a new session in dir. The motion is mandatory; rounds
// defaults to 4 when 0 (explicit values must be in 1..10), rubric defaults
// to "balanced" and must be a known Rubrics key whose weights sum to 1.
// The directory must not exist or must be empty. It writes config.json
// (with the computed config_hash), state.json (phase debating,
// current_round 1) and an empty evidence/ledger.json, plus the
// inbox/outbox/transcript/evidence directories.
func Create(dir string, motion string, opts CreateOptions) (*Session, error) {
	if strings.TrimSpace(motion) == "" {
		return nil, errors.New("motion must be non-empty")
	}
	rounds := opts.Rounds
	if rounds == 0 {
		rounds = 4
	}
	if rounds < 1 || rounds > 10 {
		return nil, fmt.Errorf("rounds must be in 1..10, got %d", opts.Rounds)
	}
	rubric := opts.Rubric
	if rubric == "" {
		rubric = "balanced"
	}
	weights, ok := Rubrics[rubric]
	if !ok {
		return nil, fmt.Errorf("unknown rubric %q", rubric)
	}
	if err := validateWeights(weights); err != nil {
		return nil, fmt.Errorf("rubric %q: %w", rubric, err)
	}
	// The directory must not exist, or exist but be empty.
	if fi, err := os.Stat(dir); err == nil {
		if !fi.IsDir() {
			return nil, fmt.Errorf("%s exists and is not a directory", dir)
		}
		entries, rerr := os.ReadDir(dir)
		if rerr != nil {
			return nil, rerr
		}
		if len(entries) > 0 {
			return nil, fmt.Errorf("directory %s already exists and is not empty", dir)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	for _, sub := range []string{"inbox", "outbox", "transcript", "evidence"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}

	cfg := Config{
		Motion:                motion,
		Rounds:                rounds,
		Rubric:                rubric,
		Weights:               weights,
		Scope:                 opts.Scope,
		Instructions:          opts.Instructions,
		EvidenceFloor:         opts.EvidenceFloor,
		NeutralEvaluator:      opts.NeutralEvaluator,
		RequireJustifications: opts.RequireJustifications,
		CreatedAt:             storage.NowUTC(),
	}
	cfg.ConfigHash = ConfigHashOf(cfg)

	st := State{
		DebateID:     debateIDFromDir(dir),
		Phase:        PhaseDebating,
		CurrentRound: 1,
		ConfigHash:   cfg.ConfigHash,
		ModelConfig:  map[string]ModelConfig{},
		Audit: []AuditEntry{{
			Event:  "create",
			At:     storage.NowUTC(),
			Detail: fmt.Sprintf("motion=%q rounds=%d rubric=%s", motion, rounds, rubric),
		}},
		Ballots:       map[string]Ballot{},
		Ratifications: map[string]Ratification{},
	}
	s := &Session{
		Dir:    dir,
		Config: cfg,
		State:  st,
		Ledger: Ledger{Entries: []EvidenceEntry{}},
	}
	if err := storage.AtomicWriteJSON(configPath(dir), cfg); err != nil {
		return nil, err
	}
	if err := s.Save(); err != nil {
		return nil, err
	}
	return s, nil
}

// LoadSession reads config.json, state.json and evidence/ledger.json and
// verifies that ConfigHashOf(config) matches both config.config_hash and
// state.config_hash; a mismatch fails with a "TAMPERED" error. LoadSession
// never takes the session lock.
func LoadSession(dir string) (*Session, error) {
	var cfg Config
	var st State
	var led Ledger
	if err := storage.ReadJSON(configPath(dir), &cfg); err != nil {
		return nil, err
	}
	if err := storage.ReadJSON(statePath(dir), &st); err != nil {
		return nil, err
	}
	if err := storage.ReadJSON(ledgerPath(dir), &led); err != nil {
		return nil, err
	}
	rec := ConfigHashOf(cfg)
	if rec != cfg.ConfigHash {
		return nil, fmt.Errorf("TAMPERED: config.json config_hash mismatch (stored %s, recomputed %s)", cfg.ConfigHash, rec)
	}
	if rec != st.ConfigHash {
		return nil, fmt.Errorf("TAMPERED: state.json config_hash mismatch (stored %s, recomputed %s)", st.ConfigHash, rec)
	}
	return &Session{Dir: dir, Config: cfg, State: st, Ledger: led}, nil
}

// Save atomically persists state.json and evidence/ledger.json (never
// config.json). It does NOT acquire the session lock: callers must
// already hold it via WithLock, which every exported mutating operation
// does. Calling Save without the lock is only safe when no other writer
// can be active (e.g. right after Create).
func (s *Session) Save() error {
	if err := storage.AtomicWriteJSON(statePath(s.Dir), s.State); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	if err := storage.AtomicWriteJSON(ledgerPath(s.Dir), s.Ledger); err != nil {
		return fmt.Errorf("save ledger: %w", err)
	}
	return nil
}

// LoadSubmission reads one round/side submission. ok is false when the
// file does not exist.
func LoadSubmission(s *Session, round int, side string) (StoredSubmission, bool, error) {
	var sub StoredSubmission
	err := storage.ReadJSON(submissionPath(s.Dir, round, side), &sub)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return sub, false, nil
		}
		return sub, false, err
	}
	return sub, true, nil
}

// AllSubmissions returns every existing submission for rounds
// 1..current_round, ordered by round and, within a round, FOR before
// AGAINST. Missing files are skipped (VerifySession reports them).
func AllSubmissions(s *Session) ([]StoredSubmission, error) {
	out := []StoredSubmission{}
	for round := 1; round <= s.State.CurrentRound; round++ {
		for _, side := range []string{SideFor, SideAgainst} {
			sub, ok, err := LoadSubmission(s, round, side)
			if err != nil {
				return nil, err
			}
			if ok {
				out = append(out, sub)
			}
		}
	}
	return out, nil
}

// BuildPacket builds the blind prompt for side in the current round. Only
// phases debating may build packets; history covers completed rounds
// (< current) and opponent_previous_argument is the opponent's round-1
// argument (nil in round 1). Current-round opponent material, ballots and
// ratifications are never included.
func BuildPacket(s *Session, side string) (Packet, error) {
	if !validSide(side) {
		return Packet{}, fmt.Errorf("invalid side %q", side)
	}
	if s.State.Phase != PhaseDebating {
		return Packet{}, fmt.Errorf("packet requires phase %s, current phase is %s", PhaseDebating, s.State.Phase)
	}
	round := s.State.CurrentRound
	p := Packet{
		DebateID:                 s.State.DebateID,
		ConfigHash:               s.Config.ConfigHash,
		Round:                    round,
		Side:                     side,
		Motion:                   s.Config.Motion,
		Scope:                    s.Config.Scope,
		Rubric:                   s.Config.Rubric,
		Weights:                  s.Config.Weights,
		History:                  []HistoryEntry{},
		Instructions:             s.Config.Instructions,
		RequiredOutput:           RequiredOutput{},
		EvidenceRules:            EvidenceRulesFor(s.Config),
		OpponentPreviousEvidence: []EvidenceEntry{},
		OpponentEvidenceIDs:      []string{},
	}
	p.RequiredOutput.ClaimResponses = []ClaimResponse{}
	for r := 1; r < round; r++ {
		for _, sd := range []string{SideFor, SideAgainst} {
			sub, ok, err := LoadSubmission(s, r, sd)
			if err != nil {
				return Packet{}, err
			}
			if ok {
				p.History = append(p.History, HistoryEntry{Round: r, Side: sd, Argument: sub.Argument})
			}
		}
	}
	if round > 1 {
		opponent := SideAgainst
		if side == SideAgainst {
			opponent = SideFor
		}
		sub, ok, err := LoadSubmission(s, round-1, opponent)
		if err != nil {
			return Packet{}, err
		}
		if ok {
			arg := sub.Argument
			p.OpponentPreviousArgument = &arg
			p.OpponentPreviousEvidence = append([]EvidenceEntry{}, sub.Evidence...)
			for _, e := range sub.Evidence {
				p.OpponentEvidenceIDs = append(p.OpponentEvidenceIDs, e.ID)
				p.RequiredOutput.ClaimResponses = append(p.RequiredOutput.ClaimResponses, ClaimResponse{EvidenceID: e.ID, Verdict: "accepted", Grounds: "..."})
			}

		}
	}
	return p, nil
}
func opponentSide(side string) string {
	if side == SideAgainst {
		return SideFor
	}
	return SideAgainst
}

func checkClaimCoverage(s *Session, side string, round int, sub Submission) error {
	if !s.Config.EvidenceFloor || round < 2 {
		return nil
	}
	opp, ok, err := LoadSubmission(s, round-1, opponentSide(side))
	if err != nil {
		return err
	}
	if !ok || len(opp.Evidence) == 0 {
		return nil
	}
	required := map[string]bool{}
	var requiredIDs []string
	for _, e := range opp.Evidence {
		required[e.ID] = true
		requiredIDs = append(requiredIDs, e.ID)
	}
	seen := map[string]bool{}
	for _, cr := range sub.ClaimResponses {
		if !required[cr.EvidenceID] {
			return fmt.Errorf("claim_responses: unknown evidence_id %q (not opponent previous-round evidence)", cr.EvidenceID)
		}
		seen[cr.EvidenceID] = true
	}
	var missing []string
	for _, id := range requiredIDs {
		if !seen[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("claim_responses: missing coverage for opponent evidence: %s", strings.Join(missing, ", "))
	}
	return nil
}

func disputedClaims(s *Session) ([]DisputedClaim, error) {
	subs, err := AllSubmissions(s)
	if err != nil {
		return nil, err
	}
	byID := map[string]EvidenceEntry{}
	for _, e := range s.Ledger.Entries {
		byID[e.ID] = e
	}
	out := []DisputedClaim{}
	for _, sub := range subs {
		for _, cr := range sub.ClaimResponses {
			if cr.Verdict != "disputed" {
				continue
			}
			entry, ok := byID[cr.EvidenceID]
			if !ok {
				continue
			}
			out = append(out, DisputedClaim{EvidenceID: cr.EvidenceID, Entry: entry, ChallengerSide: sub.Side, Grounds: cr.Grounds})
		}
	}
	return out, nil
}

// BuildReviewPacket builds the evidence-review prompt: ledger, disputed
// claims and the review rubric. Only the evidence_review phase may build it.
func BuildReviewPacket(s *Session) (ReviewPacket, error) {
	if s.State.Phase != PhaseEvidenceReview {
		return ReviewPacket{}, fmt.Errorf("review packet requires phase %s, current phase is %s", PhaseEvidenceReview, s.State.Phase)
	}
	dc, err := disputedClaims(s)
	if err != nil {
		return ReviewPacket{}, err
	}
	entries := append([]EvidenceEntry{}, s.Ledger.Entries...)
	if entries == nil {
		entries = []EvidenceEntry{}
	}
	return ReviewPacket{
		DebateID:       s.State.DebateID,
		ConfigHash:     s.Config.ConfigHash,
		Motion:         s.Config.Motion,
		Entries:        entries,
		DisputedClaims: dc,
		ReviewRubric:   ReviewRubric,
	}, nil
}

func checkEvidenceFloor(s *Session, side string, round int, sub Submission) error {
	rules := EvidenceRulesFor(s.Config)
	hasCited := false
	counts := map[string]int{}
	for _, e := range s.Ledger.Entries {
		if e.Side == side {
			src := strings.TrimSpace(e.Source)
			if src != "" {
				counts[src]++
			}
		}
	}
	for i, e := range sub.Evidence {
		if len([]rune(strings.TrimSpace(e.Claim))) > rules.MaxClaimChars {
			return fmt.Errorf("evidence floor: side %s round %02d evidence[%d] claim exceeds %d chars (%d)", side, round, i, rules.MaxClaimChars, len([]rune(strings.TrimSpace(e.Claim))))
		}
		if e.Status == statusCited && strings.TrimSpace(e.Source) != "" {
			hasCited = true
		}
		src := strings.TrimSpace(e.Source)
		if src != "" {
			counts[src]++
			if counts[src] > rules.MaxReusePerSource {
				return fmt.Errorf("evidence floor: side %s round %02d source %q reused %d times (max %d)", side, round, src, counts[src], rules.MaxReusePerSource)
			}
		}
	}
	if !hasCited {
		return fmt.Errorf("evidence floor: side %s round %02d submission must contain at least one cited entry with a non-empty source", side, round)
	}
	return nil
}

// SubmitSubmission validates sub and records it for the current round.
// The inbox file is created exclusively (O_CREATE|O_EXCL), so a duplicate
// submission for the same round and side fails loudly. Evidence entries
// get ids "R<round>-<side>-<seq>" (seq within the submission, 1-based)
// and are appended to the ledger, which must not be frozen. Persists
// state and ledger under the session lock.
func SubmitSubmission(s *Session, side string, sub Submission) (StoredSubmission, error) {
	var stored StoredSubmission
	if !validSide(side) {
		return stored, fmt.Errorf("invalid side %q", side)
	}
	if errs := ValidateSubmission(sub); len(errs) > 0 {
		return stored, errs
	}
	err := WithLock(s, func() error {
		if s.State.Phase != PhaseDebating {
			return fmt.Errorf("submission requires phase %s, current phase is %s", PhaseDebating, s.State.Phase)
		}
		if s.Ledger.Frozen {
			return errors.New("evidence ledger is frozen")
		}
		round := s.State.CurrentRound
		if s.Config.EvidenceFloor {
			if err := checkEvidenceFloor(s, side, round, sub); err != nil {
				return err
			}
			if err := checkClaimCoverage(s, side, round, sub); err != nil {
				return err
			}
		}
		path := submissionPath(s.Dir, round, side)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			if os.IsExist(err) {
				return fmt.Errorf("submission already exists for round %02d side %s", round, side)
			}
			return err
		}
		f.Close()

		stored = StoredSubmission{
			Round:          round,
			Side:           side,
			Argument:       sub.Argument,
			Evidence:       []EvidenceEntry{},
			ClaimResponses: sub.ClaimResponses,
			RequestEnd:     sub.RequestEnd,
			Improvements:   sub.Improvements,
			SubmittedAt:    storage.NowUTC(),
		}
		if stored.Improvements == nil {
			stored.Improvements = []string{}
		}
		for i, e := range sub.Evidence {
			stored.Evidence = append(stored.Evidence, EvidenceEntry{
				ID:     fmt.Sprintf("R%02d-%s-%02d", round, side, i+1),
				Round:  round,
				Side:   side,
				Claim:  e.Claim,
				Source: e.Source,
				Status: e.Status,
			})
		}
		if err := storage.AtomicWriteJSON(path, stored); err != nil {
			return err
		}
		s.Ledger.Entries = append(s.Ledger.Entries, stored.Evidence...)
		s.addAudit("submit", fmt.Sprintf("round=%02d side=%s evidence=%d", round, side, len(stored.Evidence)))
		return s.Save()
	})
	if err != nil {
		return StoredSubmission{}, err
	}
	return stored, nil
}

// Advance closes the current round: both submissions must exist, the
// round is written to transcript/round-NN.json, then either the phase
// moves to evidence_review (last round, or both sides requested end from
// round 2 onwards) or the round counter increments. Returns the resulting
// phase.
func Advance(s *Session) (string, error) {
	var phase string
	err := WithLock(s, func() error {
		if s.State.Phase != PhaseDebating {
			return fmt.Errorf("advance requires phase %s, current phase is %s", PhaseDebating, s.State.Phase)
		}
		round := s.State.CurrentRound
		subs := make([]StoredSubmission, 0, 2)
		for _, side := range []string{SideFor, SideAgainst} {
			sub, ok, err := LoadSubmission(s, round, side)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("round %02d is missing the %s submission; cannot advance", round, side)
			}
			subs = append(subs, sub)
		}
		if err := storage.AtomicWriteJSON(transcriptPath(s.Dir, round), roundTranscript{
			Round:       round,
			Submissions: subs,
		}); err != nil {
			return err
		}
		bothEnd := subs[0].RequestEnd && subs[1].RequestEnd
		if round == s.Config.Rounds || (bothEnd && round >= 2) {
			s.State.Phase = PhaseEvidenceReview
		} else {
			s.State.CurrentRound++
		}
		s.addAudit("advance", fmt.Sprintf("round=%02d phase=%s current_round=%d", round, s.State.Phase, s.State.CurrentRound))
		if err := s.Save(); err != nil {
			return err
		}
		phase = s.State.Phase
		return nil
	})
	if err != nil {
		return "", err
	}
	return phase, nil
}

// BuildBallotPacket builds the judging prompt for side: the full
// transcript, the frozen evidence ledger and the required Ballot output.
// Only the voting phase may build ballot packets.
func BuildBallotPacket(s *Session, side string) (BallotPacket, error) {
	if !validEvaluatorSide(side, s.Config) {
		return BallotPacket{}, fmt.Errorf("invalid evaluator side %q", side)
	}
	if s.State.Phase != PhaseVoting {
		return BallotPacket{}, fmt.Errorf("ballot packet requires phase %s, current phase is %s", PhaseVoting, s.State.Phase)
	}
	transcript, err := AllSubmissions(s)
	if err != nil {
		return BallotPacket{}, err
	}
	dc, err := disputedClaims(s)
	if err != nil {
		return BallotPacket{}, err
	}
	ro := Ballot{}
	if s.Config.RequireJustifications {
		ro.Justifications = map[string]map[string]string{}
		for _, sd := range []string{SideFor, SideAgainst} {
			ro.Justifications[sd] = map[string]string{}
			for _, c := range Criteria {
				ro.Justifications[sd][c] = fmt.Sprintf("justification for %s %s", sd, c)
			}
		}
	}
	return BallotPacket{
		DebateID:       s.State.DebateID,
		ConfigHash:     s.Config.ConfigHash,
		Motion:         s.Config.Motion,
		Rubric:         s.Config.Rubric,
		Weights:        s.Config.Weights,
		Transcript:     transcript,
		Evidence:       append([]EvidenceEntry{}, s.Ledger.Entries...),
		Frozen:         s.Ledger.Frozen,
		RequiredOutput: ro,
		ReviewRubric:   ReviewRubric,
		DisputedClaims: dc,
	}, nil
}

// SetModelConfig records which model/endpoint served one side. It runs
// under the session lock, audits the change and persists state.
func SetModelConfig(s *Session, side string, cfg ModelConfig) error {
	if side != SideFor && side != SideAgainst && side != SideNeutral {
		return fmt.Errorf("invalid side %q", side)
	}
	return WithLock(s, func() error {
		if s.State.ModelConfig == nil {
			s.State.ModelConfig = map[string]ModelConfig{}
		}
		s.State.ModelConfig[side] = cfg
		s.addAudit("model_config", fmt.Sprintf("side=%s endpoint=%s model=%s", side, cfg.Endpoint, cfg.Model))
		return s.Save()
	})
}

// SupportedSides reports which sides have at least one ledger entry
// reviewed with outcome "supports".
func SupportedSides(ledger Ledger) map[string]bool {
	out := map[string]bool{}
	for _, e := range ledger.Entries {
		if e.Review != nil && e.Review.Outcome == "supports" {
			out[e.Side] = true
		}
	}
	return out
}

// SubmitBallot validates b, enforces the evidence cap (a side without any
// "supports" entry may not receive an evidence score above 5 — the error
// names the offending side) and records the ballot exclusively. When both
// sides have voted, the verdict is computed from the ballots and the
// phase moves to ratification; the verdict is returned then, nil while a
// ballot is still missing.
func SubmitBallot(s *Session, side string, b Ballot) (*Verdict, error) {
	if !validEvaluatorSide(side, s.Config) {
		return nil, fmt.Errorf("invalid evaluator side %q", side)
	}
	if errs := ValidateBallot(b, s.Config.Weights); len(errs) > 0 {
		return nil, errs
	}
	if s.Config.RequireJustifications {
		for _, sd := range []string{SideFor, SideAgainst} {
			for _, c := range Criteria {
				if strings.TrimSpace(b.Justifications[sd][c]) == "" {
					return nil, fmt.Errorf("justifications required: missing justifications.%s.%s", sd, c)
				}
			}
		}
	}
	var verdict *Verdict
	err := WithLock(s, func() error {
		if s.State.Phase != PhaseVoting {
			return fmt.Errorf("ballot requires phase %s, current phase is %s", PhaseVoting, s.State.Phase)
		}
		supported := SupportedSides(s.Ledger)
		evidenceScores := map[string]float64{
			SideFor:     b.Scores.FOR.Evidence,
			SideAgainst: b.Scores.AGAINST.Evidence,
		}
		for _, sd := range []string{SideFor, SideAgainst} {
			if !supported[sd] && evidenceScores[sd] > 5 {
				return fmt.Errorf("side %s has no supported evidence; its evidence score %g must be <= 5", sd, evidenceScores[sd])
			}
		}
		path := ballotPath(s.Dir, side)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			if os.IsExist(err) {
				return fmt.Errorf("ballot already recorded for side %s", side)
			}
			return err
		}
		f.Close()
		if b.SubmittedAt == "" {
			b.SubmittedAt = storage.NowUTC()
		}
		if err := storage.AtomicWriteJSON(path, b); err != nil {
			return err
		}
		s.State.Ballots[side] = b
		complete := true
		for _, req := range requiredEvaluators(s.Config) {
			if _, ok := s.State.Ballots[req]; !ok {
				complete = false
			}
		}
		if complete {
			v := ComputeVerdict(s.State.Ballots, s.Config.Weights)
			s.State.Verdict = &v
			s.State.Phase = PhaseRatification
			verdict = &v
		}
		s.addAudit("ballot", fmt.Sprintf("side=%s vote=%s", side, b.Vote))
		return s.Save()
	})
	if err != nil {
		return nil, err
	}
	return verdict, nil
}

// SubmitRatification records side's verdict acceptance exclusively. Once
// both sides have ratified, the status is derived (TIE verdict -> "tie",
// else mutual_agreement / one_sided / disagreement by accept flags), the
// phase becomes completed and the status is returned; "" means pending.
func SubmitRatification(s *Session, side string, r Ratification) (string, error) {
	if !validSide(side) {
		return "", fmt.Errorf("invalid side %q", side)
	}
	if errs := validateRatification(r); len(errs) > 0 {
		return "", errs
	}
	status := ""
	err := WithLock(s, func() error {
		if s.State.Phase != PhaseRatification {
			return fmt.Errorf("ratification requires phase %s, current phase is %s", PhaseRatification, s.State.Phase)
		}
		path := ratificationPath(s.Dir, side)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			if os.IsExist(err) {
				return fmt.Errorf("ratification already recorded for side %s", side)
			}
			return err
		}
		f.Close()
		if r.SubmittedAt == "" {
			r.SubmittedAt = storage.NowUTC()
		}
		if err := storage.AtomicWriteJSON(path, r); err != nil {
			return err
		}
		s.State.Ratifications[side] = r
		status = ratificationStatus(s.State.Verdict, s.State.Ratifications)
		if status != "" {
			s.State.RatificationStatus = status
			s.State.Phase = PhaseCompleted
		}
		s.addAudit("ratification", fmt.Sprintf("side=%s accept=%v status=%q", side, r.Accept, status))
		return s.Save()
	})
	if err != nil {
		return "", err
	}
	return status, nil
}

// VerifySession loads the session without failing on hash mismatches and
// returns a sorted list of problems: config/state hash mismatches,
// missing submissions for completed rounds, ledger ids that do not equal
// the union of submission evidence ids, ballots without a frozen ledger,
// a stored verdict that does not recompute, ratifications in the wrong
// phase, and a completed session whose ratification status does not match
// the derivation rules. The error is non-nil only for I/O failures.
func VerifySession(dir string) ([]string, error) {
	var cfg Config
	var st State
	var led Ledger
	if err := storage.ReadJSON(configPath(dir), &cfg); err != nil {
		return nil, err
	}
	if err := storage.ReadJSON(statePath(dir), &st); err != nil {
		return nil, err
	}
	if err := storage.ReadJSON(ledgerPath(dir), &led); err != nil {
		return nil, err
	}
	s := &Session{Dir: dir, Config: cfg, State: st, Ledger: led}
	problems := []string{}

	rec := ConfigHashOf(cfg)
	if rec != cfg.ConfigHash {
		problems = append(problems, fmt.Sprintf("config.json config_hash mismatch (stored %s, recomputed %s)", cfg.ConfigHash, rec))
	}
	if st.ConfigHash != rec {
		problems = append(problems, fmt.Sprintf("state.json config_hash mismatch (stored %s, recomputed %s)", st.ConfigHash, rec))
	}

	for round := 1; round < st.CurrentRound; round++ {
		for _, side := range []string{SideFor, SideAgainst} {
			if _, err := os.Stat(submissionPath(dir, round, side)); err != nil {
				problems = append(problems, fmt.Sprintf("missing submission for round %02d side %s", round, side))
			}
		}
	}

	subs, err := AllSubmissions(s)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, sub := range subs {
		for _, e := range sub.Evidence {
			want[e.ID] = true
		}
	}
	have := map[string]bool{}
	for _, e := range led.Entries {
		have[e.ID] = true
	}
	problems = append(problems, setDiff("ledger missing evidence id ", want, have)...)
	problems = append(problems, setDiff("ledger has unexpected evidence id ", have, want)...)

	if len(st.Ballots) > 0 && !led.Frozen {
		problems = append(problems, "ballots present but evidence ledger is not frozen")
	}
	if st.Verdict != nil {
		v := ComputeVerdict(st.Ballots, cfg.Weights)
		if v.Winner != st.Verdict.Winner || v.Scores != st.Verdict.Scores {
			problems = append(problems, fmt.Sprintf(
				"stored verdict does not recompute (stored winner=%s scores=%.2f/%.2f, recomputed winner=%s scores=%.2f/%.2f)",
				st.Verdict.Winner, st.Verdict.Scores.FOR, st.Verdict.Scores.AGAINST,
				v.Winner, v.Scores.FOR, v.Scores.AGAINST))
		}
	}
	if len(st.Ratifications) > 0 && st.Phase != PhaseRatification && st.Phase != PhaseCompleted {
		problems = append(problems, fmt.Sprintf("ratifications present but phase is %s", st.Phase))
	}
	if st.Phase == PhaseCompleted {
		if len(st.Ratifications) < 2 {
			problems = append(problems, "phase completed but fewer than two ratifications")
		}
		if expected := ratificationStatus(st.Verdict, st.Ratifications); st.RatificationStatus != expected {
			problems = append(problems, fmt.Sprintf("ratification_status %q does not match derived %q", st.RatificationStatus, expected))
		}
	}
	return problems, nil
}

// setDiff returns "<prefix><id>" for every id in a that is missing from
// b, in sorted order.
func setDiff(prefix string, a, b map[string]bool) []string {
	var out []string
	for id := range a {
		if !b[id] {
			out = append(out, prefix+id)
		}
	}
	sort.Strings(out)
	return out
}

// mdCell escapes a value for use inside a markdown table cell.
func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return mdCell(s)
}

// ExportMarkdown renders the whole session as a markdown report: metadata
// and verdict, every round with both sides, the evidence ledger with
// reviews, the ballots and the ratifications.
func ExportMarkdown(s *Session) (string, error) {
	subs, err := AllSubmissions(s)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Debate: %s\n\n", mdCell(s.Config.Motion))
	fmt.Fprintf(&b, "- Debate ID: %s\n", mdCell(s.State.DebateID))
	fmt.Fprintf(&b, "- Scope: %s\n", orDash(s.Config.Scope))
	w := s.Config.Weights
	fmt.Fprintf(&b, "- Rubric: %s (evidence=%.10g, logic=%.10g, rebuttal=%.10g, intellectual_honesty=%.10g)\n",
		mdCell(s.Config.Rubric), w.Evidence, w.Logic, w.Rebuttal, w.IntellectualHonesty)
	fmt.Fprintf(&b, "- Phase: %s\n", s.State.Phase)
	fmt.Fprintf(&b, "- Rounds: %d (current %d)\n", s.Config.Rounds, s.State.CurrentRound)
	if s.Config.EvidenceFloor || s.Config.NeutralEvaluator || s.Config.RequireJustifications {
		fmt.Fprintf(&b, "- Quality gates: evidence_floor=%t neutral_evaluator=%t require_justifications=%t\n",
			s.Config.EvidenceFloor, s.Config.NeutralEvaluator, s.Config.RequireJustifications)
	}
	for _, side := range []string{SideFor, SideAgainst, SideNeutral} {
		if mc, ok := s.State.ModelConfig[side]; ok && (mc.Model != "" || mc.Endpoint != "") {
			fmt.Fprintf(&b, "- Model (%s): %s (%s, %s)\n", side, mdCell(mc.Model), mdCell(mc.Endpoint), mc.At)
		}
	}
	if v := s.State.Verdict; v != nil {
		fmt.Fprintf(&b, "- Verdict: winner **%s** (FOR %.2f — AGAINST %.2f)\n", v.Winner, v.Scores.FOR, v.Scores.AGAINST)
	} else {
		fmt.Fprintf(&b, "- Verdict: pending\n")
	}
	if st := s.State.RatificationStatus; st != "" {
		fmt.Fprintf(&b, "- Ratification: %s\n", st)
	} else {
		fmt.Fprintf(&b, "- Ratification: pending\n")
	}

	b.WriteString("\n## Transcript\n")
	for _, sub := range subs {
		fmt.Fprintf(&b, "\n### Round %d — %s\n\n", sub.Round, sub.Side)
		b.WriteString(sub.Argument + "\n")
		if sub.RequestEnd {
			b.WriteString("\n_Requested end of debate._\n")
		}
		if len(sub.ClaimResponses) > 0 {
			b.WriteString("\nClaim responses:\n")
			for _, cr := range sub.ClaimResponses {
				fmt.Fprintf(&b, "- %s: %s — %s\n", mdCell(cr.EvidenceID), cr.Verdict, mdCell(cr.Grounds))
			}
		}
		if len(sub.Improvements) > 0 {
			fmt.Fprintf(&b, "\nImprovements: %s\n", mdCell(strings.Join(sub.Improvements, "; ")))
		}
	}

	b.WriteString("\n## Evidence Ledger\n")
	b.WriteString("| ID | Round | Side | Claim | Source | Status | Review | Reviewed At |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, e := range s.Ledger.Entries {
		review := "unreviewed"
		reviewedAt := ""
		if e.Review != nil {
			review = e.Review.Outcome
			if e.Review.Note != "" {
				review += " (" + mdCell(e.Review.Note) + ")"
			}
			reviewedAt = e.Review.ReviewedAt
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %s | %s | %s | %s |\n",
			e.ID, e.Round, e.Side, mdCell(e.Claim), mdCell(e.Source), e.Status, review, reviewedAt)
	}

	b.WriteString("\n## Ballots\n")
	for _, side := range []string{SideFor, SideAgainst, SideNeutral} {
		ballot, ok := s.State.Ballots[side]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "\n### Ballot — %s\n\n", side)
		fmt.Fprintf(&b, "- Vote: %s\n", ballot.Vote)
		fmt.Fprintf(&b, "- Rationale: %s\n", mdCell(ballot.Rationale))
		b.WriteString("\n| Side | Evidence | Logic | Rebuttal | Intellectual Honesty |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, sd := range []string{SideFor, SideAgainst} {
			sc := ballot.Scores.FOR
			if sd == SideAgainst {
				sc = ballot.Scores.AGAINST
			}
			fmt.Fprintf(&b, "| %s | %.10g | %.10g | %.10g | %.10g |\n",
				sd, sc.Evidence, sc.Logic, sc.Rebuttal, sc.IntellectualHonesty)
		}
		if len(ballot.Justifications) > 0 {
			b.WriteString("\nJustifications:\n")
			for _, sd := range []string{SideFor, SideAgainst} {
				for _, c := range Criteria {
					if txt := ballot.Justifications[sd][c]; strings.TrimSpace(txt) != "" {
						fmt.Fprintf(&b, "- %s %s: %s\n", sd, c, mdCell(txt))
					}
				}
			}
		}
	}

	if len(s.State.Ratifications) > 0 {
		b.WriteString("\n## Ratification\n")
		for _, side := range []string{SideFor, SideAgainst} {
			r, ok := s.State.Ratifications[side]
			if !ok {
				continue
			}
			verdictWord := "rejected"
			if r.Accept {
				verdictWord = "accepted"
			}
			fmt.Fprintf(&b, "- **%s**: %s — %s (%s)\n", side, verdictWord, mdCell(r.Explanation), r.SubmittedAt)
		}
	}
	return b.String(), nil
}
