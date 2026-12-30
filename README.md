# Forum — file-based debate engine

Forum runs structured, auditable debates between two positions — FOR and
AGAINST — with weighted scoring, a moderated evidence ledger, and a
deterministic verdict that two sides then ratify. Everything is stored as
plain JSON files in a session directory: there is no database, no network
dependency in the core, and zero third-party Go dependencies. The same files
that the engine writes are the files you can read, diff, back up, and audit.

## Implementation status and migration note

This repository contains the **Go implementation**, which is the reference
implementation for the project. It was written from the preserved migration
specification and schema; the debate results it produces are checked against
the schemas and reported results carried over from the earlier work.

The project was originally prototyped in Python (stdlib only). **No Python
source exists in this repository** — the prototype lived elsewhere and was
not copied in. What was preserved is the contract: the JSON schemas for
packets, submissions, ballots and state, the scoring rubrics, and the
reported results of prior debates (see [HISTORY.md](HISTORY.md)). The Go
implementation is therefore both the working engine and the canonical
description of the file formats. If you are looking for the old Python code,
it is not here; this repository is the source of truth going forward.

The Go implementation is complete: creation, blind packet generation,
submissions, round advancement, evidence review and freeze, ballots,
verdict computation, ratification, integrity verification, markdown export,
the HTML dashboard, the dashboard HTTP server, and the HTTP agent runner are
all implemented and tested.

## Repository layout

```
forum/
├── go.mod                      # module forum, go 1.27, zero dependencies
├── cmd/
│   └── forum/
│       └── main.go             # CLI: all subcommands
├── internal/
│   ├── debate/                 # core domain: types, state machine, scoring
│   │   ├── models.go           #   Config/State/Packet/Ballot/Verdict + hashing
│   │   ├── engine.go           #   Create/Load/Submit/Advance/Ballot/Ratify/Verify
│   │   ├── scoring.go          #   ComputeVerdict, rubrics, weight validation
│   │   └── validation.go       #   ValidateSubmission / ValidateBallot
│   ├── storage/
│   │   └── json.go             # atomic JSON writes (.tmp/.bak), session lock, clock
│   ├── evidence/
│   │   ├── ledger.go           #   ledger loading and helpers
│   │   └── review.go           #   ReviewEvidence / FreezeEvidence
│   ├── agents/
│   │   ├── interface.go        #   Agent / BallotAgent interfaces, result types
│   │   ├── provider.go         #   HTTPProvider (direct or wrapper responses)
│   │   └── runner.go           #   RunRound (concurrent), RunHTTP (full loop)
│   └── dashboard/
│       ├── server.go           #   JSON API + pages (ServeMux)
│       ├── render.go           #   Render(): standalone escaped HTML report
│       └── dashboard.html      #   embedded static dashboard page
├── web/
│   └── dashboard.html          # static dashboard page (repo-layout copy)
├── tests/
│   └── compat_test.go          # JSON round-trip + history preservation checks
├── HISTORY.md                  # prior Python-prototype debate summaries
└── README.md                   # this file
```

## Build and run

Requires Go 1.27 (the module declares `go 1.27`; any recent toolchain that
accepts it works). There are no external dependencies to download.

```sh
go build -o forum ./cmd/forum
./forum            # prints usage
```

During development `go run ./cmd/forum <args>` works the same way. All
subcommands print results to stdout; errors go to stderr and exit with
status 1. Flags may appear before or after the positional arguments.

## Manual-mode quickstart

Manual mode means you (or a human agent) supply each submission, ballot and
ratification as a JSON file. The sequence below runs one complete debate
from creation to verification. Substitute your own session directory and
motion.

**1. Create the session.**

```sh
./forum new sessions/debate-01 "Adopt continuous deployment" \
  --rounds 2 --rubric balanced \
  --scope "Engineering practices for a mid-size team" \
  --instructions "Cite at most three pieces of evidence per round."
```

This prints the debate id, directory, config path and `config_hash`. The
config is immutable from this point on: its hash is stored in both
`config.json` and `state.json` and re-checked on every load.

**2. Fetch the blind packet for each side.** A packet contains the motion,
rubric and weights, the opponent's *previous* published argument (nil in
round 1), the history of completed rounds only, and the required output
shape. It never contains current-round opponent material, ballots or
ratifications.

```sh
./forum packet --side FOR      sessions/debate-01 > /tmp/for-r1.json
./forum packet --side AGAINST  sessions/debate-01 > /tmp/against-r1.json
```

**3. Write the submissions and submit them.** A submission file looks like:

```json
{
  "argument": "Continuous deployment with good test coverage surfaces regressions within minutes, so rollback is cheap and releases stop being events.",
  "evidence": [
    {"claim": "Lead time fell from days to hours after the pilot",
     "source": "https://example.com/internal-metrics",
     "status": "cited"}
  ],
  "request_end": false,
  "improvements": []
}
```

`evidence[].status` must be one of `cited`, `hypothetical`, `inference`,
`unsupported`; only `cited` requires a non-empty `source`. Submissions are
decoded strictly — unknown fields are rejected.

```sh
./forum submit --side FOR     --file /tmp/for-r1-sub.json     sessions/debate-01
./forum submit --side AGAINST --file /tmp/against-r1-sub.json sessions/debate-01
```

Each accepted submission is written exclusively to
`inbox/round-NN/SIDE.json` (a duplicate submit fails loudly), gets evidence
ids of the form `R01-FOR-01`, and appends its evidence to the ledger.

**4. Advance the round.**

```sh
./forum advance sessions/debate-01    # prints the new phase
```

Advance requires both sides' submissions for the current round. It writes
`transcript/round-NN.json`, then either increments the round or — when the
round budget is exhausted, or both sides have set `request_end` from round 2
onward — moves to `evidence_review`. Repeat steps 2–4 until the phase
changes.

**5. Review the evidence** (only valid in the `evidence_review` phase). Ids
come from the submissions you accepted or from `evidence/ledger.json`.

```sh
./forum evidence-review --id R01-FOR-01 --outcome supports \
  --note "Numbers match the published report" sessions/debate-01
./forum evidence-review --id R01-AGAINST-01 --outcome contradicts \
  --source "https://example.com/postmortem" --note "Contradicted" sessions/debate-01
```

`--outcome` is one of `supports`, `contradicts`, `inconclusive`, `unreviewed`;
`--source` defaults to the entry's own source. Reviews are recorded, not
silent: the ledger keeps outcome, source, note and timestamp.

**6. Freeze the ledger** — this closes the review window and moves to
`voting`. After freezing, no review or ledger edit is accepted.

```sh
./forum evidence-freeze sessions/debate-01
```

**7. Fetch the ballot packets.** A ballot packet contains the full
transcript, the frozen evidence with reviews, the rubric and weights, and
the required output shape (a ballot).

```sh
./forum ballot-packet --side FOR     sessions/debate-01 > /tmp/for-ballot-packet.json
./forum ballot-packet --side AGAINST sessions/debate-01 > /tmp/against-ballot-packet.json
```

A ballot file looks like:

```json
{
  "scores": {
    "FOR":     {"evidence": 8, "logic": 9, "rebuttal": 7, "intellectual_honesty": 10},
    "AGAINST": {"evidence": 6, "logic": 6, "rebuttal": 6, "intellectual_honesty": 6}
  },
  "vote": "FOR",
  "rationale": "FOR grounded each claim and answered the strongest counterargument."
}
```

All eight criterion scores must be numeric in `[0, 10]`, `vote` must be
`FOR` or `AGAINST`, and `rationale` must be non-empty.

**8. Submit the ballots.**

```sh
./forum submit-ballot --side FOR     --file /tmp/for-ballot.json     sessions/debate-01
./forum submit-ballot --side AGAINST --file /tmp/against-ballot.json sessions/debate-01
```

The first ballot is acknowledged; when both are in, the verdict is computed
deterministically from the ballots, stored, and the phase becomes
`ratification`. The command prints the verdict JSON.

**9. Ratify the verdict.** A ratification file is
`{"accept": true, "explanation": "Scores are consistent with the transcript."}`.

```sh
./forum submit-ratification --side FOR     --file /tmp/for-rat.json     sessions/debate-01
./forum submit-ratification --side AGAINST --file /tmp/against-rat.json sessions/debate-01
```

The second ratification prints the final status: `mutual_agreement` (both
accept), `one_sided` (exactly one accepts), `disagreement` (neither
accepts), or `tie` (the verdict itself was a tie — checked first). The
session then enters `completed`.

**10. Produce outputs and check integrity.**

```sh
./forum dashboard sessions/debate-01 --out dashboard.html   # standalone HTML report
./forum export    sessions/debate-01 --out report.md        # full markdown report
./forum verify    sessions/debate-01                        # exit 1 + list if any problem
./forum status    sessions/debate-01                        # phase, round, ledger, verdict
```

`verify` cross-checks config hashes, per-round submission files, ledger ids
against submission evidence, ledger freeze vs ballots, recomputes the
verdict from the stored ballots, and validates the ratification outcome. It
exits 0 with `no problems found`, or 1 with one line per problem.

## Automated mode (`run-http`)

Automated mode runs both sides against HTTP endpoints you provide; each
endpoint plays one debater (or, in ballot mode, one evaluator).

```sh
export FORUM_FOR_URL="http://127.0.0.1:9001/packet"
export FORUM_AGAINST_URL="http://127.0.0.1:9002/packet"
export FORUM_FOR_AUTH="token-for"          # optional; sent as Authorization: Bearer …
export FORUM_AGAINST_AUTH="token-against"  # optional

./forum run-http sessions/debate-01                 # rounds mode (default)
./forum run-http sessions/debate-01 --ballot        # ballot mode (voting phase)
./forum run-http sessions/debate-01 --for-url http://… --against-url http://…  # flags override env
```

**Endpoint contract.** The runner `POST`s a JSON body with
`Content-Type: application/json` — a `Packet` in rounds mode, a
`BallotPacket` in ballot mode — and expects a JSON response in one of two
shapes:

| Response shape | Rounds mode | Ballot mode |
|---|---|---|
| Direct | a submission object: `{"argument": …, "evidence": […], "request_end": …, "improvements": […]}` | a ballot object: `{"scores": {…}, "vote": …, "rationale": …}` |
| Wrapper | `{"model": "gpt-x", "submission": { … }}` | `{"model": "gpt-x", "ballot": { … }}` |

The wrapper's `model` is recorded in the session's `model_config` (the
direct shape records an empty model name). Responses are decoded strictly:
unknown fields are rejected. Any non-2xx status is an error including the
status code and a truncated body; the auth token is never logged and never
written to session files.

**Loop semantics (rounds mode).** While the phase is `debating`: build both
blind packets, run both agents concurrently, and — only if both succeed —
submit FOR then AGAINST, record `model_config` for both sides, and advance.
A failure on either side returns immediately without submitting either
side's packet for that round (a failure while recording the second
submission leaves the first stored, which is recoverable). The loop is
guarded at 10 iterations and ends when the phase leaves `debating`
(normally `evidence_review`). Ballot mode works the same way in the
`voting` phase: fetch both ballot packets, run both evaluators, submit both
ballots, and the verdict appears when both land.

After a run, `model_config` in `state.json` records endpoint, model name and
timestamp per side — provenance for the audit trail.

## Dashboard server (`serve`)

```sh
./forum serve --addr :8080 --root sessions
```

`--root` is the directory that holds session subdirectories (default
`sessions`); `--addr` is the listen address (default `:8080`). The server
uses Go's `net/http` and carries **no authentication** — it is a local
tool. Bind it to loopback or a trusted network only.

| Method | Path | Response |
|---|---|---|
| GET | `/` | index page listing sessions |
| GET | `/static/dashboard.html` | the dashboard page |
| GET | `/sessions/{id}/dashboard.html` | rendered report for one session |
| GET | `/api/sessions` | `[{id, motion, phase, current_round}]` (invalid sessions skipped) |
| GET | `/api/sessions/{id}` | state + config summary (404 if missing) |
| GET | `/api/sessions/{id}/transcript` | `{"submissions": […]}` |
| GET | `/api/sessions/{id}/evidence` | the evidence ledger |
| GET | `/api/sessions/{id}/verdict` | the verdict, or `{"verdict": null}` |
| POST | `/api/sessions` | create; body `{id?, motion, rounds?, rubric?, scope?, instructions?}`; ids must match `^[A-Za-z0-9._-]+$` (no slashes or `..`); 201 `{id, phase}` |
| POST | `/api/sessions/{id}/advance` | 200 `{phase, current_round}`, or 409 if the round cannot advance |

The one-shot `./forum dashboard <dir> --out file.html` renders the same
report offline without running the server.

## Scoring rubrics

Each evaluator scores both sides on four criteria, each in `[0, 10]`. The
rubric sets the weights (they sum to 1):

| Rubric | Evidence | Logic | Rebuttal | Intellectual honesty |
|---|---:|---:|---:|---:|
| `balanced` (default) | 0.4 | 0.3 | 0.2 | 0.1 |
| `logical` | 0.1 | 0.6 | 0.2 | 0.1 |

Scoring pipeline (deterministic, no clocks or randomness):

1. **Per evaluator, per side:** `Σ(weight × criterion)` × 10, rounded to 2
   decimal places (half away from zero).
2. **Final side score:** with two evaluators, the mean of their scores for
   that side; with three (optional neutral evaluator, see Quality gates),
   the median — robust to one partisan outlier. Rounded to 2 decimal places.
3. **Winner:** the side with the higher rounded final; exactly equal finals
   produce `TIE`.

The verdict is recomputable from the stored ballots at any time —
`verify` does exactly that.

## Evidence rules

- Evidence statuses: `cited`, `hypothetical`, `inference`, `unsupported`.
  `cited` requires a source; the others may omit it.
- Every evidence item gets a sequential id scoped to its submission and
  round: `R01-FOR-01`, `R01-FOR-02`, `R01-AGAINST-01`, …
- The ledger (`evidence/ledger.json`) is append-only during debate. Review
  outcomes (`supports`, `contradicts`, `inconclusive`, `unreviewed`) may only
  be recorded in the `evidence_review` phase.
- `evidence-freeze` seals the ledger (frozen + frozen_at) and opens voting.
  After freezing, no review or ledger change is accepted. Freezing is
  **refused while any entry is unreviewed** (error lists the ids) — a
  half-reviewed ledger can never be sealed.
- **Applying reviews in bulk:** `evidence-review --from-file reviews.json`
  accepts a top-level array or `{"reviews": [...]}` of
  `{id, outcome, source, note}` objects and applies them in order, printing
  the applied count (partial application is reported, never silent).
- **Ballot cap:** a side with no `supports` review may not receive an
  evidence score above 5 in any ballot — such a ballot is rejected with an
  error naming the side. `contradicts` does not count as support.
- **Evidence floor (quality-gated sessions):** when enabled in the frozen
  config, every submission must contain at least one `cited` entry with a
  source, each claim is one proposition of at most 280 characters, and the
  same source may be used at most twice per side per debate. Packets carry
  these rules as `evidence_rules`. Sessions created before this gate existed
  (or with `--no-evidence-floor`) are unaffected.
- **Review rubric:** bundled multi-part claims are `inconclusive` unless
  every subclaim is established by the fetched source; meta-descriptions
  ("the page describes…") support only the factual content actually shown;
  uncited (`inference`/`hypothetical`) claims are `unreviewed`, never
  `supports`. The rubric text travels in every ballot packet
  (`review_rubric`).
- **Claim responses (validity challenges):** from round 2, packets list the
  opponent's previous-round evidence (`opponent_previous_evidence` + ids).
  Submissions carry `claim_responses: [{evidence_id, verdict:
  accepted|disputed, grounds}]`. In evidence-floor sessions coverage is
  enforced: every opponent evidence id from the previous round must be
  answered exactly once (unknown/missing ids are rejected). Disputed claims
  surface in `review-packet` output and in ballot packets
  (`disputed_claims`).
- **Reviewer red-team duty:** for disputed claims the reviewer must check
  the strongest counter-source before recording `supports`; if that
  establishes the opposite on the specific claim, the outcome is
  `contradicts`. Use `review-packet <dir>` during `evidence_review` to get
  the ledger, disputed claims, and rubric in one JSON document.

## Quality gates

New CLI sessions default to `evidence_floor=true` and
`require_justifications=true` (disable with `--no-evidence-floor` /
`--no-require-justifications`); library-created sessions default to off for
compatibility, and pre-existing session configs verify unchanged.

- **Neutral evaluator (`--neutral-evaluator`):** a third independent ballot
  from side `NEUTRAL`; the verdict waits for it and uses the median of three
  per side (see Scoring rubrics). Manual mode: submit it like any ballot
  (`ballot-packet --side NEUTRAL`, `submit-ballot --side NEUTRAL`).
  `run-http --ballot` submits FOR/AGAINST ballots only and will not complete
  a neutral-gated verdict by itself.
- **Criterion justifications:** when required, a ballot must carry a
  non-empty justification for every criterion of both sides
  (`justifications: {FOR: {evidence: …, logic: …}, AGAINST: {…}}`), so scores
  are anchored to specific transcript/evidence references.
- **Model provenance:** manual submits accept `--model NAME`
  (`submit --model …`, `submit-ballot --model …`), recorded per side in
  `state.json` `model_config` (`endpoint: "manual"`) and rendered in the
  dashboard/export. Record it for every agent run — two calls to the same
  model are not independent merely because their labels differ.

## Phases

```
debating ──► evidence_review ──► voting ──► ratification ──► completed
```

| Phase | Allowed operations | Leaves when |
|---|---|---|
| `debating` | `packet`, `submit`, `advance` | round budget exhausted, or both sides request end from round 2 on |
| `evidence_review` | `evidence-review`, `review-packet`, `evidence-freeze` | ledger frozen (all entries reviewed) |
| `voting` | `ballot-packet`, `submit-ballot` | both ballots submitted (verdict computed) |
| `ratification` | `submit-ratification` | both ratifications submitted |
| `completed` | read-only (`status`, `export`, `verify`, dashboard) | terminal |

Illegal transitions are rejected with errors: packets outside `debating`,
reviews outside `evidence_review`, ballots before freeze, ratifications
before `ratification`, duplicate submissions/ballots/ratifications (the
exclusive-create inbox file is the dedup key).

## Session file layout

```
sessions/debate-01/
├── config.json                  # motion, rounds, rubric, weights, scope,
│                                #   instructions, created_at, config_hash
│                                #   — immutable after creation
├── state.json                   # debate_id, phase, current_round, config_hash,
│                                #   model_config, audit, ballots, ratifications,
│                                #   verdict, ratification_status
│                                #   — written atomically; previous copy in .bak
├── .lock                        # present only while an operation holds it
├── inbox/
│   ├── round-01/FOR.json        # one write-once file per side per round
│   ├── round-01/AGAINST.json
│   ├── ballot/FOR.json          # one write-once ballot per side
│   ├── ballot/AGAINST.json
│   ├── ratification/FOR.json    # one write-once ratification per side
│   └── ratification/AGAINST.json
├── outbox/                      # reserved for agent-side outputs
├── transcript/
│   └── round-01.json            # {"round": 1, "submissions": [...]} per completed round
└── evidence/
    └── ledger.json              # append-only entries + frozen/frozen_at
                                 #   — written atomically; previous copy in .bak
```

`config.json` is hashed (SHA-256 over the substantive fields only —
`created_at` and the hash itself are excluded), and the hash is stored in
both `config.json` and `state.json`. `LoadSession` recomputes it and fails
with a `TAMPERED` error on any mismatch; `verify` reports the same as a
problem without failing to load.

## Concurrency and locking

- Every mutating operation (`submit`, `advance`, ballots, ratifications,
  evidence review/freeze, the runner's saves) acquires the session lock
  itself: an exclusive `.lock` file (`O_CREATE|O_EXCL`, containing the pid)
  created in the session directory and removed on release. Contention fails
  fast with `session locked` rather than waiting.
- `LoadSession` does not lock; it only reads.
- A `Session` value is **not safe for concurrent goroutines** — serialize
  mutations through the exported operations, each of which locks
  internally. Within one process, `RunRound` runs the two side agents
  concurrently but joins their results before any state is written.
- The lock is a single-writer guard, not a distributed lock: one orchestrator
  per session directory, and agents never write session state directly.

## Testing

```sh
go test ./...            # full suite
go test -race ./...      # with the race detector
go vet ./...             # vet (includes the test files)
gofmt -l .               # formatting check
```

Coverage includes: hand-computed scoring (both rubrics, two-evaluator
averaging, tie, half-up rounding at `.005`), packet blindness (round-1 nil
opponent, completed-rounds-only history), the full phase state machine with
its illegal transitions, evidence id sequencing, the ballot evidence cap,
ratification statuses, config/verdict tamper detection via `verify`, session
lock contention, atomic-write round-trips with `.bak` preservation,
concurrent `RunRound` (barrier-based, no timing flakiness), `HTTPProvider`
response shapes and strict decoding, an end-to-end `run-http` run against an
`httptest` endpoint (including that auth secrets never reach `state.json`),
dashboard HTML escaping of agent-supplied `<script>` text, the JSON API,
and cross-cutting schema round-trip compatibility (`tests/compat_test.go`).

## Design principles and limits

- **Blindness by construction.** Packets are built from an allowlisted
  derived view — own prior turns plus the opponent's *published* content from
  completed rounds only. Current-round opponent text, ballots, and
  ratifications are never included, which keeps cross-agent prompt injection
  out of the packet path. Treat all agent text as untrusted data.
- **Same underlying model ≠ independence.** When both debaters (or both
  evaluators) are backed by the same model or provider, the verdict reflects
  one model's judgments viewed twice — not independent agreement. The
  engine records `model_config` (endpoint, model, timestamp) per side so the
  provenance is auditable, but recording it does not create independence.
  Interpret scores accordingly.
- **Review is recorded assessment, not proof.** A moderator's `supports` /
  `contradicts` decision is an opinion with provenance (outcome, source,
  note, timestamp) that gates scoring — it does not establish that a claim
  is true.
- **Determinism and auditability.** Config hashing, exclusive-create dedup,
  append-only ledgers, and a verdict that is always recomputable from stored
  ballots mean `verify` can detect tampering after the fact. Derived values
  are never trusted without a way to re-derive them.
- **No auth on the dashboard server.** `forum serve` is a local debugging
  and review tool. It has no authentication or TLS; do not expose it to
  untrusted networks.
- **Scope limits.** Single-writer sessions (the lock serializes, it does not
  merge concurrent edits), file-based storage only, and no attempt to
  recover a session whose files were edited externally beyond reporting the
  inconsistency through `verify`.
