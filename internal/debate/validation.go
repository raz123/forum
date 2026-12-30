package debate

import (
	"fmt"
	"math"
	"strings"
)

// Evidence submission statuses accepted by ValidateSubmission.
const (
	statusCited        = "cited"
	statusHypothetical = "hypothetical"
	statusInference    = "inference"
	statusUnsupported  = "unsupported"
)

// Review outcomes accepted by the evidence review step.
const (
	outcomeSupports     = "supports"
	outcomeContradicts  = "contradicts"
	outcomeInconclusive = "inconclusive"
	outcomeUnreviewed   = "unreviewed"
)

// ValidateSubmission checks a submission at the boundary. It reports all
// problems at once: a non-empty trimmed argument, an evidence status from
// {cited, hypothetical, inference, unsupported}, a non-empty source for
// cited evidence. Improvements is a list of strings (an empty list is
// fine) and needs no further checking.
func ValidateSubmission(sub Submission) ValidationErrors {
	var errs ValidationErrors
	if strings.TrimSpace(sub.Argument) == "" {
		errs = append(errs, ValidationError{Path: "argument", Msg: "must be non-empty"})
	}
	for i, e := range sub.Evidence {
		path := fmt.Sprintf("evidence[%d]", i)
		switch e.Status {
		case statusCited, statusHypothetical, statusInference, statusUnsupported:
		default:
			errs = append(errs, ValidationError{
				Path: path + ".status",
				Msg:  fmt.Sprintf("invalid status %q (want cited|hypothetical|inference|unsupported)", e.Status),
			})
		}
		if e.Status == statusCited && strings.TrimSpace(e.Source) == "" {
			errs = append(errs, ValidationError{
				Path: path + ".source",
				Msg:  "cited evidence requires a non-empty source",
			})
		}
	}
	seenCR := map[string]bool{}
	for i, cr := range sub.ClaimResponses {
		path := fmt.Sprintf("claim_responses[%d]", i)
		if strings.TrimSpace(cr.EvidenceID) == "" {
			errs = append(errs, ValidationError{Path: path + ".evidence_id", Msg: "must be non-empty"})
		} else if seenCR[cr.EvidenceID] {
			errs = append(errs, ValidationError{Path: path + ".evidence_id", Msg: fmt.Sprintf("duplicate evidence_id %q", cr.EvidenceID)})
		}
		seenCR[cr.EvidenceID] = true
		if cr.Verdict != "accepted" && cr.Verdict != "disputed" {
			errs = append(errs, ValidationError{Path: path + ".verdict", Msg: fmt.Sprintf("invalid verdict %q (want accepted|disputed)", cr.Verdict)})
		}
		if strings.TrimSpace(cr.Grounds) == "" {
			errs = append(errs, ValidationError{Path: path + ".grounds", Msg: "must be non-empty"})
		}
	}
	return errs
}

// ValidateBallot checks a ballot at the boundary: all eight criterion
// scores must be numbers in [0,10] (NaN and Inf are rejected), the vote
// must be FOR or AGAINST, and the rationale must be non-empty. weights is
// the rubric the ballot will be scored with; it is validated separately
// by Create/ComputeVerdict callers and only kept here for API symmetry.
func ValidateBallot(b Ballot, weights Weights) ValidationErrors {
	var errs ValidationErrors
	_ = weights

	check := func(path string, v float64) {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 10 {
			errs = append(errs, ValidationError{
				Path: path,
				Msg:  "score must be a number in [0,10]",
			})
		}
	}
	check("scores.FOR.evidence", b.Scores.FOR.Evidence)
	check("scores.FOR.logic", b.Scores.FOR.Logic)
	check("scores.FOR.rebuttal", b.Scores.FOR.Rebuttal)
	check("scores.FOR.intellectual_honesty", b.Scores.FOR.IntellectualHonesty)
	check("scores.AGAINST.evidence", b.Scores.AGAINST.Evidence)
	check("scores.AGAINST.logic", b.Scores.AGAINST.Logic)
	check("scores.AGAINST.rebuttal", b.Scores.AGAINST.Rebuttal)
	check("scores.AGAINST.intellectual_honesty", b.Scores.AGAINST.IntellectualHonesty)

	if b.Vote != SideFor && b.Vote != SideAgainst {
		errs = append(errs, ValidationError{
			Path: "vote",
			Msg:  fmt.Sprintf("invalid vote %q (want FOR or AGAINST)", b.Vote),
		})
	}
	if len(b.Justifications) > 0 {
		validCrit := map[string]bool{}
		for _, c := range Criteria {
			validCrit[c] = true
		}
		for side, crits := range b.Justifications {
			if side != SideFor && side != SideAgainst {
				errs = append(errs, ValidationError{Path: "justifications", Msg: fmt.Sprintf("invalid side %q (want FOR or AGAINST)", side)})
				continue
			}
			for crit, text := range crits {
				if !validCrit[crit] {
					errs = append(errs, ValidationError{Path: fmt.Sprintf("justifications.%s", side), Msg: fmt.Sprintf("invalid criterion %q", crit)})
					continue
				}
				if strings.TrimSpace(text) == "" {
					errs = append(errs, ValidationError{Path: fmt.Sprintf("justifications.%s.%s", side, crit), Msg: "must be non-empty"})
				}
			}
		}
	}
	if strings.TrimSpace(b.Rationale) == "" {
		errs = append(errs, ValidationError{Path: "rationale", Msg: "must be non-empty"})
	}
	return errs
}

// validateRatification checks a ratification at the boundary: the
// explanation must be non-empty (accept may be either bool).
func validateRatification(r Ratification) ValidationErrors {
	var errs ValidationErrors
	if strings.TrimSpace(r.Explanation) == "" {
		errs = append(errs, ValidationError{Path: "explanation", Msg: "must be non-empty"})
	}
	return errs
}

// ratificationStatus derives the final ratification status from the
// verdict and both sides' ratifications. It returns "" while fewer than
// two ratifications are in. Precedence: a TIE verdict always yields
// "tie"; otherwise both accept -> "mutual_agreement", exactly one ->
// "one_sided", neither -> "disagreement".
func ratificationStatus(v *Verdict, ratifications map[string]Ratification) string {
	if len(ratifications) < 2 {
		return ""
	}
	if v != nil && v.Winner == "TIE" {
		return "tie"
	}
	forAccept := ratifications[SideFor].Accept
	againstAccept := ratifications[SideAgainst].Accept
	switch {
	case forAccept && againstAccept:
		return "mutual_agreement"
	case forAccept || againstAccept:
		return "one_sided"
	default:
		return "disagreement"
	}
}
