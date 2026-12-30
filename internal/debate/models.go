// Package debate implements the protocol state machine for a file-based,
// two-sided forum debate: blind argument packets, a frozen evidence ledger,
// weighted ballots, verdict computation and ratification.
//
// Concurrency: a Session value is NOT safe for concurrent goroutines.
// Every exported mutating operation acquires the session's .lock file
// itself (via WithLock) and releases it when done; LoadSession and the
// read-only helpers never lock. Code that mutates a Session by hand must
// wrap the mutation in WithLock and persist with Save inside the lock.
package debate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"

	"forum/internal/storage"
)

// Protocol phases, in order:
// debating -> evidence_review -> voting -> ratification -> completed.
const (
	PhaseDebating       = "debating"
	PhaseEvidenceReview = "evidence_review"
	PhaseVoting         = "voting"
	PhaseRatification   = "ratification"
	PhaseCompleted      = "completed"
)

// Debate sides.
const (
	SideFor     = "FOR"
	SideAgainst = "AGAINST"
)

// Weights holds the per-criterion rubric weights. All four must sum to 1.
type Weights struct {
	Evidence            float64 `json:"evidence"`
	Logic               float64 `json:"logic"`
	Rebuttal            float64 `json:"rebuttal"`
	IntellectualHonesty float64 `json:"intellectual_honesty"`
}

// Config is the immutable debate configuration, written once to
// config.json at creation and never modified afterwards.
type Config struct {
	Motion       string  `json:"motion"`
	Rounds       int     `json:"rounds"`
	Rubric       string  `json:"rubric"`
	Weights      Weights `json:"weights"`
	Scope        string  `json:"scope"`
	Instructions string  `json:"instructions"`
	CreatedAt    string  `json:"created_at"`
	ConfigHash   string  `json:"config_hash"`
}

// ModelConfig records which model/endpoint served one side. Secrets are
// never stored here (they would break config hashing).
type ModelConfig struct {
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	At       string `json:"at"`
}

// AuditEntry is one append-only audit event.
type AuditEntry struct {
	Event  string `json:"event"`
	At     string `json:"at"`
	Detail string `json:"detail"`
}

// State is the mutable protocol state, persisted to state.json.
type State struct {
	DebateID           string                  `json:"debate_id"`
	Phase              string                  `json:"phase"`
	CurrentRound       int                     `json:"current_round"`
	ConfigHash         string                  `json:"config_hash"`
	ModelConfig        map[string]ModelConfig  `json:"model_config"`
	Audit              []AuditEntry            `json:"audit"`
	Ballots            map[string]Ballot       `json:"ballots"`
	Ratifications      map[string]Ratification `json:"ratifications"`
	Verdict            *Verdict                `json:"verdict"`
	RatificationStatus string                  `json:"ratification_status"`
}

// EvidenceInput is a claim as submitted by a debater.
type EvidenceInput struct {
	Claim  string `json:"claim"`
	Source string `json:"source"`
	Status string `json:"status"`
}

// Review is the adjudication of one ledger entry, decided during the
// evidence_review phase before any ballot is cast.
type Review struct {
	Outcome    string `json:"outcome"`
	Source     string `json:"source"`
	Note       string `json:"note"`
	ReviewedAt string `json:"reviewed_at"`
}

// EvidenceEntry is a ledger row: the immutable submission fields plus the
// optional review.
type EvidenceEntry struct {
	ID     string  `json:"id"`
	Round  int     `json:"round"`
	Side   string  `json:"side"`
	Claim  string  `json:"claim"`
	Source string  `json:"source"`
	Status string  `json:"status"`
	Review *Review `json:"review"`
}

// Submission is what a debater posts for the current round.
type Submission struct {
	Argument     string          `json:"argument"`
	Evidence     []EvidenceInput `json:"evidence"`
	RequestEnd   bool            `json:"request_end"`
	Improvements []string        `json:"improvements"`
}

// StoredSubmission is the persisted, id-assigned form of a Submission.
type StoredSubmission struct {
	Round        int             `json:"round"`
	Side         string          `json:"side"`
	Argument     string          `json:"argument"`
	Evidence     []EvidenceEntry `json:"evidence"`
	RequestEnd   bool            `json:"request_end"`
	Improvements []string        `json:"improvements"`
	SubmittedAt  string          `json:"submitted_at"`
}

// Ledger is the append-only evidence ledger in evidence/ledger.json.
type Ledger struct {
	Entries  []EvidenceEntry `json:"entries"`
	Frozen   bool            `json:"frozen"`
	FrozenAt string          `json:"frozen_at"`
}

// HistoryEntry is one published argument from a completed round, used to
// build blind packets.
type HistoryEntry struct {
	Round    int    `json:"round"`
	Side     string `json:"side"`
	Argument string `json:"argument"`
}

// RequiredOutput declares the JSON shape the agent must reply with.
type RequiredOutput struct {
	Argument     string          `json:"argument"`
	Evidence     []EvidenceInput `json:"evidence"`
	RequestEnd   bool            `json:"request_end"`
	Improvements []string        `json:"improvements"`
}

// Packet is the blind prompt for one side in the current round. It never
// contains current-round opponent material, ballots or ratifications.
type Packet struct {
	DebateID                 string         `json:"debate_id"`
	ConfigHash               string         `json:"config_hash"`
	Round                    int            `json:"round"`
	Side                     string         `json:"side"`
	Motion                   string         `json:"motion"`
	Scope                    string         `json:"scope"`
	Rubric                   string         `json:"rubric"`
	Weights                  Weights        `json:"weights"`
	OpponentPreviousArgument *string        `json:"opponent_previous_argument"`
	History                  []HistoryEntry `json:"history"`
	Instructions             string         `json:"instructions"`
	RequiredOutput           RequiredOutput `json:"required_output"`
}

// SideScores are the four criterion scores (0..10) for one debate side.
type SideScores struct {
	Evidence            float64 `json:"evidence"`
	Logic               float64 `json:"logic"`
	Rebuttal            float64 `json:"rebuttal"`
	IntellectualHonesty float64 `json:"intellectual_honesty"`
}

// BallotScores holds the evaluator's scores for both sides.
type BallotScores struct {
	FOR     SideScores `json:"FOR"`
	AGAINST SideScores `json:"AGAINST"`
}

// Ballot is one evaluator's complete vote.
type Ballot struct {
	Scores      BallotScores `json:"scores"`
	Vote        string       `json:"vote"`
	Rationale   string       `json:"rationale"`
	SubmittedAt string       `json:"submitted_at"`
}

// BallotPacket is the judging prompt: full transcript plus frozen evidence.
type BallotPacket struct {
	DebateID       string             `json:"debate_id"`
	ConfigHash     string             `json:"config_hash"`
	Motion         string             `json:"motion"`
	Rubric         string             `json:"rubric"`
	Weights        Weights            `json:"weights"`
	Transcript     []StoredSubmission `json:"transcript"`
	Evidence       []EvidenceEntry    `json:"evidence"`
	Frozen         bool               `json:"frozen"`
	RequiredOutput Ballot             `json:"required_output"`
}

// VerdictScores are the final 0..100 scores per side.
type VerdictScores struct {
	FOR     float64 `json:"FOR"`
	AGAINST float64 `json:"AGAINST"`
}

// Verdict is the deterministic result of the ballots. PerEvaluator maps
// evaluator side -> debate side -> 0..100 score.
type Verdict struct {
	Scores       VerdictScores                 `json:"scores"`
	PerEvaluator map[string]map[string]float64 `json:"per_evaluator"`
	Winner       string                        `json:"winner"`
}

// Ratification is one side's acceptance of the verdict.
type Ratification struct {
	Accept      bool   `json:"accept"`
	Explanation string `json:"explanation"`
	SubmittedAt string `json:"submitted_at"`
}

// Session bundles the on-disk session: config.json (immutable), state.json
// and evidence/ledger.json (mutable). Session is not safe for concurrent
// goroutines; serialize mutations through WithLock.
type Session struct {
	Dir    string `json:"-"`
	Config Config
	State  State
	Ledger Ledger
}

// CreateOptions carries the optional arguments of Create.
type CreateOptions struct {
	Rounds       int
	Rubric       string
	Scope        string
	Instructions string
}

// ValidationError is one validation problem with a JSON-ish path.
type ValidationError struct {
	Path string
	Msg  string
}

// ValidationErrors is a batch of validation problems.
type ValidationErrors []ValidationError

// Error implements error, joining all problems as "path: msg; ...".
func (v ValidationErrors) Error() string {
	if len(v) == 0 {
		return ""
	}
	out := ""
	for i, e := range v {
		if i > 0 {
			out += "; "
		}
		out += e.Path + ": " + e.Msg
	}
	return out
}

// ConfigHashOf returns the canonical configuration hash: the SHA-256 hex
// digest over "motion|rounds|rubric|w1|w2|w3|w4|scope|instructions", where
// each weight is formatted with %.10g. created_at and config_hash are
// excluded, so the hash is stable across copies of the config and detects
// any post-hoc edit of the substantive fields.
func ConfigHashOf(c Config) string {
	h := sha256.New()
	w := c.Weights
	fmt.Fprintf(h, "%s|%d|%s|%.10g|%.10g|%.10g|%.10g|%s|%s",
		c.Motion, c.Rounds, c.Rubric,
		w.Evidence, w.Logic, w.Rebuttal, w.IntellectualHonesty,
		c.Scope, c.Instructions)
	return hex.EncodeToString(h.Sum(nil))
}

// WithLock runs fn while holding the session's .lock file. It returns the
// error from AcquireLock (message "session locked" on contention) or from
// fn itself. The lock is always released afterwards.
func WithLock(s *Session, fn func() error) error {
	release, err := storage.AcquireLock(s.Dir)
	if err != nil {
		return err
	}
	defer release()
	return fn()
}

// AddAudit appends an audit event to the session state. It does not
// persist; call Save (with the lock held) afterwards.
func AddAudit(s *Session, event, detail string) {
	s.addAudit(event, detail)
}

// addAudit is the internal audit helper.
func (s *Session) addAudit(event, detail string) {
	s.State.Audit = append(s.State.Audit, AuditEntry{
		Event:  event,
		At:     storage.NowUTC(),
		Detail: detail,
	})
}

// debateIDFromDir derives the debate id from the session directory name.
func debateIDFromDir(dir string) string {
	return filepath.Base(filepath.Clean(dir))
}
