package agents

import (
	"context"
	"fmt"
	"sync"
	"time"

	"forum/internal/debate"
)

// maxRoundIterations bounds the rounds loop so a session that never leaves
// the debating phase cannot spin forever.
const maxRoundIterations = 10

// runPair runs two calls concurrently on the shared ctx and joins their
// results after Wait. Each goroutine writes only its own pre-allocated
// variables, so the writes are ordered by Wait and race-free. If either call
// fails, both results are zeroed and the error returned; the caller must not
// submit anything in that case.
func runPair[T any](ctx context.Context, first, second func(context.Context) (T, error)) (T, T, error) {
	var (
		res1, res2 T
		err1, err2 error
	)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		res1, err1 = first(ctx)
	}()
	go func() {
		defer wg.Done()
		res2, err2 = second(ctx)
	}()
	wg.Wait()
	if err1 != nil {
		var zero T
		return zero, zero, fmt.Errorf("for side: %w", err1)
	}
	if err2 != nil {
		var zero T
		return zero, zero, fmt.Errorf("against side: %w", err2)
	}
	return res1, res2, nil
}

// RunRound asks both agents for their submissions concurrently. On any error
// it returns zero results and the error: the caller must submit neither side.
func RunRound(ctx context.Context, forAgent, againstAgent Agent, packetFor, packetAgainst debate.Packet) (SubmissionResult, SubmissionResult, error) {
	return runPair(ctx,
		func(ctx context.Context) (SubmissionResult, error) {
			return forAgent.Submit(ctx, packetFor)
		},
		func(ctx context.Context) (SubmissionResult, error) {
			return againstAgent.Submit(ctx, packetAgainst)
		},
	)
}

// RunRoundBallots asks both agents for their ballots concurrently (same
// joining rules as RunRound).
func RunRoundBallots(ctx context.Context, forAgent, againstAgent BallotAgent, packetFor, packetAgainst debate.BallotPacket) (BallotResult, BallotResult, error) {
	return runPair(ctx,
		func(ctx context.Context) (BallotResult, error) {
			return forAgent.Ballot(ctx, packetFor)
		},
		func(ctx context.Context) (BallotResult, error) {
			return againstAgent.Ballot(ctx, packetAgainst)
		},
	)
}

// RunHTTP drives a full debate (or its ballot phase) against two HTTP agent
// endpoints, recording model config as it goes.
//
// Rounds mode (ballotMode=false): while the session is in the debating
// phase it builds both packets, fetches both submissions concurrently, stores
// them (FOR first; if the AGAINST store fails the FOR submission is already
// on disk and is recoverable), records model config, and advances. At most
// maxRoundIterations rounds run. Any agent error returns before anything is
// submitted for that round.
//
// Ballot mode (ballotMode=true): requires the voting phase; fetches both
// ballots concurrently, stores them, and records model config.
// With a neutral evaluator configured, ballot mode submits only FOR and
// AGAINST; the verdict simply stays pending (no hang) until a NEUTRAL
// ballot is submitted through another path. No neutral HTTP plumbing exists.
//
// Endpoint credentials are passed in; they are never logged.
func RunHTTP(ctx context.Context, s *debate.Session, forURL, againstURL, authFor, authAgainst string, ballotMode bool) error {
	if s == nil {
		return fmt.Errorf("agents: nil session")
	}
	forProvider := &HTTPProvider{URL: forURL, Auth: authFor}
	againstProvider := &HTTPProvider{URL: againstURL, Auth: authAgainst}
	if ballotMode {
		return runBallotPhase(ctx, s, forProvider, againstProvider)
	}
	return runRounds(ctx, s, forProvider, againstProvider, forURL, againstURL)
}

func runRounds(ctx context.Context, s *debate.Session, forAgent, againstAgent *HTTPProvider, forURL, againstURL string) error {
	for i := 0; i < maxRoundIterations && s.State.Phase == debate.PhaseDebating; i++ {
		packetFor, err := debate.BuildPacket(s, debate.SideFor)
		if err != nil {
			return fmt.Errorf("build FOR packet: %w", err)
		}
		packetAgainst, err := debate.BuildPacket(s, debate.SideAgainst)
		if err != nil {
			return fmt.Errorf("build AGAINST packet: %w", err)
		}
		forRes, againstRes, err := RunRound(ctx, forAgent, againstAgent, packetFor, packetAgainst)
		if err != nil {
			return err // nothing submitted this round
		}
		if _, err := debate.SubmitSubmission(s, debate.SideFor, forRes.Submission); err != nil {
			return fmt.Errorf("store FOR submission: %w", err)
		}
		if _, err := debate.SubmitSubmission(s, debate.SideAgainst, againstRes.Submission); err != nil {
			// FOR is already stored; the session stays consistent and the
			// round can be inspected manually before retrying.
			return fmt.Errorf("store AGAINST submission (FOR already stored): %w", err)
		}
		at := time.Now().UTC().Format(time.RFC3339)
		if err := debate.SetModelConfig(s, debate.SideFor, debate.ModelConfig{Endpoint: forURL, Model: forRes.Model, At: at}); err != nil {
			return fmt.Errorf("record FOR model config: %w", err)
		}
		if err := debate.SetModelConfig(s, debate.SideAgainst, debate.ModelConfig{Endpoint: againstURL, Model: againstRes.Model, At: at}); err != nil {
			return fmt.Errorf("record AGAINST model config: %w", err)
		}
		if _, err := debate.Advance(s); err != nil {
			return fmt.Errorf("advance round %d: %w", s.State.CurrentRound, err)
		}
	}
	if s.State.Phase == debate.PhaseDebating {
		return fmt.Errorf("agents: still in phase %q after %d rounds", s.State.Phase, maxRoundIterations)
	}
	return nil
}

func runBallotPhase(ctx context.Context, s *debate.Session, forAgent, againstAgent *HTTPProvider) error {
	if s.State.Phase != debate.PhaseVoting {
		return fmt.Errorf("agents: ballot mode requires phase %q, session is in %q", debate.PhaseVoting, s.State.Phase)
	}
	packetFor, err := debate.BuildBallotPacket(s, debate.SideFor)
	if err != nil {
		return fmt.Errorf("build FOR ballot packet: %w", err)
	}
	packetAgainst, err := debate.BuildBallotPacket(s, debate.SideAgainst)
	if err != nil {
		return fmt.Errorf("build AGAINST ballot packet: %w", err)
	}
	forRes, againstRes, err := RunRoundBallots(ctx, forAgent, againstAgent, packetFor, packetAgainst)
	if err != nil {
		return err // nothing submitted
	}
	if _, err := debate.SubmitBallot(s, debate.SideFor, forRes.Ballot); err != nil {
		return fmt.Errorf("store FOR ballot: %w", err)
	}
	if _, err := debate.SubmitBallot(s, debate.SideAgainst, againstRes.Ballot); err != nil {
		// FOR ballot already stored; SubmitBallot completes the verdict only
		// once both sides are in, so the session is still consistent.
		return fmt.Errorf("store AGAINST ballot (FOR already stored): %w", err)
	}
	at := time.Now().UTC().Format(time.RFC3339)
	if err := debate.SetModelConfig(s, debate.SideFor, debate.ModelConfig{Endpoint: forAgent.URL, Model: forRes.Model, At: at}); err != nil {
		return fmt.Errorf("record FOR model config: %w", err)
	}
	if err := debate.SetModelConfig(s, debate.SideAgainst, debate.ModelConfig{Endpoint: againstAgent.URL, Model: againstRes.Model, At: at}); err != nil {
		return fmt.Errorf("record AGAINST model config: %w", err)
	}
	return nil
}
