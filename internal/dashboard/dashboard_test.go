package dashboard

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"forum/internal/debate"
	"forum/internal/evidence"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func mustSubmit(t *testing.T, s *debate.Session, side string, sub debate.Submission) {
	t.Helper()
	if _, err := debate.SubmitSubmission(s, side, sub); err != nil {
		t.Fatalf("SubmitSubmission(%s): %v", side, err)
	}
}

// completedRound builds a rounds=1 session that has finished its single round
// (phase evidence_review).
func completedRound(t *testing.T, forArg string) *debate.Session {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "debate")
	s, err := debate.Create(dir, "dashboard motion", debate.CreateOptions{Rounds: 1})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	mustSubmit(t, s, debate.SideFor, debate.Submission{Argument: forArg})
	mustSubmit(t, s, debate.SideAgainst, debate.Submission{Argument: "standard against argument"})
	phase, err := debate.Advance(s)
	if err != nil {
		t.Fatalf("Advance: %v", err)
	}
	if phase != debate.PhaseEvidenceReview {
		t.Fatalf("phase = %q, want %q", phase, debate.PhaseEvidenceReview)
	}
	return s
}

// ratifiedSession builds a rounds=1 session through to the ratification phase
// with an exact tie verdict (both ballots score 50.0 for both sides).
func ratifiedSession(t *testing.T) *debate.Session {
	t.Helper()
	s := completedRound(t, "ordinary for argument")
	if err := evidence.FreezeEvidence(s); err != nil {
		t.Fatalf("FreezeEvidence: %v", err)
	}
	ballot := func(vote string) debate.Ballot {
		side := debate.SideScores{Evidence: 5, Logic: 5, Rebuttal: 5, IntellectualHonesty: 5}
		return debate.Ballot{
			Scores:    debate.BallotScores{FOR: side, AGAINST: side},
			Vote:      vote,
			Rationale: "evenly matched",
		}
	}
	if _, err := debate.SubmitBallot(s, debate.SideFor, ballot(debate.SideFor)); err != nil {
		t.Fatalf("SubmitBallot(FOR): %v", err)
	}
	if _, err := debate.SubmitBallot(s, debate.SideAgainst, ballot(debate.SideAgainst)); err != nil {
		t.Fatalf("SubmitBallot(AGAINST): %v", err)
	}
	if s.State.Phase != debate.PhaseRatification {
		t.Fatalf("phase = %q, want %q", s.State.Phase, debate.PhaseRatification)
	}
	return s
}

// ---------------------------------------------------------------------------
// Render
// ---------------------------------------------------------------------------

func TestRenderEscapesAgentText(t *testing.T) {
	injection := "<script>alert(1)</script>"
	s := completedRound(t, injection)

	html, err := Render(s)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Error("Render output does not contain the escaped form &lt;script&gt;")
	}
	if strings.Contains(html, "<script>alert(1)") {
		t.Error("Render output contains an unescaped <script>alert(1) block")
	}
	if !strings.Contains(html, "dashboard motion") {
		t.Error("Render output does not contain the motion")
	}
}

func TestRenderVerdictPresent(t *testing.T) {
	s := ratifiedSession(t)

	html, err := Render(s)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(html, "dashboard motion") {
		t.Error("Render output does not contain the motion")
	}
	if !strings.Contains(strings.ToLower(html), "verdict") {
		t.Error("Render output does not mention the verdict")
	}
	// The tie verdict's winner token is distinctive in the rendered page.
	if !strings.Contains(html, "TIE") {
		t.Error("Render output does not contain the TIE winner")
	}
	if !strings.Contains(strings.ToLower(html), "ratification") {
		t.Error("Render output does not mention the ratification status")
	}
}

// ---------------------------------------------------------------------------
// server
// ---------------------------------------------------------------------------

func TestServerEndpoints(t *testing.T) {
	root := t.TempDir()

	// Session with one completed round.
	fullID := "debate-full"
	fullDir := filepath.Join(root, fullID)
	full, err := debate.Create(fullDir, "server motion", debate.CreateOptions{Rounds: 1})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	mustSubmit(t, full, debate.SideFor, debate.Submission{Argument: "for argument"})
	mustSubmit(t, full, debate.SideAgainst, debate.Submission{Argument: "against argument"})
	if _, err := debate.Advance(full); err != nil {
		t.Fatalf("Advance: %v", err)
	}

	// Fresh session with no submissions (used for the advance 409 case).
	freshID := "debate-fresh"
	if _, err := debate.Create(filepath.Join(root, freshID), "fresh motion", debate.CreateOptions{Rounds: 1}); err != nil {
		t.Fatalf("Create fresh: %v", err)
	}

	h := NewServer(root)
	do := func(method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	t.Run("list sessions", func(t *testing.T) {
		rec := do(http.MethodGet, "/api/sessions", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, fullID) || !strings.Contains(body, freshID) {
			t.Errorf("session list %s missing seeded ids", body)
		}
		if !strings.Contains(body, "server motion") {
			t.Errorf("session list %s missing motion", body)
		}
	})

	t.Run("transcript", func(t *testing.T) {
		rec := do(http.MethodGet, "/api/sessions/"+fullID+"/transcript", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "for argument") {
			t.Errorf("transcript body %s missing submission text", rec.Body.String())
		}
	})

	t.Run("evidence", func(t *testing.T) {
		rec := do(http.MethodGet, "/api/sessions/"+fullID+"/evidence", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("verdict null before ballots", func(t *testing.T) {
		rec := do(http.MethodGet, "/api/sessions/"+fullID+"/verdict", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, "verdict") || !strings.Contains(body, "null") {
			t.Errorf("verdict body = %s, want a null verdict", body)
		}
	})

	t.Run("create with bad id rejected", func(t *testing.T) {
		rec := do(http.MethodPost, "/api/sessions", `{"id":"../x","motion":"m"}`)
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 400 or 404; body %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("advance without submissions is conflict", func(t *testing.T) {
		rec := do(http.MethodPost, "/api/sessions/"+freshID+"/advance", "")
		if rec.Code != http.StatusConflict {
			t.Errorf("status = %d, want 409; body %s", rec.Code, rec.Body.String())
		}
	})
}

func TestRenderNeutralBallot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "debate")
	s, err := debate.Create(dir, "neutral motion", debate.CreateOptions{Rounds: 1, NeutralEvaluator: true})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	mustSubmit(t, s, debate.SideFor, debate.Submission{Argument: "for argument"})
	mustSubmit(t, s, debate.SideAgainst, debate.Submission{Argument: "against argument"})
	if _, err := debate.Advance(s); err != nil {
		t.Fatal(err)
	}
	if err := evidence.FreezeEvidence(s); err != nil {
		t.Fatal(err)
	}
	mk := func(vote string, fv, av float64) debate.Ballot {
		m := func(v float64) debate.SideScores {
			return debate.SideScores{Evidence: v, Logic: v, Rebuttal: v, IntellectualHonesty: v}
		}
		b := debate.Ballot{Scores: debate.BallotScores{FOR: m(fv), AGAINST: m(av)}, Vote: vote, Rationale: "r"}
		b.Justifications = map[string]map[string]string{
			"FOR":     {"evidence": "for-evidence-just"},
			"AGAINST": {"evidence": "against-evidence-just"},
		}
		return b
	}
	if _, err := debate.SubmitBallot(s, debate.SideFor, mk(debate.SideFor, 5, 5)); err != nil {
		t.Fatal(err)
	}
	if _, err := debate.SubmitBallot(s, debate.SideAgainst, mk(debate.SideAgainst, 5, 5)); err != nil {
		t.Fatal(err)
	}
	v, err := debate.SubmitBallot(s, debate.SideNeutral, mk(debate.SideFor, 5, 5))
	if err != nil || v == nil {
		t.Fatalf("neutral ballot v=%v err=%v", v, err)
	}
	if err := debate.SetModelConfig(s, debate.SideFor, debate.ModelConfig{Endpoint: "manual", Model: "smoke-model", At: "2026-12-30T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	html, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "NEUTRAL") {
		t.Error("dashboard missing NEUTRAL evaluator")
	}
	if !strings.Contains(html, "for-evidence-just") {
		t.Error("dashboard missing justifications")
	}
	if !strings.Contains(html, "smoke-model") {
		t.Error("dashboard missing model provenance")
	}
	md, err := debate.ExportMarkdown(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "NEUTRAL") || !strings.Contains(md, "for-evidence-just") {
		t.Error("export missing NEUTRAL ballot / justifications")
	}
	if !strings.Contains(md, "smoke-model") {
		t.Error("export missing model provenance")
	}
}
