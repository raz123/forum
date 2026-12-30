# History

This repository holds the Go implementation of the forum debate engine. The
entries below record the debates that ran on the earlier Python prototype
system, which predates this repository. That system's source code is not
part of this repository, and no transcript files from it were carried over —
the summaries here are the outcomes as reported by the prior system, kept so
the project's history is not lost during the migration. The scores are the
final weighted scores that system reported; no attempt has been made to
recompute, correct, or embellish them.

## Debate 02 — Modular monolith vs microservices

The motion asked whether a system should be built as a modular monolith
rather than as microservices. The FOR side prevailed with a reported final
score of **82 – 77**.

## Debate 03 — Prohibit Friday deploys

The motion asked whether deploying to production on Fridays should be
prohibited. The AGAINST side prevailed with a reported final score of
**82.5 – 76**.

## Debate 04 — Full QA automation is achievable

The motion asked whether full automation of quality assurance is achievable.
The FOR side prevailed with a reported final score of **82.5 – 77.5**.

## Debate 05 — Moral truths are established by reason alone, without divine revelation

At the time of handoff from the prior system this debate was still in
progress. Its session state was not present in this repository and has not
been recreated, so no ballots, verdict, or score exists for it here. The
motion is recorded for continuity only.

## Debate 06 — AI assistants made human code review obsolete (first Go-run debate)

Run in this repository with the Go engine, manual mode, three rounds,
balanced rubric. Motion: "AI coding assistants have made human code review
obsolete for production software." Two independent agents per side/round
(separate contexts, blind packets — same underlying model family, so not
fully model-independent), a neutral evidence reviewer who fetched every
cited source (12 ledger entries, all 12 assessed `supports`), independent
ballots from both sides (both voted AGAINST), and ratification by both
sides. **Result: AGAINST won 76.75 – 68.50, mutual ratification.**
Full record: `sessions/debate-06-ai-code-review/` (state, config, inbox,
evidence ledger, dashboard.html, transcript.md).

## Note on the scores

All scores in this document are reproduced exactly as reported by the prior
Python system. They were produced under that system's rubric and review
process; because no transcripts were preserved in this repository, the
per-criterion breakdowns behind these totals are not available here.
