package debate

import (
	"fmt"
	"math"
	"sort"
)

// Rubrics maps a rubric name to its four criterion weights. Each weight
// set sums to 1; Create validates the selected rubric with validateWeights.
var Rubrics = map[string]Weights{
	"balanced": {Evidence: 0.4, Logic: 0.3, Rebuttal: 0.2, IntellectualHonesty: 0.1},
	"logical":  {Evidence: 0.1, Logic: 0.6, Rebuttal: 0.2, IntellectualHonesty: 0.1},
}

// weightsEps is the tolerance for the "weights sum to 1" check.
const weightsEps = 1e-9

// validateWeights reports an error unless every weight is finite and
// non-negative and the four weights sum to 1 within weightsEps.
func validateWeights(w Weights) error {
	named := []struct {
		name string
		val  float64
	}{
		{"evidence", w.Evidence},
		{"logic", w.Logic},
		{"rebuttal", w.Rebuttal},
		{"intellectual_honesty", w.IntellectualHonesty},
	}
	sum := 0.0
	for _, n := range named {
		if math.IsNaN(n.val) || math.IsInf(n.val, 0) || n.val < 0 {
			return fmt.Errorf("weight %s must be a finite number >= 0", n.name)
		}
		sum += n.val
	}
	if math.Abs(sum-1.0) > weightsEps {
		return fmt.Errorf("weights must sum to 1, got %.10g", sum)
	}
	return nil
}

// round2 rounds x to two decimal places (half away from zero).
func round2(x float64) float64 {
	return math.Round(x*100) / 100
}

// weightedSum returns sum(criterion * weight) for one side's scores.
func weightedSum(s SideScores, w Weights) float64 {
	return s.Evidence*w.Evidence +
		s.Logic*w.Logic +
		s.Rebuttal*w.Rebuttal +
		s.IntellectualHonesty*w.IntellectualHonesty
}

// ComputeVerdict derives the verdict from the ballots and weights. It is a
// pure, deterministic function: evaluators are visited in sorted key
// order. For each evaluator and side the raw weighted sum (0..10) is
// scaled to 0..100 and rounded to two decimals; the final score per side
// is the mean over 1-2 evaluators, or the median over >=3 evaluators
// (odd: middle value; even: mean of the two middles), rounded to two
// decimals. The winner is FOR, AGAINST or TIE, decided by comparing the
// rounded finals.
func ComputeVerdict(ballots map[string]Ballot, w Weights) Verdict {
	v := Verdict{PerEvaluator: map[string]map[string]float64{}}

	keys := make([]string, 0, len(ballots))
	for k := range ballots {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var fors, againsts []float64
	for _, k := range keys {
		b := ballots[k]
		evalFOR := round2(weightedSum(b.Scores.FOR, w) * 10)
		evalAGAINST := round2(weightedSum(b.Scores.AGAINST, w) * 10)
		v.PerEvaluator[k] = map[string]float64{
			SideFor:     evalFOR,
			SideAgainst: evalAGAINST,
		}
		fors = append(fors, evalFOR)
		againsts = append(againsts, evalAGAINST)
	}
	if len(fors) > 0 {
		v.Scores.FOR = round2(aggregate(fors))
		v.Scores.AGAINST = round2(aggregate(againsts))
	}
	switch {
	case v.Scores.FOR > v.Scores.AGAINST:
		v.Winner = SideFor
	case v.Scores.FOR < v.Scores.AGAINST:
		v.Winner = SideAgainst
	default:
		v.Winner = "TIE"
	}
	return v
}

// aggregate returns the mean for 1-2 values, the median for >=3.
func aggregate(vals []float64) float64 {
	if len(vals) < 3 {
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		return sum / float64(len(vals))
	}
	s := append([]float64{}, vals...)
	sort.Float64s(s)
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}
