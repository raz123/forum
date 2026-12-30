// Package agents drives debate agents over HTTP: it builds request packets,
// POSTs them to agent endpoints, and runs the two sides concurrently.
//
// Sessions are single-writer; all mutation of a session goes through the
// debate package's exported operations, which take the session lock
// internally. Session is therefore not safe for concurrent goroutines:
// RunRound only reads packets (already built) and writes into local results.
package agents

import (
	"context"

	"forum/internal/debate"
)

// SubmissionResult pairs a submission with the model that produced it.
type SubmissionResult struct {
	Submission debate.Submission
	Model      string
}

// BallotResult pairs a ballot with the model that produced it.
type BallotResult struct {
	Ballot debate.Ballot
	Model  string
}

// Agent submits a debate packet for one side of one round.
type Agent interface {
	Submit(ctx context.Context, p debate.Packet) (SubmissionResult, error)
}

// BallotAgent casts a ballot from a ballot packet.
type BallotAgent interface {
	Ballot(ctx context.Context, p debate.BallotPacket) (BallotResult, error)
}
