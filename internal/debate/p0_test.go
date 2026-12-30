package debate_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forum/internal/debate"
	"forum/internal/evidence"
)

func p0Ballot(vote string, forAll, agAll float64) debate.Ballot {
	mk := func(v float64) debate.SideScores {
		return debate.SideScores{Evidence: v, Logic: v, Rebuttal: v, IntellectualHonesty: v}
	}
	return debate.Ballot{
		Scores:    debate.BallotScores{FOR: mk(forAll), AGAINST: mk(agAll)},
		Vote:      vote,
		Rationale: "r",
	}
}

func fullJustifications() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, sd := range []string{debate.SideFor, debate.SideAgainst} {
		out[sd] = map[string]string{}
		for _, c := range debate.Criteria {
			out[sd][c] = "because " + c
		}
	}
	return out
}

func votingP0(t *testing.T, opts debate.CreateOptions) *debate.Session {
	t.Helper()
	if opts.Rounds == 0 {
		opts.Rounds = 1
	}
	s := newSession(t, opts)
	mustSubmit(t, s, debate.SideFor, debate.Submission{Argument: "for arg", Evidence: []debate.EvidenceInput{{Claim: "fc", Source: "https://e/for", Status: "cited"}}})
	mustSubmit(t, s, debate.SideAgainst, debate.Submission{Argument: "ag arg", Evidence: []debate.EvidenceInput{{Claim: "ac", Source: "https://e/ag", Status: "cited"}}})
	advanceOK(t, s)
	reviewAllRemaining(t, s)
	if err := evidence.FreezeEvidence(s); err != nil {
		t.Fatalf("freeze: %v", err)
	}
	return s
}

func TestEvidenceFloor(t *testing.T) {
	// Uncited-only rejected.
	s := newSession(t, debate.CreateOptions{Rounds: 1, EvidenceFloor: true})
	_, err := debate.SubmitSubmission(s, debate.SideFor, debate.Submission{
		Argument: "arg",
		Evidence: []debate.EvidenceInput{{Claim: "c", Status: "unsupported"}},
	})
	if err == nil || !strings.Contains(err.Error(), "FOR") || !strings.Contains(err.Error(), "round 01") {
		t.Fatalf("uncited err = %v", err)
	}
	// >280 claim rejected (also must not consume the slot: retry succeeds).
	_, err = debate.SubmitSubmission(s, debate.SideFor, debate.Submission{
		Argument: "arg",
		Evidence: []debate.EvidenceInput{{Claim: strings.Repeat("x", 281), Source: "https://e/1", Status: "cited"}},
	})
	if err == nil || !strings.Contains(err.Error(), "evidence[0]") {
		t.Fatalf("long claim err = %v", err)
	}
	// 3rd reuse of same source in one submission rejected.
	_, err = debate.SubmitSubmission(s, debate.SideFor, debate.Submission{
		Argument: "arg",
		Evidence: []debate.EvidenceInput{
			{Claim: "a", Source: "https://e/same", Status: "cited"},
			{Claim: "b", Source: "https://e/same", Status: "cited"},
			{Claim: "c", Source: "https://e/same", Status: "cited"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "https://e/same") {
		t.Fatalf("reuse err = %v", err)
	}
	// Valid cited submission accepted.
	mustSubmit(t, s, debate.SideFor, debate.Submission{
		Argument: "arg",
		Evidence: []debate.EvidenceInput{{Claim: "ok", Source: "https://e/ok", Status: "cited"}},
	})
	// Floor-off session accepts uncited and long claims (backcompat).
	s2 := newSession(t, debate.CreateOptions{Rounds: 1})
	mustSubmit(t, s2, debate.SideFor, debate.Submission{
		Argument: "arg",
		Evidence: []debate.EvidenceInput{{Claim: strings.Repeat("x", 500), Status: "unsupported"}},
	})
}

func TestConfigHashLegacyCompat(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 1})
	raw, err := os.ReadFile(filepath.Join(s.Dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"evidence_floor", "neutral_evaluator", "require_justifications"} {
		if _, ok := m[k]; ok {
			t.Fatalf("legacy config should omit %s (all-false): %s", k, raw)
		}
	}
	// Legacy canonical hash (pre-P0 formula) must match stored hash.
	w := s.Config.Weights
	h := sha256.New()
	fmt.Fprintf(h, "%s|%d|%s|%.10g|%.10g|%.10g|%.10g|%s|%s",
		s.Config.Motion, s.Config.Rounds, s.Config.Rubric,
		w.Evidence, w.Logic, w.Rebuttal, w.IntellectualHonesty, s.Config.Scope, s.Config.Instructions)
	if got := hex.EncodeToString(h.Sum(nil)); got != s.Config.ConfigHash {
		t.Fatalf("legacy hash %s != stored %s", got, s.Config.ConfigHash)
	}
	if _, err := debate.LoadSession(s.Dir); err != nil {
		t.Fatalf("LoadSession legacy: %v", err)
	}
}

func TestComputeVerdictMedianAndMean(t *testing.T) {
	w := debate.Rubrics["balanced"]
	b3 := map[string]debate.Ballot{
		debate.SideFor:     p0Ballot(debate.SideFor, 6, 4),
		debate.SideAgainst: p0Ballot(debate.SideAgainst, 8, 7),
		debate.SideNeutral: p0Ballot(debate.SideFor, 9, 6.5),
	}
	v := debate.ComputeVerdict(b3, w)
	// FOR per-evaluator 60,80,90 -> median 80 (mean would be 76.67)
	// AGAINST 40,70,65 -> median 65 (mean 58.33)
	if v.Scores.FOR != 80 || v.Scores.AGAINST != 65 || v.Winner != debate.SideFor {
		t.Fatalf("median verdict = %+v, want 80/65 FOR", v.Scores)
	}
	if _, ok := v.PerEvaluator[debate.SideNeutral]; !ok {
		t.Fatalf("PerEvaluator missing NEUTRAL: %+v", v.PerEvaluator)
	}
	// 2-evaluator regression: mean.
	b2 := map[string]debate.Ballot{
		debate.SideFor:     p0Ballot(debate.SideFor, 6, 4),
		debate.SideAgainst: p0Ballot(debate.SideAgainst, 8, 7),
	}
	v2 := debate.ComputeVerdict(b2, w)
	if v2.Scores.FOR != 70 || v2.Scores.AGAINST != 55 {
		t.Fatalf("mean verdict = %+v, want 70/55", v2.Scores)
	}
}

func TestNeutralGatingAndVerdictWait(t *testing.T) {
	// Not configured: NEUTRAL rejected everywhere.
	s := votingP0(t, debate.CreateOptions{})
	if _, err := debate.BuildBallotPacket(s, debate.SideNeutral); err == nil {
		t.Fatal("BuildBallotPacket NEUTRAL accepted without config")
	}
	// evidence scores here 5 so cap (no supports) is satisfied.
	if _, err := debate.SubmitBallot(s, debate.SideNeutral, p0Ballot(debate.SideFor, 5, 5)); err == nil {
		t.Fatal("SubmitBallot NEUTRAL accepted without config")
	}
	// Configured: verdict waits for NEUTRAL.
	s2 := votingP0(t, debate.CreateOptions{NeutralEvaluator: true})
	if _, err := debate.BuildBallotPacket(s2, debate.SideNeutral); err != nil {
		t.Fatalf("BuildBallotPacket NEUTRAL configured: %v", err)
	}
	if v, err := debate.SubmitBallot(s2, debate.SideFor, p0Ballot(debate.SideFor, 5, 5)); err != nil || v != nil {
		t.Fatalf("FOR ballot v=%v err=%v", v, err)
	}
	if v, err := debate.SubmitBallot(s2, debate.SideAgainst, p0Ballot(debate.SideAgainst, 5, 5)); err != nil || v != nil {
		t.Fatalf("AGAINST ballot should wait for neutral, v=%v err=%v", v, err)
	}
	if s2.State.Phase != debate.PhaseVoting {
		t.Fatalf("phase = %s, want voting (waiting for neutral)", s2.State.Phase)
	}
	v, err := debate.SubmitBallot(s2, debate.SideNeutral, p0Ballot(debate.SideFor, 5, 5))
	if err != nil || v == nil {
		t.Fatalf("NEUTRAL ballot v=%v err=%v", v, err)
	}
	if _, ok := v.PerEvaluator[debate.SideNeutral]; !ok {
		t.Fatal("verdict missing NEUTRAL per-evaluator")
	}
	if _, err := debate.VerifySession(s2.Dir); err != nil {
		t.Fatal(err)
	}
	problems, err := debate.VerifySession(s2.Dir)
	if err != nil || len(problems) != 0 {
		t.Fatalf("verify problems=%v err=%v", problems, err)
	}
}

func TestBallotJustifications(t *testing.T) {
	// ValidateBallot: invalid keys rejected.
	bad := p0Ballot(debate.SideFor, 5, 5)
	bad.Justifications = map[string]map[string]string{"NEUTRAL": {"evidence": "x"}}
	if errs := debate.ValidateBallot(bad, debate.Rubrics["balanced"]); len(errs) == 0 {
		t.Fatal("ValidateBallot accepted invalid justification side")
	}
	bad2 := p0Ballot(debate.SideFor, 5, 5)
	bad2.Justifications = map[string]map[string]string{"FOR": {"bogus": "x"}}
	if errs := debate.ValidateBallot(bad2, debate.Rubrics["balanced"]); len(errs) == 0 {
		t.Fatal("ValidateBallot accepted invalid criterion")
	}
	bad3 := p0Ballot(debate.SideFor, 5, 5)
	bad3.Justifications = map[string]map[string]string{"FOR": {"evidence": "  "}}
	if errs := debate.ValidateBallot(bad3, debate.Rubrics["balanced"]); len(errs) == 0 {
		t.Fatal("ValidateBallot accepted empty justification")
	}

	// RequireJustifications: missing and partial rejected, complete ok.
	s := votingP0(t, debate.CreateOptions{RequireJustifications: true})
	if _, err := debate.SubmitBallot(s, debate.SideFor, p0Ballot(debate.SideFor, 5, 5)); err == nil {
		t.Fatal("ballot without justifications accepted when required")
	}
	partial := p0Ballot(debate.SideFor, 5, 5)
	partial.Justifications = map[string]map[string]string{"FOR": {"evidence": "x"}}
	if _, err := debate.SubmitBallot(s, debate.SideFor, partial); err == nil {
		t.Fatal("partial justifications accepted when required")
	}
	okB := p0Ballot(debate.SideFor, 5, 5)
	okB.Justifications = fullJustifications()
	if _, err := debate.SubmitBallot(s, debate.SideFor, okB); err != nil {
		t.Fatalf("complete justifications rejected: %v", err)
	}
	// Ballot packet skeleton + rubric.
	s2 := votingP0(t, debate.CreateOptions{RequireJustifications: true})
	pkt, err := debate.BuildBallotPacket(s2, debate.SideFor)
	if err != nil {
		t.Fatal(err)
	}
	if pkt.ReviewRubric == "" {
		t.Fatal("ballot packet review_rubric empty")
	}
	if len(pkt.RequiredOutput.Justifications) != 2 {
		t.Fatalf("skeleton justifications = %+v", pkt.RequiredOutput.Justifications)
	}
	for _, sd := range []string{debate.SideFor, debate.SideAgainst} {
		for _, c := range debate.Criteria {
			if pkt.RequiredOutput.Justifications[sd][c] == "" {
				t.Fatalf("skeleton missing %s.%s", sd, c)
			}
		}
	}
}

func TestPacketEvidenceRules(t *testing.T) {
	sOn := newSession(t, debate.CreateOptions{Rounds: 1, EvidenceFloor: true})
	p, err := debate.BuildPacket(sOn, debate.SideFor)
	if err != nil {
		t.Fatal(err)
	}
	if p.EvidenceRules.MinCitedPerRound != 1 || p.EvidenceRules.MaxClaimChars != 280 || p.EvidenceRules.MaxReusePerSource != 2 || !p.EvidenceRules.OneClaimPerEntry {
		t.Fatalf("floor-on rules = %+v", p.EvidenceRules)
	}
	// JSON key present.
	raw, _ := json.Marshal(p)
	if !strings.Contains(string(raw), `"evidence_rules"`) {
		t.Fatalf("packet JSON missing evidence_rules: %s", raw)
	}
	sOff := newSession(t, debate.CreateOptions{Rounds: 1})
	p2, err := debate.BuildPacket(sOff, debate.SideFor)
	if err != nil {
		t.Fatal(err)
	}
	if p2.EvidenceRules.MinCitedPerRound != 0 {
		t.Fatalf("floor-off min_cited = %d, want 0", p2.EvidenceRules.MinCitedPerRound)
	}
}
