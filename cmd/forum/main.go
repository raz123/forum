// Command forum is the CLI for the file-based forum debate engine: create
// sessions, fetch blind packets, submit arguments, advance rounds,
// review and freeze evidence, cast ballots, ratify verdicts, export
// reports, verify integrity and run the dashboard / HTTP agents.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"forum/internal/agents"
	"forum/internal/dashboard"
	"forum/internal/debate"
	"forum/internal/evidence"
	"forum/internal/storage"
)

const usage = `forum — file-based forum debate engine

Usage:
  forum new <dir> <motion> [--rounds N] [--rubric balanced|logical] [--scope S] [--instructions I] [--evidence-floor|--no-evidence-floor] [--neutral-evaluator] [--require-justifications|--no-require-justifications]
  forum status <dir>
  forum packet --side FOR|AGAINST <dir>
  forum submit --side FOR|AGAINST --file <submission.json> [--model NAME] <dir>
  forum advance <dir>
  forum evidence-review --id <ID> --outcome supports|contradicts|inconclusive|unreviewed [--source S] [--note N] <dir>
  forum evidence-review --from-file <reviews.json> <dir>
  forum review-packet <dir>
  forum evidence-freeze <dir>
  forum ballot-packet --side FOR|AGAINST|NEUTRAL <dir>
  forum submit-ballot --side FOR|AGAINST|NEUTRAL --file <ballot.json> [--model NAME] <dir>
  forum submit-ratification --side FOR|AGAINST --file <ratification.json> <dir>
  forum dashboard <dir> [--out <file>]
  forum export <dir> [--out <file>]
  forum verify <dir>
  forum serve [--addr :8080] [--root sessions]
  forum run-http <dir> [--for-url URL] [--against-url URL] [--ballot]
      (URLs default to FORUM_FOR_URL / FORUM_AGAINST_URL; auth headers to
       FORUM_FOR_AUTH / FORUM_AGAINST_AUTH)

Flags may appear before or after the positional arguments.
`

func die(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func usageErr(msg string) {
	fmt.Fprintln(os.Stderr, "error:", msg)
	fmt.Fprint(os.Stderr, usage)
	os.Exit(1)
}

// reorder moves flags (and their values) in front of the positional
// arguments so the flag package can parse flags that appear after
// positionals. boolFlags are flags that take no value.
func reorder(args []string, boolFlags ...string) []string {
	isBool := map[string]bool{}
	for _, f := range boolFlags {
		isBool[f] = true
	}
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if strings.Contains(name, "=") {
			continue // value already attached
		}
		if !isBool[name] && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, pos...)
}

// parse defines nothing itself; call it after registering flags on fs:
// it reorders args and parses, returning the positional arguments.
func parse(fs *flag.FlagSet, args []string, boolFlags ...string) []string {
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(reorder(args, boolFlags...)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		die(err)
	}
	return fs.Args()
}

// decodeFile decodes a JSON file strictly: unknown fields and trailing
// data are rejected.
func decodeFile(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode %s: unexpected trailing data", path)
	}
	return nil
}

// decodeReviews reads a reviews file: top-level array or {"reviews":[...]}.
func decodeReviews(path string) ([]debate.ReviewInput, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("decode %s: empty file", path)
	}
	decodeStrict := func(v any) error {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(v); err != nil {
			return fmt.Errorf("decode %s: %w", path, err)
		}
		if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			return fmt.Errorf("decode %s: unexpected trailing data", path)
		}
		return nil
	}
	if trimmed[0] == '[' {
		var reviews []debate.ReviewInput
		if err := decodeStrict(&reviews); err != nil {
			return nil, err
		}
		return reviews, nil
	}
	var env struct {
		Reviews []debate.ReviewInput `json:"reviews"`
	}
	if err := decodeStrict(&env); err != nil {
		return nil, err
	}
	if env.Reviews == nil {
		return nil, fmt.Errorf("decode %s: expected array of reviews or {\"reviews\":[...]}", path)
	}
	return env.Reviews, nil
}

func printJSON(v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		die(err)
	}
	fmt.Println(string(data))
}

func requireSide(side string) {
	if side != debate.SideFor && side != debate.SideAgainst {
		usageErr(fmt.Sprintf("--side must be %s or %s, got %q", debate.SideFor, debate.SideAgainst, side))
	}
}

func requireEvaluatorSide(side string) {
	if side != debate.SideFor && side != debate.SideAgainst && side != debate.SideNeutral {
		usageErr(fmt.Sprintf("--side must be %s, %s or %s, got %q", debate.SideFor, debate.SideAgainst, debate.SideNeutral, side))
	}
}

func recordModel(s *debate.Session, side, model string) {
	if model == "" {
		return
	}
	if err := debate.SetModelConfig(s, side, debate.ModelConfig{Endpoint: "manual", Model: model, At: storage.NowUTC()}); err != nil {
		die(err)
	}
}

func oneDir(rest []string, cmd string) string {
	if len(rest) != 1 {
		usageErr(fmt.Sprintf("%s takes exactly one session <dir>", cmd))
	}
	return rest[0]
}

func writeOut(out, content string) {
	if out == "" {
		fmt.Print(content)
		return
	}
	if err := os.WriteFile(out, []byte(content), 0o644); err != nil {
		die(err)
	}
	fmt.Println(out)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(1)
	}
	cmd, args := os.Args[1], os.Args[2:]

	switch cmd {
	case "new":
		fs := flag.NewFlagSet("new", flag.ContinueOnError)
		rounds := fs.Int("rounds", 0, "number of rounds (default 4, 1..10)")
		rubric := fs.String("rubric", "", "rubric: balanced (default) or logical")
		scope := fs.String("scope", "", "scope of the debate")
		instructions := fs.String("instructions", "", "extra instructions for the agents")
		evidenceFloor := fs.Bool("evidence-floor", true, "require evidence floor (default true)")
		noEvidenceFloor := fs.Bool("no-evidence-floor", false, "disable evidence floor")
		neutralEvaluator := fs.Bool("neutral-evaluator", false, "require a NEUTRAL evaluator ballot")
		requireJustifications := fs.Bool("require-justifications", true, "require ballot justifications (default true)")
		noRequireJustifications := fs.Bool("no-require-justifications", false, "do not require ballot justifications")
		rest := parse(fs, args, "evidence-floor", "no-evidence-floor", "neutral-evaluator", "require-justifications", "no-require-justifications")
		if len(rest) < 2 {
			usageErr("new takes <dir> <motion>")
		}
		ef := *evidenceFloor && !*noEvidenceFloor
		rj := *requireJustifications && !*noRequireJustifications
		s, err := debate.Create(rest[0], strings.Join(rest[1:], " "), debate.CreateOptions{
			Rounds:                *rounds,
			Rubric:                *rubric,
			Scope:                 *scope,
			Instructions:          *instructions,
			EvidenceFloor:         ef,
			NeutralEvaluator:      *neutralEvaluator,
			RequireJustifications: rj,
		})
		if err != nil {
			die(err)
		}
		fmt.Println("created debate", s.State.DebateID)
		fmt.Println("dir:", s.Dir)
		fmt.Println("config:", s.Dir+"/config.json")
		fmt.Println("config_hash:", s.Config.ConfigHash)

	case "status":
		fs := flag.NewFlagSet("status", flag.ContinueOnError)
		rest := parse(fs, args)
		s, err := debate.LoadSession(oneDir(rest, "status"))
		if err != nil {
			die(err)
		}
		fmt.Println("debate:", s.State.DebateID)
		fmt.Println("motion:", s.Config.Motion)
		fmt.Println("phase:", s.State.Phase)
		fmt.Printf("round: %d/%d\n", s.State.CurrentRound, s.Config.Rounds)
		fmt.Println("rubric:", s.Config.Rubric)
		fmt.Println("config_hash:", s.Config.ConfigHash)
		frozen := "no"
		if s.Ledger.Frozen {
			frozen = "yes"
		}
		fmt.Printf("ledger: %d entries, frozen: %s\n", len(s.Ledger.Entries), frozen)
		expectedBallots := 2
		if s.Config.NeutralEvaluator {
			expectedBallots = 3
		}
		fmt.Printf("ballots: %d/%d\n", len(s.State.Ballots), expectedBallots)
		if v := s.State.Verdict; v != nil {
			fmt.Printf("verdict: winner %s (FOR %.2f, AGAINST %.2f)\n", v.Winner, v.Scores.FOR, v.Scores.AGAINST)
		} else {
			fmt.Println("verdict: pending")
		}
		if st := s.State.RatificationStatus; st != "" {
			fmt.Println("ratification:", st)
		} else {
			fmt.Println("ratification: pending")
		}

	case "packet":
		fs := flag.NewFlagSet("packet", flag.ContinueOnError)
		side := fs.String("side", "", "FOR or AGAINST")
		rest := parse(fs, args)
		if *side == "" {
			usageErr("packet requires --side")
		}
		requireSide(*side)
		s, err := debate.LoadSession(oneDir(rest, "packet"))
		if err != nil {
			die(err)
		}
		p, err := debate.BuildPacket(s, *side)
		if err != nil {
			die(err)
		}
		printJSON(p)

	case "submit":
		fs := flag.NewFlagSet("submit", flag.ContinueOnError)
		side := fs.String("side", "", "FOR or AGAINST")
		file := fs.String("file", "", "path to the submission JSON")
		model := fs.String("model", "", "model name to record as provenance")
		rest := parse(fs, args)
		if *side == "" || *file == "" {
			usageErr("submit requires --side and --file")
		}
		requireSide(*side)
		s, err := debate.LoadSession(oneDir(rest, "submit"))
		if err != nil {
			die(err)
		}
		var sub debate.Submission
		if err := decodeFile(*file, &sub); err != nil {
			die(err)
		}
		stored, err := debate.SubmitSubmission(s, *side, sub)
		if err != nil {
			die(err)
		}
		recordModel(s, *side, *model)
		printJSON(stored)

	case "advance":
		fs := flag.NewFlagSet("advance", flag.ContinueOnError)
		rest := parse(fs, args)
		s, err := debate.LoadSession(oneDir(rest, "advance"))
		if err != nil {
			die(err)
		}
		phase, err := debate.Advance(s)
		if err != nil {
			die(err)
		}
		fmt.Println(phase)

	case "evidence-review":
		fs := flag.NewFlagSet("evidence-review", flag.ContinueOnError)
		id := fs.String("id", "", "evidence entry id")
		outcome := fs.String("outcome", "", "supports|contradicts|inconclusive|unreviewed")
		source := fs.String("source", "", "review source (defaults to the entry's source)")
		note := fs.String("note", "", "review note")
		fromFile := fs.String("from-file", "", "path to reviews JSON (array or {\"reviews\":[...]})")
		rest := parse(fs, args)
		if *fromFile != "" && (*id != "" || *outcome != "") {
			usageErr("evidence-review --from-file cannot be combined with --id/--outcome")
		}
		if *fromFile == "" && (*id == "" || *outcome == "") {
			usageErr("evidence-review requires --id and --outcome, or --from-file")
		}
		s, err := debate.LoadSession(oneDir(rest, "evidence-review"))
		if err != nil {
			die(err)
		}
		if *fromFile != "" {
			reviews, err := decodeReviews(*fromFile)
			if err != nil {
				die(err)
			}
			applied, err := evidence.ApplyReviews(s, reviews)
			fmt.Printf("applied %d reviews\n", applied)
			if err != nil {
				die(err)
			}
			break
		}
		if err := evidence.ReviewEvidence(s, *id, *outcome, *source, *note); err != nil {
			die(err)
		}
		fmt.Printf("reviewed %s -> %s\n", *id, *outcome)

	case "review-packet":
		fs := flag.NewFlagSet("review-packet", flag.ContinueOnError)
		rest := parse(fs, args)
		s, err := debate.LoadSession(oneDir(rest, "review-packet"))
		if err != nil {
			die(err)
		}
		p, err := debate.BuildReviewPacket(s)
		if err != nil {
			die(err)
		}
		printJSON(p)

	case "evidence-freeze":
		fs := flag.NewFlagSet("evidence-freeze", flag.ContinueOnError)
		rest := parse(fs, args)
		s, err := debate.LoadSession(oneDir(rest, "evidence-freeze"))
		if err != nil {
			die(err)
		}
		if err := evidence.FreezeEvidence(s); err != nil {
			die(err)
		}
		fmt.Println("evidence frozen; phase=voting")

	case "ballot-packet":
		fs := flag.NewFlagSet("ballot-packet", flag.ContinueOnError)
		side := fs.String("side", "", "FOR, AGAINST or NEUTRAL")
		rest := parse(fs, args)
		if *side == "" {
			usageErr("ballot-packet requires --side")
		}
		requireEvaluatorSide(*side)
		s, err := debate.LoadSession(oneDir(rest, "ballot-packet"))
		if err != nil {
			die(err)
		}
		p, err := debate.BuildBallotPacket(s, *side)
		if err != nil {
			die(err)
		}
		printJSON(p)

	case "submit-ballot":
		fs := flag.NewFlagSet("submit-ballot", flag.ContinueOnError)
		side := fs.String("side", "", "FOR, AGAINST or NEUTRAL")
		file := fs.String("file", "", "path to the ballot JSON")
		model := fs.String("model", "", "model name to record as provenance")
		rest := parse(fs, args)
		if *side == "" || *file == "" {
			usageErr("submit-ballot requires --side and --file")
		}
		requireEvaluatorSide(*side)
		s, err := debate.LoadSession(oneDir(rest, "submit-ballot"))
		if err != nil {
			die(err)
		}
		var b debate.Ballot
		if err := decodeFile(*file, &b); err != nil {
			die(err)
		}
		v, err := debate.SubmitBallot(s, *side, b)
		if err != nil {
			die(err)
		}
		recordModel(s, *side, *model)
		if v == nil {
			fmt.Println("ballot recorded; awaiting the other ballot")
		} else {
			printJSON(v)
		}

	case "submit-ratification":
		fs := flag.NewFlagSet("submit-ratification", flag.ContinueOnError)
		side := fs.String("side", "", "FOR or AGAINST")
		file := fs.String("file", "", "path to the ratification JSON")
		rest := parse(fs, args)
		if *side == "" || *file == "" {
			usageErr("submit-ratification requires --side and --file")
		}
		requireSide(*side)
		s, err := debate.LoadSession(oneDir(rest, "submit-ratification"))
		if err != nil {
			die(err)
		}
		var r debate.Ratification
		if err := decodeFile(*file, &r); err != nil {
			die(err)
		}
		status, err := debate.SubmitRatification(s, *side, r)
		if err != nil {
			die(err)
		}
		if status == "" {
			fmt.Println("ratification recorded; awaiting the other side")
		} else {
			fmt.Println(status)
		}

	case "dashboard":
		fs := flag.NewFlagSet("dashboard", flag.ContinueOnError)
		out := fs.String("out", "", "write the HTML to this file instead of stdout")
		rest := parse(fs, args)
		s, err := debate.LoadSession(oneDir(rest, "dashboard"))
		if err != nil {
			die(err)
		}
		html, err := dashboard.Render(s)
		if err != nil {
			die(err)
		}
		writeOut(*out, html)

	case "export":
		fs := flag.NewFlagSet("export", flag.ContinueOnError)
		out := fs.String("out", "", "write the markdown to this file instead of stdout")
		rest := parse(fs, args)
		s, err := debate.LoadSession(oneDir(rest, "export"))
		if err != nil {
			die(err)
		}
		md, err := debate.ExportMarkdown(s)
		if err != nil {
			die(err)
		}
		writeOut(*out, md)

	case "verify":
		fs := flag.NewFlagSet("verify", flag.ContinueOnError)
		rest := parse(fs, args)
		problems, err := debate.VerifySession(oneDir(rest, "verify"))
		if err != nil {
			die(err)
		}
		if len(problems) == 0 {
			fmt.Println("no problems found")
			return
		}
		for _, p := range problems {
			fmt.Println(p)
		}
		os.Exit(1)

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ContinueOnError)
		addr := fs.String("addr", ":8080", "address to listen on")
		root := fs.String("root", "sessions", "directory holding the debate sessions")
		parse(fs, args)
		handler := dashboard.NewServer(*root)
		srv := &http.Server{Addr: *addr, Handler: handler}
		slog.Info("serving dashboard", "addr", *addr, "root", *root)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			die(err)
		}

	case "run-http":
		fs := flag.NewFlagSet("run-http", flag.ContinueOnError)
		forURL := fs.String("for-url", "", "FOR agent endpoint (default FORUM_FOR_URL)")
		againstURL := fs.String("against-url", "", "AGAINST agent endpoint (default FORUM_AGAINST_URL)")
		ballot := fs.Bool("ballot", false, "run in ballot mode")
		rest := parse(fs, args, "ballot")
		s, err := debate.LoadSession(oneDir(rest, "run-http"))
		if err != nil {
			die(err)
		}
		if *forURL == "" {
			*forURL = os.Getenv("FORUM_FOR_URL")
		}
		if *againstURL == "" {
			*againstURL = os.Getenv("FORUM_AGAINST_URL")
		}
		if *forURL == "" || *againstURL == "" {
			die(errors.New("endpoint required: use --for-url/--against-url or FORUM_FOR_URL/FORUM_AGAINST_URL"))
		}
		authFor := os.Getenv("FORUM_FOR_AUTH")
		authAgainst := os.Getenv("FORUM_AGAINST_AUTH")
		slog.Info("running agents", "dir", s.Dir, "for_url", *forURL, "against_url", *againstURL, "ballot", *ballot)
		if err := agents.RunHTTP(context.Background(), s, *forURL, *againstURL, authFor, authAgainst, *ballot); err != nil {
			die(err)
		}

	default:
		usageErr(fmt.Sprintf("unknown command %q", cmd))
	}
}
