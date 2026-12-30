// Package tests holds cross-cutting compatibility checks: JSON round-trip
// stability of the session schema and preservation of the project history.
package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"forum/internal/debate"
)

// TestSessionJSONRoundTrip builds a session through the public API, re-reads
// its serialized state/config/ledger bytes into fresh structs, and compares
// them against a fresh LoadSession of the written directory. The explicit key
// checks pin the documented JSON names so renames break this test.
func TestSessionJSONRoundTrip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "debate")
	s, err := debate.Create(dir, "compat motion", debate.CreateOptions{
		Rounds:       1,
		Scope:        "compat scope",
		Instructions: "compat instructions",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := debate.SubmitSubmission(s, debate.SideFor, debate.Submission{
		Argument: "for argument",
		Evidence: []debate.EvidenceInput{{Claim: "c", Source: "https://example.com", Status: "cited"}},
	}); err != nil {
		t.Fatalf("SubmitSubmission FOR: %v", err)
	}
	if _, err := debate.SubmitSubmission(s, debate.SideAgainst, debate.Submission{
		Argument: "against argument",
	}); err != nil {
		t.Fatalf("SubmitSubmission AGAINST: %v", err)
	}
	if _, err := debate.Advance(s); err != nil {
		t.Fatalf("Advance: %v", err)
	}

	// Marshal the in-memory structs to bytes...
	bState, err := json.Marshal(s.State)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	bConfig, err := json.Marshal(s.Config)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}
	bLedger, err := json.Marshal(s.Ledger)
	if err != nil {
		t.Fatalf("marshal ledger: %v", err)
	}

	// ...and unmarshal those bytes into fresh structs.
	var st2 debate.State
	if err := json.Unmarshal(bState, &st2); err != nil {
		t.Fatalf("unmarshal state bytes: %v", err)
	}
	var cfg2 debate.Config
	if err := json.Unmarshal(bConfig, &cfg2); err != nil {
		t.Fatalf("unmarshal config bytes: %v", err)
	}
	var led2 debate.Ledger
	if err := json.Unmarshal(bLedger, &led2); err != nil {
		t.Fatalf("unmarshal ledger bytes: %v", err)
	}
	if !reflect.DeepEqual(st2, s.State) {
		t.Errorf("state round-trip mismatch:\n got %+v\nwant %+v", st2, s.State)
	}
	if !reflect.DeepEqual(cfg2, s.Config) {
		t.Errorf("config round-trip mismatch:\n got %+v\nwant %+v", cfg2, s.Config)
	}
	if !reflect.DeepEqual(led2, s.Ledger) {
		t.Errorf("ledger round-trip mismatch:\n got %+v\nwant %+v", led2, s.Ledger)
	}

	// A fresh load from the written directory must equal the session we built.
	loaded, err := debate.LoadSession(dir)
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	if !reflect.DeepEqual(loaded.State, s.State) {
		t.Errorf("LoadSession state differs from in-memory state:\n got %+v\nwant %+v", loaded.State, s.State)
	}
	if !reflect.DeepEqual(loaded.Config, s.Config) {
		t.Errorf("LoadSession config differs from in-memory config:\n got %+v\nwant %+v", loaded.Config, s.Config)
	}
	if !reflect.DeepEqual(loaded.Ledger, s.Ledger) {
		t.Errorf("LoadSession ledger differs from in-memory ledger:\n got %+v\nwant %+v", loaded.Ledger, s.Ledger)
	}

	// Documented JSON key names must stay stable across releases.
	for _, key := range []string{`"debate_id"`, `"current_round"`, `"config_hash"`, `"model_config"`, `"ratification_status"`} {
		if !strings.Contains(string(bState), key) {
			t.Errorf("state.json JSON missing key %s", key)
		}
	}
	for _, key := range []string{`"motion"`, `"created_at"`, `"config_hash"`} {
		if !strings.Contains(string(bConfig), key) {
			t.Errorf("config.json JSON missing key %s", key)
		}
	}
	for _, key := range []string{`"entries"`, `"frozen_at"`} {
		if !strings.Contains(string(bLedger), key) {
			t.Errorf("ledger JSON missing key %s", key)
		}
	}
}

// TestHistoryPreserved guards the hand-off history: HISTORY.md must exist at
// the repository root and keep the reported prior-system scores.
func TestHistoryPreserved(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "HISTORY.md"))
	if err != nil {
		t.Fatalf("read HISTORY.md: %v", err)
	}
	text := string(b)
	if !strings.Contains(text, "82") {
		t.Error("HISTORY.md no longer contains the token 82")
	}
	if !strings.Contains(text, "77") {
		t.Error("HISTORY.md no longer contains the token 77")
	}
}

// TestHistoricalSessionsVerify loads every committed in-repo debate session
// (05-10) under the current code: config hashes still verify, exactly two
// historical ballots are present, and the stored verdict matches the golden
// result (recomputed by verify). Pins 2-evaluator backward compatibility
// alongside the opt-in neutral-evaluator path.
func TestHistoricalSessionsVerify(t *testing.T) {
	golden := map[string]struct {
		winner string
		forS   float64
		agS    float64
	}{
		"debate-05-reason-moral-truths":     {"FOR", 71.4, 61.3},
		"debate-06-ai-code-review":          {"AGAINST", 68.5, 76.75},
		"debate-07-predestination-freewill": {"FOR", 64.5, 62.5},
		"debate-08-ghadir-khumm":            {"TIE", 70.5, 70.5},
		"debate-09-mutah":                   {"FOR", 76, 72.5},
		"debate-10-ghadir-khumm-rematch":    {"AGAINST", 71, 76.25},
	}
	for dir, want := range golden {
		path := filepath.Join("..", "sessions", dir)
		s, err := debate.LoadSession(path)
		if err != nil {
			t.Errorf("%s: LoadSession: %v", dir, err)
			continue
		}
		if s.Config.NeutralEvaluator {
			t.Errorf("%s: historical session unexpectedly neutral-gated", dir)
		}
		if len(s.State.Ballots) != 2 {
			t.Errorf("%s: %d ballots, want exactly 2 historical", dir, len(s.State.Ballots))
		}
		if s.State.Verdict == nil {
			t.Errorf("%s: no verdict", dir)
			continue
		}
		if s.State.Verdict.Winner != want.winner || s.State.Verdict.Scores.FOR != want.forS || s.State.Verdict.Scores.AGAINST != want.agS {
			t.Errorf("%s: verdict %+v, want %s %.2f-%.2f", dir, s.State.Verdict, want.winner, want.forS, want.agS)
		}
		if probs, err := debate.VerifySession(path); err != nil || len(probs) > 0 {
			t.Errorf("%s: VerifySession probs=%v err=%v", dir, probs, err)
		}
	}
}
