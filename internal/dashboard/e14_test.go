package dashboard

import (
	"path/filepath"
	"strings"
	"testing"

	"forum/internal/debate"
)

func TestRenderClaimResponsesEscaped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "debate")
	s, err := debate.Create(dir, "cr motion", debate.CreateOptions{Rounds: 2, EvidenceFloor: true})
	if err != nil {
		t.Fatal(err)
	}
	cited := func(c string) debate.EvidenceInput {
		return debate.EvidenceInput{Claim: c, Source: "https://e/" + c, Status: "cited"}
	}
	mustSubmit(t, s, debate.SideFor, debate.Submission{Argument: "f1", Evidence: []debate.EvidenceInput{cited("f1")}})
	mustSubmit(t, s, debate.SideAgainst, debate.Submission{Argument: "a1", Evidence: []debate.EvidenceInput{cited("a1")}})
	if _, err := debate.Advance(s); err != nil {
		t.Fatal(err)
	}
	mustSubmit(t, s, debate.SideFor, debate.Submission{
		Argument: "f2", Evidence: []debate.EvidenceInput{cited("f2")},
		ClaimResponses: []debate.ClaimResponse{{EvidenceID: "R01-AGAINST-01", Verdict: "disputed", Grounds: "<script>alert(1)</script>"}},
	})
	html, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "Claim responses:") || !strings.Contains(html, "R01-AGAINST-01") || !strings.Contains(html, "disputed") {
		t.Error("dashboard missing claim responses")
	}
	if !strings.Contains(html, "&lt;script&gt;") || strings.Contains(html, "<script>alert(1)") {
		t.Error("claim response grounds not escaped")
	}
}
