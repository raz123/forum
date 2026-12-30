package debate_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forum/internal/debate"
	"forum/internal/evidence"
	"forum/internal/storage"
)

const testMotion = "test motion: adopt the proposal"

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func newSession(t *testing.T, opts debate.CreateOptions) *debate.Session {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "debate")
	s, err := debate.Create(dir, testMotion, opts)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return s
}

func mustSubmit(t *testing.T, s *debate.Session, side string, sub debate.Submission) {
	t.Helper()
	if _, err := debate.SubmitSubmission(s, side, sub); err != nil {
		t.Fatalf("SubmitSubmission(%s): %v", side, err)
	}
}

func submitBoth(t *testing.T, s *debate.Session, forSub, agSub debate.Submission) {
	t.Helper()
	mustSubmit(t, s, debate.SideFor, forSub)
	mustSubmit(t, s, debate.SideAgainst, agSub)
}

func advanceOK(t *testing.T, s *debate.Session) string {
	t.Helper()
	phase, err := debate.Advance(s)
	if err != nil {
		t.Fatalf("Advance: %v", err)
	}
	return phase
}

// round1WithEvidence builds a rounds=1 session in the evidence_review phase
// with one cited evidence entry per side. Returns the evidence entry ids.
func round1WithEvidence(t *testing.T) (s *debate.Session, forID, agID string) {
	t.Helper()
	s = newSession(t, debate.CreateOptions{Rounds: 1})
	submitBoth(t, s,
		debate.Submission{
			Argument: "for argument round one",
			Evidence: []debate.EvidenceInput{{Claim: "for claim", Source: "https://example.com/for", Status: "cited"}},
		},
		debate.Submission{
			Argument: "against argument round one",
			Evidence: []debate.EvidenceInput{{Claim: "against claim", Source: "https://example.com/against", Status: "cited"}},
		})
	if p := advanceOK(t, s); p != debate.PhaseEvidenceReview {
		t.Fatalf("phase after advance = %q, want %q", p, debate.PhaseEvidenceReview)
	}
	return s, "R01-FOR-01", "R01-AGAINST-01"
}

// votingSession builds a rounds=1 session advanced through evidence freeze
// into the voting phase.
func votingSession(t *testing.T) (s *debate.Session, forID, agID string) {
	t.Helper()
	s, forID, agID = round1WithEvidence(t)
	if err := evidence.ReviewEvidence(s, forID, "inconclusive", "", "note"); err != nil {
		t.Fatalf("ReviewEvidence(for): %v", err)
	}
	if err := evidence.ReviewEvidence(s, agID, "inconclusive", "", "note"); err != nil {
		t.Fatalf("ReviewEvidence(ag): %v", err)
	}
	if err := evidence.FreezeEvidence(s); err != nil {
		t.Fatalf("FreezeEvidence: %v", err)
	}
	if s.State.Phase != debate.PhaseVoting {
		t.Fatalf("phase after freeze = %q, want %q", s.State.Phase, debate.PhaseVoting)
	}
	return s, forID, agID
}

// mkBallot builds a ballot where both evaluators' scores are driven by the two
// evidence scores; the remaining criteria are fixed valid values.
func mkBallot(vote string, forEv, agEv float64) debate.Ballot {
	side := func(ev float64) debate.SideScores {
		return debate.SideScores{Evidence: ev, Logic: 7, Rebuttal: 7, IntellectualHonesty: 7}
	}
	return debate.Ballot{
		Scores:    debate.BallotScores{FOR: side(forEv), AGAINST: side(agEv)},
		Vote:      vote,
		Rationale: "rationale",
	}
}

func sideScores(ev, logic, rebuttal, ih float64) debate.SideScores {
	return debate.SideScores{Evidence: ev, Logic: logic, Rebuttal: rebuttal, IntellectualHonesty: ih}
}

// makeCompletedSession builds a rounds=1 session via the public API, advanced
// all the way to the ratification phase: both submissions in, evidence frozen,
// both ballots submitted with identical per-side scores for both evaluators.
// forSide > againstSide yields a FOR winner; equal scores yield a TIE.
func makeCompletedSession(t *testing.T, forSide, againstSide debate.SideScores) *debate.Session {
	t.Helper()
	s := newSession(t, debate.CreateOptions{Rounds: 1})
	submitBoth(t, s,
		debate.Submission{Argument: "for argument"},
		debate.Submission{Argument: "against argument"})
	if p := advanceOK(t, s); p != debate.PhaseEvidenceReview {
		t.Fatalf("phase after advance = %q, want %q", p, debate.PhaseEvidenceReview)
	}
	if err := evidence.FreezeEvidence(s); err != nil {
		t.Fatalf("FreezeEvidence: %v", err)
	}
	ballotFor := debate.Ballot{
		Scores:    debate.BallotScores{FOR: forSide, AGAINST: againstSide},
		Vote:      debate.SideFor,
		Rationale: "evaluator for",
	}
	ballotAgainst := debate.Ballot{
		Scores:    debate.BallotScores{FOR: forSide, AGAINST: againstSide},
		Vote:      debate.SideAgainst,
		Rationale: "evaluator against",
	}
	if _, err := debate.SubmitBallot(s, debate.SideFor, ballotFor); err != nil {
		t.Fatalf("SubmitBallot(FOR): %v", err)
	}
	verdict, err := debate.SubmitBallot(s, debate.SideAgainst, ballotAgainst)
	if err != nil {
		t.Fatalf("SubmitBallot(AGAINST): %v", err)
	}
	if verdict == nil {
		t.Fatal("SubmitBallot returned nil verdict with both ballots in")
	}
	if s.State.Phase != debate.PhaseRatification {
		t.Fatalf("phase after both ballots = %q, want %q", s.State.Phase, debate.PhaseRatification)
	}
	if s.State.Verdict == nil {
		t.Fatal("state verdict not set after both ballots")
	}
	return s
}

// ---------------------------------------------------------------------------
// creation & config integrity
// ---------------------------------------------------------------------------

func TestCreateDefaults(t *testing.T) {
	// Zero-valued options pick up the documented defaults: rounds 4,
	// rubric balanced.
	s := newSession(t, debate.CreateOptions{})

	if s.Config.Rounds != 4 {
		t.Errorf("Rounds = %d, want 4", s.Config.Rounds)
	}
	if s.Config.Rubric != "balanced" {
		t.Errorf("Rubric = %q, want balanced", s.Config.Rubric)
	}
	if s.Config.Weights != debate.Rubrics["balanced"] {
		t.Errorf("Weights = %+v, want balanced rubric %+v", s.Config.Weights, debate.Rubrics["balanced"])
	}
	if s.Config.Motion != testMotion {
		t.Errorf("Motion = %q, want %q", s.Config.Motion, testMotion)
	}
	if s.State.Phase != debate.PhaseDebating {
		t.Errorf("Phase = %q, want %q", s.State.Phase, debate.PhaseDebating)
	}
	if s.State.CurrentRound != 1 {
		t.Errorf("CurrentRound = %d, want 1", s.State.CurrentRound)
	}
	if s.State.ConfigHash == "" || s.State.ConfigHash != s.Config.ConfigHash {
		t.Errorf("state config hash %q does not match config %q", s.State.ConfigHash, s.Config.ConfigHash)
	}
	if got := debate.ConfigHashOf(s.Config); got != s.Config.ConfigHash {
		t.Errorf("ConfigHashOf = %q, stored %q", got, s.Config.ConfigHash)
	}
	if _, err := time.Parse(time.RFC3339, s.Config.CreatedAt); err != nil {
		t.Errorf("CreatedAt %q is not RFC3339: %v", s.Config.CreatedAt, err)
	}
	for _, d := range []string{"inbox", "outbox", "transcript", "evidence"} {
		fi, err := os.Stat(filepath.Join(s.Dir, d))
		if err != nil || !fi.IsDir() {
			t.Errorf("directory %s missing: %v", d, err)
		}
	}
	for _, f := range []string{"config.json", "state.json", filepath.Join("evidence", "ledger.json")} {
		if _, err := os.Stat(filepath.Join(s.Dir, f)); err != nil {
			t.Errorf("file %s missing: %v", f, err)
		}
	}
}

func TestCreateRejectsInvalidOptions(t *testing.T) {
	base := func() (string, string) {
		dir := filepath.Join(t.TempDir(), "debate")
		return dir, testMotion
	}

	t.Run("rounds negative", func(t *testing.T) {
		dir, motion := base()
		if _, err := debate.Create(dir, motion, debate.CreateOptions{Rounds: -1}); err == nil {
			t.Fatal("Create(rounds=-1) succeeded, want error")
		}
	})

	t.Run("rounds eleven", func(t *testing.T) {
		dir, motion := base()
		if _, err := debate.Create(dir, motion, debate.CreateOptions{Rounds: 11}); err == nil {
			t.Fatal("Create(rounds=11) succeeded, want error")
		}
	})

	t.Run("bad rubric", func(t *testing.T) {
		dir, motion := base()
		if _, err := debate.Create(dir, motion, debate.CreateOptions{Rounds: 4, Rubric: "banana"}); err == nil {
			t.Fatal("Create(rubric=banana) succeeded, want error")
		}
	})
}

func TestConfigTamperDetected(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 1})

	cfgPath := filepath.Join(s.Dir, "config.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read config.json: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("decode config.json: %v", err)
	}
	cfg["motion"] = "tampered motion"
	tampered, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatalf("re-encode config.json: %v", err)
	}
	if err := os.WriteFile(cfgPath, tampered, 0o644); err != nil {
		t.Fatalf("write tampered config.json: %v", err)
	}

	if _, err := debate.LoadSession(s.Dir); err == nil {
		t.Fatal("LoadSession succeeded on tampered config, want error")
	}

	problems, err := debate.VerifySession(s.Dir)
	if err != nil {
		t.Fatalf("VerifySession: %v", err)
	}
	if len(problems) == 0 {
		t.Fatal("VerifySession reported no problems for tampered config")
	}
}

// ---------------------------------------------------------------------------
// packet generation & blindness
// ---------------------------------------------------------------------------

func TestPacketBlindness(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 2})

	// Round 1: no history, no opponent argument.
	p1, err := debate.BuildPacket(s, debate.SideFor)
	if err != nil {
		t.Fatalf("BuildPacket r1: %v", err)
	}
	if p1.Round != 1 || p1.Side != debate.SideFor {
		t.Errorf("r1 packet round/side = %d/%q, want 1/%q", p1.Round, p1.Side, debate.SideFor)
	}
	if p1.Motion != testMotion {
		t.Errorf("r1 packet motion = %q, want %q", p1.Motion, testMotion)
	}
	if p1.ConfigHash != s.Config.ConfigHash {
		t.Errorf("r1 packet config hash = %q, want %q", p1.ConfigHash, s.Config.ConfigHash)
	}
	if p1.OpponentPreviousArgument != nil {
		t.Errorf("r1 opponent_previous_argument = %q, want nil", *p1.OpponentPreviousArgument)
	}
	if len(p1.History) != 0 {
		t.Errorf("r1 history has %d entries, want 0", len(p1.History))
	}

	forArg := "for argument round one"
	agArg := "against argument round one"
	submitBoth(t, s,
		debate.Submission{Argument: forArg},
		debate.Submission{Argument: agArg})

	// Submissions exist for the current round, but it is not yet completed:
	// the packet must still be blind to them.
	p1b, err := debate.BuildPacket(s, debate.SideAgainst)
	if err != nil {
		t.Fatalf("BuildPacket r1 after submits: %v", err)
	}
	if len(p1b.History) != 0 || p1b.OpponentPreviousArgument != nil {
		t.Errorf("r1 packet after submits: history=%d opponent=%v, want blind",
			len(p1b.History), p1b.OpponentPreviousArgument)
	}

	if phase := advanceOK(t, s); phase != debate.PhaseDebating {
		t.Fatalf("phase after r1 advance = %q, want %q", phase, debate.PhaseDebating)
	}
	if s.State.CurrentRound != 2 {
		t.Fatalf("current round = %d, want 2", s.State.CurrentRound)
	}

	// Round 2: history contains both sides of round 1; opponent argument is
	// the round-1 argument of the other side.
	p2, err := debate.BuildPacket(s, debate.SideFor)
	if err != nil {
		t.Fatalf("BuildPacket r2: %v", err)
	}
	if p2.Round != 2 {
		t.Errorf("r2 packet round = %d, want 2", p2.Round)
	}
	if len(p2.History) != 2 {
		t.Fatalf("r2 history has %d entries, want 2", len(p2.History))
	}
	if p2.History[0].Round != 1 || p2.History[0].Side != debate.SideFor || p2.History[0].Argument != forArg {
		t.Errorf("r2 history[0] = %+v, want round 1 FOR %q", p2.History[0], forArg)
	}
	if p2.History[1].Round != 1 || p2.History[1].Side != debate.SideAgainst || p2.History[1].Argument != agArg {
		t.Errorf("r2 history[1] = %+v, want round 1 AGAINST %q", p2.History[1], agArg)
	}
	if p2.OpponentPreviousArgument == nil {
		t.Fatal("r2 FOR packet opponent_previous_argument is nil")
	}
	if *p2.OpponentPreviousArgument != agArg {
		t.Errorf("r2 FOR opponent arg = %q, want %q", *p2.OpponentPreviousArgument, agArg)
	}

	p2a, err := debate.BuildPacket(s, debate.SideAgainst)
	if err != nil {
		t.Fatalf("BuildPacket r2 AGAINST: %v", err)
	}
	if p2a.OpponentPreviousArgument == nil || *p2a.OpponentPreviousArgument != forArg {
		t.Errorf("r2 AGAINST opponent arg = %v, want %q", p2a.OpponentPreviousArgument, forArg)
	}

	// Current-round submissions stay invisible until the round completes.
	submitBoth(t, s,
		debate.Submission{Argument: "for argument round two"},
		debate.Submission{Argument: "against argument round two"})
	p2b, err := debate.BuildPacket(s, debate.SideFor)
	if err != nil {
		t.Fatalf("BuildPacket r2 after r2 submits: %v", err)
	}
	if len(p2b.History) != 2 {
		t.Errorf("r2 packet after r2 submits has %d history entries, want 2 (current round excluded)", len(p2b.History))
	}

	// Wrong phase: packets are only built while debating.
	if phase := advanceOK(t, s); phase != debate.PhaseEvidenceReview {
		t.Fatalf("phase after r2 advance = %q, want %q", phase, debate.PhaseEvidenceReview)
	}
	if _, err := debate.BuildPacket(s, debate.SideFor); err == nil {
		t.Fatal("BuildPacket succeeded outside debating phase, want error")
	}
}

// ---------------------------------------------------------------------------
// submission validation & state machine
// ---------------------------------------------------------------------------

func TestValidateSubmissionTable(t *testing.T) {
	cases := []struct {
		name    string
		sub     debate.Submission
		wantErr bool
	}{
		{"valid cited", debate.Submission{
			Argument: "an argument",
			Evidence: []debate.EvidenceInput{{Claim: "c", Source: "s", Status: "cited"}},
		}, false},
		{"valid no evidence", debate.Submission{Argument: "an argument"}, false},
		{"empty argument", debate.Submission{Argument: ""}, true},
		{"whitespace argument", debate.Submission{Argument: "  \n\t "}, true},
		{"unknown status", debate.Submission{
			Argument: "an argument",
			Evidence: []debate.EvidenceInput{{Claim: "c", Source: "s", Status: "quoted"}},
		}, true},
		{"cited without source", debate.Submission{
			Argument: "an argument",
			Evidence: []debate.EvidenceInput{{Claim: "c", Source: "", Status: "cited"}},
		}, true},
		{"hypothetical without source ok", debate.Submission{
			Argument: "an argument",
			Evidence: []debate.EvidenceInput{{Claim: "c", Status: "hypothetical"}},
		}, false},
		{"inference without source ok", debate.Submission{
			Argument: "an argument",
			Evidence: []debate.EvidenceInput{{Claim: "c", Status: "inference"}},
		}, false},
		{"unsupported without source ok", debate.Submission{
			Argument: "an argument",
			Evidence: []debate.EvidenceInput{{Claim: "c", Status: "unsupported"}},
		}, false},
		{"improvements present", debate.Submission{
			Argument:     "an argument",
			Improvements: []string{"be clearer"},
		}, false},
		{"improvements empty list", debate.Submission{
			Argument:     "an argument",
			Improvements: []string{},
		}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := debate.ValidateSubmission(tc.sub)
			if tc.wantErr && len(errs) == 0 {
				t.Fatalf("ValidateSubmission(%+v) = no errors, want errors", tc.sub)
			}
			if !tc.wantErr && len(errs) != 0 {
				t.Fatalf("ValidateSubmission(%+v) = %v, want no errors", tc.sub, errs)
			}
			for _, e := range errs {
				if e.Path == "" || e.Msg == "" {
					t.Errorf("validation error missing path/msg: %+v", e)
				}
			}
		})
	}
}

func TestSubmitDuplicateRejected(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 1})
	mustSubmit(t, s, debate.SideFor, debate.Submission{Argument: "first argument"})

	if _, err := debate.SubmitSubmission(s, debate.SideFor, debate.Submission{Argument: "second argument"}); err == nil {
		t.Fatal("duplicate SubmitSubmission succeeded, want error")
	}

	stored, ok, err := debate.LoadSubmission(s, 1, debate.SideFor)
	if err != nil || !ok {
		t.Fatalf("LoadSubmission: ok=%v err=%v", ok, err)
	}
	if stored.Argument != "first argument" {
		t.Errorf("stored argument = %q, want first argument", stored.Argument)
	}
}

func TestAdvanceBlockedWhenOneSideMissing(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 2})
	mustSubmit(t, s, debate.SideFor, debate.Submission{Argument: "for only"})

	if _, err := debate.Advance(s); err == nil {
		t.Fatal("Advance succeeded with only one side submitted, want error")
	}
	if s.State.Phase != debate.PhaseDebating {
		t.Errorf("phase = %q, want %q", s.State.Phase, debate.PhaseDebating)
	}
	if s.State.CurrentRound != 1 {
		t.Errorf("current round = %d, want 1", s.State.CurrentRound)
	}

	// Sanity: once the other side submits, the round advances.
	mustSubmit(t, s, debate.SideAgainst, debate.Submission{Argument: "against only"})
	if phase := advanceOK(t, s); phase != debate.PhaseDebating || s.State.CurrentRound != 2 {
		t.Errorf("after both submits: phase=%q round=%d, want debating/2",
			phase, s.State.CurrentRound)
	}
}

func TestEarlyEndRequests(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 4})

	// Round 1: both request end, but the minimum of two rounds is not met.
	submitBoth(t, s,
		debate.Submission{Argument: "for r1", RequestEnd: true},
		debate.Submission{Argument: "against r1", RequestEnd: true})
	if phase := advanceOK(t, s); phase != debate.PhaseDebating {
		t.Fatalf("phase after r1 with request_end = %q, want %q", phase, debate.PhaseDebating)
	}
	if s.State.CurrentRound != 2 {
		t.Fatalf("current round after r1 = %d, want 2", s.State.CurrentRound)
	}

	// Round 2: both request end with current >= 2 -> debate ends.
	submitBoth(t, s,
		debate.Submission{Argument: "for r2", RequestEnd: true},
		debate.Submission{Argument: "against r2", RequestEnd: true})
	if phase := advanceOK(t, s); phase != debate.PhaseEvidenceReview {
		t.Fatalf("phase after r2 with request_end = %q, want %q", phase, debate.PhaseEvidenceReview)
	}
}

func TestMaxRoundEnd(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 1})
	submitBoth(t, s,
		debate.Submission{Argument: "for r1"},
		debate.Submission{Argument: "against r1"})

	if phase := advanceOK(t, s); phase != debate.PhaseEvidenceReview {
		t.Fatalf("phase after final round = %q, want %q", phase, debate.PhaseEvidenceReview)
	}

	// The completed round must be persisted as a transcript file.
	b, err := os.ReadFile(filepath.Join(s.Dir, "transcript", "round-01.json"))
	if err != nil {
		t.Fatalf("read transcript round-01.json: %v", err)
	}
	var tr map[string]any
	if err := json.Unmarshal(b, &tr); err != nil {
		t.Fatalf("decode transcript: %v", err)
	}
	round, _ := tr["round"].(float64)
	if round != 1 {
		t.Errorf("transcript round = %v, want 1", tr["round"])
	}
	subs, _ := tr["submissions"].([]any)
	if len(subs) != 2 {
		t.Errorf("transcript has %d submissions, want 2", len(subs))
	}
}

func TestEvidenceIDFormat(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 2})
	submitBoth(t, s,
		debate.Submission{
			Argument: "for r1",
			Evidence: []debate.EvidenceInput{
				{Claim: "claim one", Source: "https://example.com/1", Status: "cited"},
				{Claim: "claim two", Source: "https://example.com/2", Status: "inference"},
			},
		},
		debate.Submission{
			Argument: "against r1",
			Evidence: []debate.EvidenceInput{
				{Claim: "against claim", Source: "https://example.com/3", Status: "hypothetical"},
			},
		})
	advanceOK(t, s)
	mustSubmit(t, s, debate.SideFor, debate.Submission{
		Argument: "for r2",
		Evidence: []debate.EvidenceInput{
			{Claim: "r2 claim", Source: "https://example.com/4", Status: "unsupported"},
		},
	})

	loaded, err := debate.LoadSession(s.Dir)
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}

	want := map[string]struct {
		round  int
		side   string
		claim  string
		source string
		status string
	}{
		"R01-FOR-01":     {1, debate.SideFor, "claim one", "https://example.com/1", "cited"},
		"R01-FOR-02":     {1, debate.SideFor, "claim two", "https://example.com/2", "inference"},
		"R01-AGAINST-01": {1, debate.SideAgainst, "against claim", "https://example.com/3", "hypothetical"},
		"R02-FOR-01":     {2, debate.SideFor, "r2 claim", "https://example.com/4", "unsupported"},
	}
	if len(loaded.Ledger.Entries) != len(want) {
		t.Fatalf("ledger has %d entries, want %d", len(loaded.Ledger.Entries), len(want))
	}
	seen := map[string]bool{}
	for _, e := range loaded.Ledger.Entries {
		seen[e.ID] = true
		w, ok := want[e.ID]
		if !ok {
			t.Errorf("unexpected ledger id %q", e.ID)
			continue
		}
		if e.Round != w.round || e.Side != w.side || e.Claim != w.claim || e.Source != w.source || e.Status != w.status {
			t.Errorf("entry %s = {round:%d side:%s claim:%q source:%q status:%q}, want {round:%d side:%s claim:%q source:%q status:%q}",
				e.ID, e.Round, e.Side, e.Claim, e.Source, e.Status, w.round, w.side, w.claim, w.source, w.status)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("missing ledger id %q", id)
		}
	}

	stored, ok, err := debate.LoadSubmission(s, 1, debate.SideFor)
	if err != nil || !ok {
		t.Fatalf("LoadSubmission(1, FOR): ok=%v err=%v", ok, err)
	}
	if len(stored.Evidence) != 2 || stored.Evidence[0].ID != "R01-FOR-01" || stored.Evidence[1].ID != "R01-FOR-02" {
		t.Errorf("stored evidence ids = %+v, want R01-FOR-01 then R01-FOR-02", stored.Evidence)
	}
}

// ---------------------------------------------------------------------------
// evidence review & freeze
// ---------------------------------------------------------------------------

func TestReviewWrongPhase(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 1})
	submitBoth(t, s,
		debate.Submission{
			Argument: "for",
			Evidence: []debate.EvidenceInput{{Claim: "c", Source: "s", Status: "cited"}},
		},
		debate.Submission{Argument: "against"})

	// Entry exists, but the phase is still debating.
	if err := evidence.ReviewEvidence(s, "R01-FOR-01", "supports", "", "note"); err == nil {
		t.Fatal("ReviewEvidence succeeded in debating phase, want error")
	}
}

func TestReviewBadOutcome(t *testing.T) {
	s, _, agID := round1WithEvidence(t)
	if err := evidence.ReviewEvidence(s, agID, "bogus", "", "note"); err == nil {
		t.Fatal("ReviewEvidence accepted unknown outcome, want error")
	}
	// Unknown entry id is also rejected.
	if err := evidence.ReviewEvidence(s, "R99-FOR-99", "supports", "", "note"); err == nil {
		t.Fatal("ReviewEvidence accepted unknown id, want error")
	}
}

func TestFreezeAndReviewFlow(t *testing.T) {
	s, forID, agID := round1WithEvidence(t)

	// Ballots are rejected before the ledger is frozen.
	if _, err := debate.BuildBallotPacket(s, debate.SideFor); err == nil {
		t.Fatal("BuildBallotPacket succeeded before freeze, want error")
	}
	if _, err := debate.SubmitBallot(s, debate.SideFor, mkBallot(debate.SideFor, 4, 4)); err == nil {
		t.Fatal("SubmitBallot succeeded before freeze, want error")
	}

	if err := evidence.ReviewEvidence(s, agID, "supports", "", "confirmed"); err != nil {
		t.Fatalf("ReviewEvidence: %v", err)
	}
	if err := evidence.ReviewEvidence(s, forID, "inconclusive", "", "note"); err != nil {
		t.Fatalf("ReviewEvidence(for): %v", err)
	}
	if err := evidence.FreezeEvidence(s); err != nil {
		t.Fatalf("FreezeEvidence: %v", err)
	}

	loaded, err := debate.LoadSession(s.Dir)
	if err != nil {
		t.Fatalf("LoadSession after freeze: %v", err)
	}
	if loaded.State.Phase != debate.PhaseVoting {
		t.Errorf("phase after freeze = %q, want %q", loaded.State.Phase, debate.PhaseVoting)
	}
	if !loaded.Ledger.Frozen {
		t.Error("ledger not frozen after FreezeEvidence")
	}
	if loaded.Ledger.FrozenAt == "" {
		t.Error("frozen_at empty after FreezeEvidence")
	}
	var reviewed bool
	for _, e := range loaded.Ledger.Entries {
		if e.ID == agID {
			if e.Review == nil || e.Review.Outcome != "supports" || e.Review.ReviewedAt == "" {
				t.Errorf("review not persisted: %+v", e.Review)
			}
			reviewed = true
		}
	}
	if !reviewed {
		t.Errorf("entry %s not found in ledger", agID)
	}

	// No review or freeze after the ledger is frozen.
	if err := evidence.ReviewEvidence(s, forID, "supports", "", "late"); err == nil {
		t.Fatal("ReviewEvidence succeeded after freeze, want error")
	}
	if err := evidence.FreezeEvidence(s); err == nil {
		t.Fatal("FreezeEvidence succeeded twice, want error")
	}
}

func reviewAllRemaining(t *testing.T, s *debate.Session) {
	t.Helper()
	ids := []string{}
	for _, e := range s.Ledger.Entries {
		if e.Review == nil {
			ids = append(ids, e.ID)
		}
	}
	for _, id := range ids {
		if err := evidence.ReviewEvidence(s, id, "inconclusive", "", "note"); err != nil {
			t.Fatalf("ReviewEvidence(%s): %v", id, err)
		}
	}
}

func TestEvidenceCap(t *testing.T) {
	t.Run("unsupported side rejects high evidence score", func(t *testing.T) {
		s, _, _ := round1WithEvidence(t)
		reviewAllRemaining(t, s)
		if err := evidence.FreezeEvidence(s); err != nil {
			t.Fatalf("FreezeEvidence: %v", err)
		}
		// AGAINST has no supported entry; its evidence score of 6 must be
		// rejected and the error must name the side.
		_, err := debate.SubmitBallot(s, debate.SideFor, mkBallot(debate.SideFor, 4, 6))
		if err == nil {
			t.Fatal("SubmitBallot accepted evidence score 6 for unsupported side, want error")
		}
		if !strings.Contains(err.Error(), debate.SideAgainst) {
			t.Errorf("error %q does not name side %s", err, debate.SideAgainst)
		}
	})

	t.Run("supported side allows high evidence score", func(t *testing.T) {
		s, _, agID := round1WithEvidence(t)
		if err := evidence.ReviewEvidence(s, agID, "supports", "", "confirmed"); err != nil {
			t.Fatalf("ReviewEvidence: %v", err)
		}
		reviewAllRemaining(t, s)
		if err := evidence.FreezeEvidence(s); err != nil {
			t.Fatalf("FreezeEvidence: %v", err)
		}
		verdict, err := debate.SubmitBallot(s, debate.SideFor, mkBallot(debate.SideFor, 4, 6))
		if err != nil {
			t.Fatalf("SubmitBallot: %v", err)
		}
		if verdict != nil {
			t.Error("first ballot returned a verdict, want nil until both ballots are in")
		}
	})

	t.Run("contradicts does not count as support", func(t *testing.T) {
		s, _, agID := round1WithEvidence(t)
		if err := evidence.ReviewEvidence(s, agID, "contradicts", "", "refuted"); err != nil {
			t.Fatalf("ReviewEvidence: %v", err)
		}
		reviewAllRemaining(t, s)
		if err := evidence.FreezeEvidence(s); err != nil {
			t.Fatalf("FreezeEvidence: %v", err)
		}
		_, err := debate.SubmitBallot(s, debate.SideFor, mkBallot(debate.SideFor, 4, 6))
		if err == nil {
			t.Fatal("SubmitBallot accepted evidence score 6 for contradicted side, want error")
		}
		if !strings.Contains(err.Error(), debate.SideAgainst) {
			t.Errorf("error %q does not name side %s", err, debate.SideAgainst)
		}
	})
}

// ---------------------------------------------------------------------------
// ballots & verdicts
// ---------------------------------------------------------------------------

func TestValidateBallotTable(t *testing.T) {
	weights := debate.Rubrics["balanced"]
	cases := []struct {
		name    string
		ballot  debate.Ballot
		wantErr bool
	}{
		{"valid", mkBallot(debate.SideFor, 7, 7), false},
		{"zero scores ok", mkBallot(debate.SideAgainst, 0, 0), false},
		{"ten scores ok", mkBallot(debate.SideFor, 10, 10), false},
		{"unknown vote", mkBallot("MAYBE", 7, 7), true},
		{"empty vote", mkBallot("", 7, 7), true},
		{"empty rationale", func() debate.Ballot {
			b := mkBallot(debate.SideFor, 7, 7)
			b.Rationale = ""
			return b
		}(), true},
		{"evidence above range", mkBallot(debate.SideFor, 11, 7), true},
		{"negative score", mkBallot(debate.SideFor, 7, -1), true},
		{"NaN score", mkBallot(debate.SideFor, math.NaN(), 7), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := debate.ValidateBallot(tc.ballot, weights)
			if tc.wantErr && len(errs) == 0 {
				t.Fatalf("ValidateBallot(%+v) = no errors, want errors", tc.ballot)
			}
			if !tc.wantErr && len(errs) != 0 {
				t.Fatalf("ValidateBallot(%+v) = %v, want no errors", tc.ballot, errs)
			}
		})
	}
}

func TestComputeVerdict(t *testing.T) {
	t.Run("balanced two evaluators", func(t *testing.T) {
		// Hand-computed: FOR-side (8,9,7,10) with weights (.4,.3,.2,.1)
		// = 0.4*8 + 0.3*9 + 0.2*7 + 0.1*10 = 8.3 -> 83.0 per evaluator.
		// Evaluator FOR: FOR=83.0, AGAINST=(6,6,6,6)=60.0
		// Evaluator AGAINST: FOR=(7,7,7,7)=70.0, AGAINST=(5,8,6,9)=65.0
		// Final FOR = mean(83,70) = 76.5; final AGAINST = mean(60,65) = 62.5.
		ballots := map[string]debate.Ballot{
			debate.SideFor: {
				Scores: debate.BallotScores{
					FOR:     sideScores(8, 9, 7, 10),
					AGAINST: sideScores(6, 6, 6, 6),
				},
				Vote: debate.SideFor, Rationale: "r",
			},
			debate.SideAgainst: {
				Scores: debate.BallotScores{
					FOR:     sideScores(7, 7, 7, 7),
					AGAINST: sideScores(5, 8, 6, 9),
				},
				Vote: debate.SideAgainst, Rationale: "r",
			},
		}
		v := debate.ComputeVerdict(ballots, debate.Rubrics["balanced"])
		if math.Abs(v.Scores.FOR-76.5) > 1e-9 {
			t.Errorf("FOR score = %v, want 76.5", v.Scores.FOR)
		}
		if math.Abs(v.Scores.AGAINST-62.5) > 1e-9 {
			t.Errorf("AGAINST score = %v, want 62.5", v.Scores.AGAINST)
		}
		if v.Winner != debate.SideFor {
			t.Errorf("winner = %q, want %q", v.Winner, debate.SideFor)
		}
		check := func(evaluator, side string, want float64) {
			t.Helper()
			m, ok := v.PerEvaluator[evaluator]
			if !ok {
				t.Fatalf("per_evaluator missing evaluator %q", evaluator)
			}
			got, ok := m[side]
			if !ok {
				t.Fatalf("per_evaluator[%q] missing side %q", evaluator, side)
			}
			if math.Abs(got-want) > 1e-9 {
				t.Errorf("per_evaluator[%q][%q] = %v, want %v", evaluator, side, got, want)
			}
		}
		check(debate.SideFor, debate.SideFor, 83.0)
		check(debate.SideFor, debate.SideAgainst, 60.0)
		check(debate.SideAgainst, debate.SideFor, 70.0)
		check(debate.SideAgainst, debate.SideAgainst, 65.0)
	})

	t.Run("logical rubric", func(t *testing.T) {
		// Weights (.1,.6,.2,.1): (8,9,7,10) = 0.1*8 + 0.6*9 + 0.2*7 + 0.1*10
		// = 0.8 + 5.4 + 1.4 + 1.0 = 8.6 -> 86.0; (5,5,5,5) -> 50.0.
		ballots := map[string]debate.Ballot{
			debate.SideFor: {
				Scores: debate.BallotScores{
					FOR:     sideScores(8, 9, 7, 10),
					AGAINST: sideScores(5, 5, 5, 5),
				},
				Vote: debate.SideFor, Rationale: "r",
			},
		}
		v := debate.ComputeVerdict(ballots, debate.Rubrics["logical"])
		if math.Abs(v.Scores.FOR-86.0) > 1e-9 {
			t.Errorf("FOR score = %v, want 86.0", v.Scores.FOR)
		}
		if math.Abs(v.Scores.AGAINST-50.0) > 1e-9 {
			t.Errorf("AGAINST score = %v, want 50.0", v.Scores.AGAINST)
		}
		if v.Winner != debate.SideFor {
			t.Errorf("winner = %q, want %q", v.Winner, debate.SideFor)
		}
	})

	t.Run("tie", func(t *testing.T) {
		ballots := map[string]debate.Ballot{
			debate.SideFor: {
				Scores: debate.BallotScores{
					FOR:     sideScores(8, 8, 8, 8),
					AGAINST: sideScores(8, 8, 8, 8),
				},
				Vote: debate.SideFor, Rationale: "r",
			},
			debate.SideAgainst: {
				Scores: debate.BallotScores{
					FOR:     sideScores(8, 8, 8, 8),
					AGAINST: sideScores(8, 8, 8, 8),
				},
				Vote: debate.SideAgainst, Rationale: "r",
			},
		}
		v := debate.ComputeVerdict(ballots, debate.Rubrics["balanced"])
		if math.Abs(v.Scores.FOR-80.0) > 1e-9 || math.Abs(v.Scores.AGAINST-80.0) > 1e-9 {
			t.Errorf("scores = %v/%v, want 80.0/80.0", v.Scores.FOR, v.Scores.AGAINST)
		}
		if v.Winner != "TIE" {
			t.Errorf("winner = %q, want TIE", v.Winner)
		}
	})

	t.Run("rounding half up at .005", func(t *testing.T) {
		// Evaluator FOR contributes FOR-side 83.0; evaluator AGAINST
		// contributes 83.01 (all criteria 8.301). The mean is 83.005,
		// which must round half away from zero to 83.01.
		ballots := map[string]debate.Ballot{
			debate.SideFor: {
				Scores: debate.BallotScores{
					FOR:     sideScores(8, 9, 7, 10),
					AGAINST: sideScores(1, 1, 1, 1),
				},
				Vote: debate.SideFor, Rationale: "r",
			},
			debate.SideAgainst: {
				Scores: debate.BallotScores{
					FOR:     sideScores(8.301, 8.301, 8.301, 8.301),
					AGAINST: sideScores(1, 1, 1, 1),
				},
				Vote: debate.SideAgainst, Rationale: "r",
			},
		}
		v := debate.ComputeVerdict(ballots, debate.Rubrics["balanced"])
		if math.Abs(v.Scores.FOR-83.01) > 1e-9 {
			t.Errorf("FOR score = %v, want 83.01 (83.005 rounded half up)", v.Scores.FOR)
		}
	})
}

func TestBallotDuplicateRejected(t *testing.T) {
	s, _, _ := votingSession(t)
	if _, err := debate.SubmitBallot(s, debate.SideFor, mkBallot(debate.SideFor, 4, 4)); err != nil {
		t.Fatalf("first SubmitBallot: %v", err)
	}
	if _, err := debate.SubmitBallot(s, debate.SideFor, mkBallot(debate.SideFor, 4, 4)); err == nil {
		t.Fatal("duplicate SubmitBallot succeeded, want error")
	}
}

func TestBothBallotsProduceRatification(t *testing.T) {
	forSide := sideScores(5, 9, 9, 9)
	againstSide := sideScores(5, 5, 5, 5)
	s := makeCompletedSession(t, forSide, againstSide)

	if s.State.Verdict == nil {
		t.Fatal("no verdict after both ballots")
	}
	if s.State.Verdict.Winner != debate.SideFor {
		t.Errorf("winner = %q, want %q", s.State.Verdict.Winner, debate.SideFor)
	}
	// (5,9,9,9) = 0.4*5 + 0.3*9 + 0.2*9 + 0.1*9 = 7.4 -> 74.0
	if math.Abs(s.State.Verdict.Scores.FOR-74.0) > 1e-9 {
		t.Errorf("FOR score = %v, want 74.0", s.State.Verdict.Scores.FOR)
	}
	if math.Abs(s.State.Verdict.Scores.AGAINST-50.0) > 1e-9 {
		t.Errorf("AGAINST score = %v, want 50.0", s.State.Verdict.Scores.AGAINST)
	}
	if s.State.Phase != debate.PhaseRatification {
		t.Errorf("phase = %q, want %q", s.State.Phase, debate.PhaseRatification)
	}
}

// ---------------------------------------------------------------------------
// ratification
// ---------------------------------------------------------------------------

func TestRatificationStatuses(t *testing.T) {
	winnerScores := func() (debate.SideScores, debate.SideScores) {
		return sideScores(5, 9, 9, 9), sideScores(5, 5, 5, 5)
	}
	tieScores := func() (debate.SideScores, debate.SideScores) {
		return sideScores(5, 5, 5, 5), sideScores(5, 5, 5, 5)
	}

	cases := []struct {
		name   string
		scores func() (debate.SideScores, debate.SideScores)
		forAcc bool
		agAcc  bool
		want   string
	}{
		{"mutual agreement", winnerScores, true, true, "mutual_agreement"},
		{"one sided", winnerScores, true, false, "one_sided"},
		{"disagreement", winnerScores, false, false, "disagreement"},
		{"tie short circuits", tieScores, true, true, "tie"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forSide, againstSide := tc.scores()
			s := makeCompletedSession(t, forSide, againstSide)

			status, err := debate.SubmitRatification(s, debate.SideFor, debate.Ratification{
				Accept: tc.forAcc, Explanation: "first ratification",
			})
			if err != nil {
				t.Fatalf("first SubmitRatification: %v", err)
			}
			if status != "" {
				t.Errorf("first ratification status = %q, want empty while pending", status)
			}
			if s.State.Phase != debate.PhaseRatification {
				t.Errorf("phase after first ratification = %q, want %q", s.State.Phase, debate.PhaseRatification)
			}

			status, err = debate.SubmitRatification(s, debate.SideAgainst, debate.Ratification{
				Accept: tc.agAcc, Explanation: "second ratification",
			})
			if err != nil {
				t.Fatalf("second SubmitRatification: %v", err)
			}
			if status != tc.want {
				t.Errorf("status = %q, want %q", status, tc.want)
			}
			if s.State.RatificationStatus != tc.want {
				t.Errorf("state ratification status = %q, want %q", s.State.RatificationStatus, tc.want)
			}
			if s.State.Phase != debate.PhaseCompleted {
				t.Errorf("phase = %q, want %q", s.State.Phase, debate.PhaseCompleted)
			}

			// Duplicate ratification is rejected.
			if _, err := debate.SubmitRatification(s, debate.SideFor, debate.Ratification{
				Accept: tc.forAcc, Explanation: "again",
			}); err == nil {
				t.Error("duplicate SubmitRatification succeeded, want error")
			}
		})
	}

	t.Run("empty explanation rejected", func(t *testing.T) {
		forSide, againstSide := winnerScores()
		s := makeCompletedSession(t, forSide, againstSide)
		if _, err := debate.SubmitRatification(s, debate.SideFor, debate.Ratification{
			Accept: true, Explanation: "  ",
		}); err == nil {
			t.Fatal("SubmitRatification accepted empty explanation, want error")
		}
	})

	t.Run("clean session verifies", func(t *testing.T) {
		forSide, againstSide := winnerScores()
		s := makeCompletedSession(t, forSide, againstSide)
		if _, err := debate.SubmitRatification(s, debate.SideFor, debate.Ratification{
			Accept: true, Explanation: "ok",
		}); err != nil {
			t.Fatalf("SubmitRatification: %v", err)
		}
		if _, err := debate.SubmitRatification(s, debate.SideAgainst, debate.Ratification{
			Accept: true, Explanation: "ok",
		}); err != nil {
			t.Fatalf("SubmitRatification: %v", err)
		}
		problems, err := debate.VerifySession(s.Dir)
		if err != nil {
			t.Fatalf("VerifySession: %v", err)
		}
		if len(problems) != 0 {
			t.Errorf("VerifySession problems = %v, want none", problems)
		}
	})
}

func TestVerifyDetectsTamperedVerdict(t *testing.T) {
	s := makeCompletedSession(t, sideScores(5, 9, 9, 9), sideScores(5, 5, 5, 5))

	statePath := filepath.Join(s.Dir, "state.json")
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state.json: %v", err)
	}
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("decode state.json: %v", err)
	}
	verdict, _ := st["verdict"].(map[string]any)
	if verdict == nil {
		t.Fatal("state.json has no verdict object")
	}
	replaced := false
	for k := range verdict {
		if strings.EqualFold(k, "winner") {
			cur, _ := verdict[k].(string)
			if cur == "FOR" {
				verdict[k] = "AGAINST"
			} else {
				verdict[k] = "FOR"
			}
			replaced = true
		}
	}
	if !replaced {
		t.Fatal("state.json verdict has no winner key")
	}
	tampered, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		t.Fatalf("re-encode state.json: %v", err)
	}
	if err := os.WriteFile(statePath, tampered, 0o644); err != nil {
		t.Fatalf("write tampered state.json: %v", err)
	}

	problems, err := debate.VerifySession(s.Dir)
	if err != nil {
		t.Fatalf("VerifySession: %v", err)
	}
	if len(problems) == 0 {
		t.Fatal("VerifySession reported no problems for tampered verdict")
	}
}

// ---------------------------------------------------------------------------
// locking
// ---------------------------------------------------------------------------

func TestLockContention(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 1})

	release, err := storage.AcquireLock(s.Dir)
	if err != nil {
		t.Fatalf("AcquireLock: %v", err)
	}
	_, err = debate.SubmitSubmission(s, debate.SideFor, debate.Submission{Argument: "blocked"})
	if err == nil {
		release()
		t.Fatal("SubmitSubmission succeeded while lock held, want error")
	}
	if !strings.Contains(err.Error(), "session locked") {
		t.Errorf("error = %q, want it to mention session locked", err)
	}
	release()

	mustSubmit(t, s, debate.SideFor, debate.Submission{Argument: "after release"})
}
