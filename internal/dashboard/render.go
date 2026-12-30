// Package dashboard renders debate sessions as standalone HTML and serves
// them over a small read/create/advance HTTP API.
//
// There is no authentication: the server is a local developer tool and must
// not be exposed beyond localhost.
package dashboard

import (
	"bytes"
	"fmt"
	"html/template"
	"sort"

	"forum/internal/debate"
)

type weightRow struct {
	Label string
	Value float64
}

type transcriptRow struct {
	Round   int
	For     *debate.StoredSubmission
	Against *debate.StoredSubmission
}

type ballotRow struct {
	Evaluator string
	Ballot    debate.Ballot
}

type ratifyRow struct {
	Side        string
	Accept      bool
	Explanation string
	SubmittedAt string
}

type modelRow struct {
	Side     string
	Model    string
	Endpoint string
	At       string
}

// view is the template model for a rendered session.
type view struct {
	DebateID           string
	Motion             string
	Scope              string
	Instructions       string
	Phase              string
	Round              int
	MaxRounds          int
	Rubric             string
	ConfigHash         string
	CreatedAt          string
	Weights            []weightRow
	Transcript         []transcriptRow
	Evidence           []debate.EvidenceEntry
	Ballots            []ballotRow
	Verdict            *debate.Verdict
	RatificationStatus string
	Models             []modelRow
	Ratifications      []ratifyRow
}

// Render returns a standalone HTML document (inline styles, no external
// assets or scripts) visualising the session. All session text passes
// through html/template escaping.
func Render(s *debate.Session) (string, error) {
	if s == nil {
		return "", fmt.Errorf("dashboard: nil session")
	}
	v, err := buildView(s)
	if err != nil {
		return "", err
	}
	t, err := template.New("dashboard").Parse(pageTemplate)
	if err != nil {
		return "", fmt.Errorf("dashboard: parse template: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, v); err != nil {
		return "", fmt.Errorf("dashboard: execute template: %w", err)
	}
	return buf.String(), nil
}

func buildView(s *debate.Session) (view, error) {
	subs, err := debate.AllSubmissions(s)
	if err != nil {
		return view{}, fmt.Errorf("dashboard: read submissions: %w", err)
	}

	v := view{
		DebateID:           s.State.DebateID,
		Motion:             s.Config.Motion,
		Scope:              s.Config.Scope,
		Instructions:       s.Config.Instructions,
		Phase:              s.State.Phase,
		Round:              s.State.CurrentRound,
		MaxRounds:          s.Config.Rounds,
		Rubric:             s.Config.Rubric,
		ConfigHash:         s.Config.ConfigHash,
		CreatedAt:          s.Config.CreatedAt,
		Evidence:           s.Ledger.Entries,
		Verdict:            s.State.Verdict,
		RatificationStatus: s.State.RatificationStatus,
	}
	if v.Evidence == nil {
		v.Evidence = []debate.EvidenceEntry{}
	}

	v.Weights = []weightRow{
		{"Evidence", s.Config.Weights.Evidence},
		{"Logic", s.Config.Weights.Logic},
		{"Rebuttal", s.Config.Weights.Rebuttal},
		{"Intellectual honesty", s.Config.Weights.IntellectualHonesty},
	}

	// AllSubmissions is sorted round then FOR before AGAINST; group by round.
	byRound := map[int]*transcriptRow{}
	var rounds []int
	for i := range subs {
		sub := subs[i]
		row, ok := byRound[sub.Round]
		if !ok {
			row = &transcriptRow{Round: sub.Round}
			byRound[sub.Round] = row
			rounds = append(rounds, sub.Round)
		}
		if sub.Side == debate.SideFor {
			cp := sub
			row.For = &cp
		} else {
			cp := sub
			row.Against = &cp
		}
	}
	sort.Ints(rounds)
	for _, r := range rounds {
		v.Transcript = append(v.Transcript, *byRound[r])
	}

	v.Ballots = sortedBallots(s.State.Ballots)
	v.Ratifications = sortedRatifications(s.State.Ratifications)
	for _, side := range []string{debate.SideFor, debate.SideAgainst, debate.SideNeutral} {
		if mc, ok := s.State.ModelConfig[side]; ok && (mc.Model != "" || mc.Endpoint != "") {
			v.Models = append(v.Models, modelRow{Side: side, Model: mc.Model, Endpoint: mc.Endpoint, At: mc.At})
		}
	}
	return v, nil
}

func sortedBallots(ballots map[string]debate.Ballot) []ballotRow {
	keys := make([]string, 0, len(ballots))
	for k := range ballots {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return sideRank(keys[i]) < sideRank(keys[j]) || (sideRank(keys[i]) == sideRank(keys[j]) && keys[i] < keys[j])
	})
	rows := make([]ballotRow, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, ballotRow{Evaluator: k, Ballot: ballots[k]})
	}
	return rows
}

func sideRank(side string) int {
	switch side {
	case debate.SideFor:
		return 0
	case debate.SideAgainst:
		return 1
	default:
		return 2
	}
}

func sortedRatifications(rs map[string]debate.Ratification) []ratifyRow {
	keys := make([]string, 0, len(rs))
	for k := range rs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return sideRank(keys[i]) < sideRank(keys[j]) || (sideRank(keys[i]) == sideRank(keys[j]) && keys[i] < keys[j])
	})
	rows := make([]ratifyRow, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, ratifyRow{
			Side:        k,
			Accept:      rs[k].Accept,
			Explanation: rs[k].Explanation,
			SubmittedAt: rs[k].SubmittedAt,
		})
	}
	return rows
}

const pageTemplate = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Motion}} — Forum debate</title>
<style>
:root { color-scheme: light dark; }
body { font-family: Georgia, "Times New Roman", serif; max-width: 62rem; margin: 2rem auto; padding: 0 1rem; line-height: 1.55; }
h1 { margin-bottom: .25rem; }
h2 { border-bottom: 1px solid rgba(128,128,128,.45); padding-bottom: .25rem; margin-top: 2.2rem; }
h3 { margin-bottom: .35rem; }
.meta { color: #777; font-size: .9rem; display: flex; flex-wrap: wrap; gap: 1rem; }
table { border-collapse: collapse; width: 100%; margin: .75rem 0; font-size: .95rem; }
th, td { border: 1px solid rgba(128,128,128,.5); padding: .4rem .55rem; text-align: left; vertical-align: top; }
th { background: rgba(128,128,128,.14); }
.arg { white-space: pre-wrap; }
ul.evi { margin: .4rem 0 0; padding-left: 1.1rem; font-size: .88rem; }
.tag { display: inline-block; padding: 0 .45em; border: 1px solid rgba(128,128,128,.6); border-radius: .4em; font-size: .8em; }
.win { font-weight: bold; }
.muted { color: #777; }
.round { margin-bottom: 1.5rem; }
.ballot { margin-bottom: 1.25rem; }
</style>
</head>
<body>
<h1>{{.Motion}}</h1>
<div class="meta">
<span>ID: {{.DebateID}}</span>
<span>Phase: {{.Phase}}</span>
<span>Round: {{.Round}} / {{.MaxRounds}}</span>
<span>Rubric: {{.Rubric}}</span>
<span>Created: {{.CreatedAt}}</span>
<span>Config: {{.ConfigHash}}</span>
</div>
{{if .Scope}}
<h2>Scope</h2>
<p class="arg">{{.Scope}}</p>
{{end}}
{{if .Instructions}}
<h2>Instructions</h2>
<p class="arg">{{.Instructions}}</p>
{{end}}
<h2>Scoring weights</h2>
<table>
<tr><th>Criterion</th><th>Weight</th></tr>
{{range .Weights}}<tr><td>{{.Label}}</td><td>{{.Value}}</td></tr>
{{end}}</table>
<h2>Transcript</h2>
{{if .Models}}
<h2>Model provenance</h2>
<table>
<tr><th>Side</th><th>Model</th><th>Endpoint</th><th>At</th></tr>
{{range .Models}}<tr><td>{{.Side}}</td><td>{{.Model}}</td><td>{{.Endpoint}}</td><td>{{.At}}</td></tr>
{{end}}</table>
{{end}}
{{if .Transcript}}{{range .Transcript}}
<div class="round">
<h3>Round {{.Round}}</h3>
<table>
<tr><th style="width:50%">FOR</th><th style="width:50%">AGAINST</th></tr>
<tr>
<td>{{if .For}}<div class="arg">{{.For.Argument}}</div>
{{if .For.Evidence}}<ul class="evi">{{range .For.Evidence}}<li>[{{.Status}}] {{.Claim}} — {{.Source}}</li>{{end}}</ul>{{end}}
{{if .For.ClaimResponses}}<p>Claim responses:</p><ul class="evi">{{range .For.ClaimResponses}}<li>{{.EvidenceID}}: {{.Verdict}} — {{.Grounds}}</li>{{end}}</ul>{{end}}
{{if .For.RequestEnd}}<p class="muted">Requested end of debate.</p>{{end}}
<p class="muted">Submitted {{.For.SubmittedAt}}</p>{{else}}<span class="muted">not submitted</span>{{end}}</td>
<td>{{if .Against}}<div class="arg">{{.Against.Argument}}</div>
{{if .Against.Evidence}}<ul class="evi">{{range .Against.Evidence}}<li>[{{.Status}}] {{.Claim}} — {{.Source}}</li>{{end}}</ul>{{end}}
{{if .Against.ClaimResponses}}<p>Claim responses:</p><ul class="evi">{{range .Against.ClaimResponses}}<li>{{.EvidenceID}}: {{.Verdict}} — {{.Grounds}}</li>{{end}}</ul>{{end}}
{{if .Against.RequestEnd}}<p class="muted">Requested end of debate.</p>{{end}}
<p class="muted">Submitted {{.Against.SubmittedAt}}</p>{{else}}<span class="muted">not submitted</span>{{end}}</td>
</tr>
</table>
</div>
{{end}}{{else}}<p class="muted">No submissions yet.</p>{{end}}
<h2>Evidence ledger</h2>
{{if .Evidence}}
<table>
<tr><th>ID</th><th>Round</th><th>Side</th><th>Claim</th><th>Source</th><th>Status</th><th>Review</th></tr>
{{range .Evidence}}<tr>
<td>{{.ID}}</td><td>{{.Round}}</td><td>{{.Side}}</td>
<td class="arg">{{.Claim}}</td><td class="arg">{{.Source}}</td>
<td><span class="tag">{{.Status}}</span></td>
<td>{{if .Review}}{{.Review.Outcome}}{{if .Review.Note}} — {{.Review.Note}}{{end}}<br><span class="muted">{{.Review.ReviewedAt}}</span>{{else}}-{{end}}</td>
</tr>{{end}}
</table>
{{else}}<p class="muted">Ledger empty.</p>{{end}}
<h2>Ballots</h2>
{{if .Ballots}}{{range .Ballots}}
<div class="ballot">
<h3>Evaluator {{.Evaluator}}: <span class="win">{{.Ballot.Vote}}</span> <span class="muted">({{.Ballot.SubmittedAt}})</span></h3>
<table>
<tr><th>Side</th><th>Evidence</th><th>Logic</th><th>Rebuttal</th><th>Intellectual honesty</th></tr>
<tr><td>FOR</td><td>{{.Ballot.Scores.FOR.Evidence}}</td><td>{{.Ballot.Scores.FOR.Logic}}</td><td>{{.Ballot.Scores.FOR.Rebuttal}}</td><td>{{.Ballot.Scores.FOR.IntellectualHonesty}}</td></tr>
<tr><td>AGAINST</td><td>{{.Ballot.Scores.AGAINST.Evidence}}</td><td>{{.Ballot.Scores.AGAINST.Logic}}</td><td>{{.Ballot.Scores.AGAINST.Rebuttal}}</td><td>{{.Ballot.Scores.AGAINST.IntellectualHonesty}}</td></tr>
</table>
<p class="arg">{{.Ballot.Rationale}}</p>
{{if .Ballot.Justifications}}<ul class="evi">{{range $sd, $crits := .Ballot.Justifications}}{{range $crit, $txt := $crits}}<li>{{$sd}} {{$crit}}: {{$txt}}</li>{{end}}{{end}}</ul>{{end}}
</div>
{{end}}{{else}}<p class="muted">No ballots yet.</p>{{end}}
<h2>Verdict</h2>
{{if .Verdict}}
<p>Winner: <span class="win">{{.Verdict.Winner}}</span> — FOR {{.Verdict.Scores.FOR}} / AGAINST {{.Verdict.Scores.AGAINST}}</p>
{{if .Verdict.PerEvaluator}}
<table>
<tr><th>Evaluator</th><th>FOR</th><th>AGAINST</th></tr>
{{range $eval, $scores := .Verdict.PerEvaluator}}<tr><td>{{$eval}}</td><td>{{index $scores "FOR"}}</td><td>{{index $scores "AGAINST"}}</td></tr>
{{end}}</table>
{{end}}{{else}}<p class="muted">No verdict yet.</p>{{end}}
<h2>Ratification</h2>
<p>Status: {{if .RatificationStatus}}<span class="win">{{.RatificationStatus}}</span>{{else}}<span class="muted">pending</span>{{end}}</p>
{{if .Ratifications}}
<table>
<tr><th>Side</th><th>Accept</th><th>Explanation</th><th>Submitted</th></tr>
{{range .Ratifications}}<tr>
<td>{{.Side}}</td><td>{{if .Accept}}yes{{else}}no{{end}}</td>
<td class="arg">{{.Explanation}}</td><td>{{.SubmittedAt}}</td>
</tr>{{end}}
</table>
{{end}}
</body>
</html>
`
