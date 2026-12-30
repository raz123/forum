package debate_test

import (
	"strings"
	"testing"

	"forum/internal/debate"
	"forum/internal/evidence"
)

func citedEvidence(claims ...string) []debate.EvidenceInput {
	out := []debate.EvidenceInput{}
	for _, c := range claims {
		out = append(out, debate.EvidenceInput{Claim: c, Source: "https://e/" + c, Status: "cited"})
	}
	return out
}

// floorRounds2 advances a floor session through round 1 into round 2.
// AGAINST round 1 has two cited entries, FOR has one.
func floorRounds2(t *testing.T) *debate.Session {
	t.Helper()
	s := newSession(t, debate.CreateOptions{Rounds: 2, EvidenceFloor: true})
	submitBoth(t, s,
		debate.Submission{Argument: "for r1", Evidence: citedEvidence("for1")},
		debate.Submission{Argument: "ag r1", Evidence: citedEvidence("ag1", "ag2")})
	if p := advanceOK(t, s); p != debate.PhaseDebating {
		t.Fatalf("phase = %q, want debating round2", p)
	}
	return s
}

func completeForR2(verdict string) debate.Submission {
	return debate.Submission{
		Argument: "for r2",
		Evidence: citedEvidence("for2"),
		ClaimResponses: []debate.ClaimResponse{
			{EvidenceID: "R01-AGAINST-01", Verdict: verdict, Grounds: "grounds one"},
			{EvidenceID: "R01-AGAINST-02", Verdict: "accepted", Grounds: "grounds two"},
		},
	}
}

func completeAgainstR2() debate.Submission {
	return debate.Submission{
		Argument: "ag r2",
		Evidence: citedEvidence("ag3"),
		ClaimResponses: []debate.ClaimResponse{
			{EvidenceID: "R01-FOR-01", Verdict: "accepted", Grounds: "ok"},
		},
	}
}

func TestClaimResponseShapeValidation(t *testing.T) {
	base := debate.Submission{Argument: "a"}
	cases := []struct {
		name string
		cr   []debate.ClaimResponse
		want string
	}{
		{"bad verdict", []debate.ClaimResponse{{EvidenceID: "X", Verdict: "maybe", Grounds: "g"}}, "verdict"},
		{"empty grounds", []debate.ClaimResponse{{EvidenceID: "X", Verdict: "accepted", Grounds: "  "}}, "grounds"},
		{"empty id", []debate.ClaimResponse{{EvidenceID: "", Verdict: "accepted", Grounds: "g"}}, "evidence_id"},
		{"duplicate", []debate.ClaimResponse{{EvidenceID: "X", Verdict: "accepted", Grounds: "g"}, {EvidenceID: "X", Verdict: "disputed", Grounds: "g2"}}, "duplicate"},
	}
	for _, tc := range cases {
		sub := base
		sub.ClaimResponses = tc.cr
		errs := debate.ValidateSubmission(sub)
		if len(errs) == 0 || !strings.Contains(errs.Error(), tc.want) {
			t.Errorf("%s: errs = %v, want containing %q", tc.name, errs, tc.want)
		}
	}
	// Valid shape passes shape validation.
	sub := base
	sub.ClaimResponses = []debate.ClaimResponse{{EvidenceID: "X", Verdict: "disputed", Grounds: "g"}}
	if errs := debate.ValidateSubmission(sub); len(errs) != 0 {
		t.Errorf("valid claim response errs = %v", errs)
	}
}

func TestClaimCoverageFloorRound2(t *testing.T) {
	t.Run("missing entirely rejects listing ids", func(t *testing.T) {
		s := floorRounds2(t)
		_, err := debate.SubmitSubmission(s, debate.SideFor, debate.Submission{Argument: "for r2", Evidence: citedEvidence("for2")})
		if err == nil || !strings.Contains(err.Error(), "R01-AGAINST-01") || !strings.Contains(err.Error(), "R01-AGAINST-02") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("partial rejects listing missing", func(t *testing.T) {
		s := floorRounds2(t)
		sub := completeForR2("accepted")
		sub.ClaimResponses = sub.ClaimResponses[:1]
		_, err := debate.SubmitSubmission(s, debate.SideFor, sub)
		if err == nil || !strings.Contains(err.Error(), "R01-AGAINST-02") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("unknown id rejected", func(t *testing.T) {
		s := floorRounds2(t)
		sub := completeForR2("accepted")
		sub.ClaimResponses = append(sub.ClaimResponses, debate.ClaimResponse{EvidenceID: "R01-FOR-01", Verdict: "accepted", Grounds: "g"})
		_, err := debate.SubmitSubmission(s, debate.SideFor, sub)
		if err == nil || !strings.Contains(err.Error(), "unknown") || !strings.Contains(err.Error(), "R01-FOR-01") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("complete coverage accepted and persisted", func(t *testing.T) {
		s := floorRounds2(t)
		stored, err := debate.SubmitSubmission(s, debate.SideFor, completeForR2("disputed"))
		if err != nil {
			t.Fatalf("submit: %v", err)
		}
		if len(stored.ClaimResponses) != 2 || stored.ClaimResponses[0].Verdict != "disputed" {
			t.Fatalf("stored = %+v", stored.ClaimResponses)
		}
		loaded, ok, err := debate.LoadSubmission(s, 2, debate.SideFor)
		if err != nil || !ok || len(loaded.ClaimResponses) != 2 {
			t.Fatalf("loaded ok=%v err=%v cr=%v", ok, err, loaded.ClaimResponses)
		}
	})
	t.Run("floor off round2 no coverage required", func(t *testing.T) {
		s := newSession(t, debate.CreateOptions{Rounds: 2})
		submitBoth(t, s,
			debate.Submission{Argument: "f1", Evidence: citedEvidence("f1")},
			debate.Submission{Argument: "a1", Evidence: citedEvidence("a1")})
		advanceOK(t, s)
		if _, err := debate.SubmitSubmission(s, debate.SideFor, debate.Submission{Argument: "f2", Evidence: citedEvidence("f2")}); err != nil {
			t.Fatalf("floor-off submit: %v", err)
		}
	})
	t.Run("round1 no coverage required even floor", func(t *testing.T) {
		s := newSession(t, debate.CreateOptions{Rounds: 2, EvidenceFloor: true})
		if _, err := debate.SubmitSubmission(s, debate.SideFor, debate.Submission{Argument: "f1", Evidence: citedEvidence("f1x")}); err != nil {
			t.Fatalf("r1 submit: %v", err)
		}
	})
}

func TestPacketClaimResponseSkeleton(t *testing.T) {
	s := floorRounds2(t)
	p, err := debate.BuildPacket(s, debate.SideFor)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.OpponentEvidenceIDs) != 2 || p.OpponentEvidenceIDs[0] != "R01-AGAINST-01" || p.OpponentEvidenceIDs[1] != "R01-AGAINST-02" {
		t.Fatalf("ids = %v", p.OpponentEvidenceIDs)
	}
	if len(p.OpponentPreviousEvidence) != 2 {
		t.Fatalf("prev evidence = %v", p.OpponentPreviousEvidence)
	}
	if len(p.RequiredOutput.ClaimResponses) != 2 {
		t.Fatalf("skeleton = %v", p.RequiredOutput.ClaimResponses)
	}
	for i, cr := range p.RequiredOutput.ClaimResponses {
		if cr.EvidenceID != p.OpponentEvidenceIDs[i] || cr.Verdict != "accepted" || strings.TrimSpace(cr.Grounds) == "" {
			t.Errorf("skeleton[%d] = %+v", i, cr)
		}
	}
	// Round 1: empty.
	s1 := newSession(t, debate.CreateOptions{Rounds: 2, EvidenceFloor: true})
	p1, err := debate.BuildPacket(s1, debate.SideFor)
	if err != nil {
		t.Fatal(err)
	}
	if len(p1.OpponentEvidenceIDs) != 0 || len(p1.OpponentPreviousEvidence) != 0 || len(p1.RequiredOutput.ClaimResponses) != 0 {
		t.Fatalf("r1 packet ids=%v prev=%v cr=%v", p1.OpponentEvidenceIDs, p1.OpponentPreviousEvidence, p1.RequiredOutput.ClaimResponses)
	}
	if p1.OpponentEvidenceIDs == nil || p1.OpponentPreviousEvidence == nil || p1.RequiredOutput.ClaimResponses == nil {
		t.Error("r1 packet slices should be non-nil empty")
	}
}

func disputedReviewSession(t *testing.T) *debate.Session {
	t.Helper()
	s := floorRounds2(t)
	mustSubmit(t, s, debate.SideFor, completeForR2("disputed"))
	mustSubmit(t, s, debate.SideAgainst, completeAgainstR2())
	if p := advanceOK(t, s); p != debate.PhaseEvidenceReview {
		t.Fatalf("phase = %q", p)
	}
	return s
}

func TestBuildReviewPacketDisputed(t *testing.T) {
	s := disputedReviewSession(t)
	rp, err := debate.BuildReviewPacket(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(rp.DisputedClaims) != 1 {
		t.Fatalf("disputed = %+v", rp.DisputedClaims)
	}
	dc := rp.DisputedClaims[0]
	if dc.EvidenceID != "R01-AGAINST-01" || dc.ChallengerSide != debate.SideFor || dc.Grounds != "grounds one" || dc.Entry.ID != "R01-AGAINST-01" {
		t.Errorf("disputed claim = %+v", dc)
	}
	if !strings.Contains(rp.ReviewRubric, "Red-team") && !strings.Contains(rp.ReviewRubric, "disputed in claim_responses") {
		t.Errorf("rubric missing red-team duty: %q", rp.ReviewRubric)
	}
	if len(rp.Entries) == 0 {
		t.Error("entries empty")
	}
	// Wrong phase.
	s2 := newSession(t, debate.CreateOptions{Rounds: 1})
	if _, err := debate.BuildReviewPacket(s2); err == nil {
		t.Fatal("BuildReviewPacket succeeded in debating phase")
	}
}

func TestBallotPacketDisputedClaims(t *testing.T) {
	s := disputedReviewSession(t)
	reviewAllRemaining(t, s)
	if err := evidence.FreezeEvidence(s); err != nil {
		t.Fatal(err)
	}
	bp, err := debate.BuildBallotPacket(s, debate.SideFor)
	if err != nil {
		t.Fatal(err)
	}
	if len(bp.DisputedClaims) != 1 || bp.DisputedClaims[0].EvidenceID != "R01-AGAINST-01" {
		t.Fatalf("ballot disputed = %+v", bp.DisputedClaims)
	}
}

func TestFreezeGuardUnreviewed(t *testing.T) {
	s, _, _ := round1WithEvidence(t)
	err := evidence.FreezeEvidence(s)
	if err == nil {
		t.Fatal("freeze with unreviewed entries succeeded")
	}
	if !strings.Contains(err.Error(), "R01-FOR-01") || !strings.Contains(err.Error(), "R01-AGAINST-01") || !strings.Contains(err.Error(), "2 unreviewed") {
		t.Fatalf("err = %v", err)
	}
	reviewAllRemaining(t, s)
	if err := evidence.FreezeEvidence(s); err != nil {
		t.Fatalf("freeze after reviews: %v", err)
	}
}

func TestFreezeGuardCapsList(t *testing.T) {
	s := newSession(t, debate.CreateOptions{Rounds: 1})
	ev := []debate.EvidenceInput{}
	for range 12 {
		ev = append(ev, debate.EvidenceInput{Claim: "c", Source: "s", Status: "cited"})
	}
	submitBoth(t, s,
		debate.Submission{Argument: "f", Evidence: ev},
		debate.Submission{Argument: "a"})
	advanceOK(t, s)
	err := evidence.FreezeEvidence(s)
	if err == nil || !strings.Contains(err.Error(), "12 unreviewed") || !strings.Contains(err.Error(), "+2 more") {
		t.Fatalf("err = %v", err)
	}
}

func TestExportMarkdownClaimResponses(t *testing.T) {
	s := floorRounds2(t)
	mustSubmit(t, s, debate.SideFor, completeForR2("disputed"))
	md, err := debate.ExportMarkdown(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "Claim responses:") || !strings.Contains(md, "R01-AGAINST-01: disputed") || !strings.Contains(md, "grounds one") {
		t.Fatalf("export missing claim responses:\n%s", md)
	}
}

func TestApplyReviewsPartial(t *testing.T) {
	s, forID, agID := round1WithEvidence(t)
	applied, err := evidence.ApplyReviews(s, []debate.ReviewInput{
		{ID: forID, Outcome: "supports", Note: "ok"},
		{ID: "R99-FOR-99", Outcome: "supports"},
		{ID: agID, Outcome: "supports"},
	})
	if err == nil || applied != 1 {
		t.Fatalf("applied=%d err=%v", applied, err)
	}
	// First applied, third not.
	if s.Ledger.Entries[0].Review == nil {
		t.Error("first review not applied")
	}
	if s.Ledger.Entries[1].Review != nil {
		t.Error("third review should not be applied after error")
	}
	// Valid applies all remaining.
	applied, err = evidence.ApplyReviews(s, []debate.ReviewInput{{ID: agID, Outcome: "inconclusive", Note: "n"}})
	if err != nil || applied != 1 {
		t.Fatalf("valid applied=%d err=%v", applied, err)
	}
}
