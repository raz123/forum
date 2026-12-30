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
progress; its session state was never present in this repository and was
not imported. The motion was subsequently run fresh in this repository
with the Go engine (manual mode, four rounds, balanced rubric, independent
agents per round/side, neutral evidence review fetching every cited SEP
source: 16 ledger entries — FOR 4 `supports`, AGAINST 1 `supports`, rest
`inconclusive`; both independent ballots voted FOR). **Result of the
in-repository run: FOR won 71.40 – 61.30, mutual ratification.** This is a
new run, not a continuation or reconstruction of the prior system's
session. Full record: `sessions/debate-05-reason-moral-truths/`.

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

## Debate 07 — Divine predestination and human free will

Go engine, manual mode, three rounds, balanced rubric. Motion: "Divine
predestination is compatible with genuine human free will." Evidence:
FOR 2 `supports` (only cited entries, round 1), AGAINST 0 (all uncited —
evidence score capped at 5 by engine rule); remaining entries
`unreviewed`. Split ballots. **Result: FOR won 64.50 – 62.50, mutual
ratification.** Record: `sessions/debate-07-predestination-freewill/`.

## Debate 08 — Ghadir Khumm and succession

Go engine, manual mode, three rounds, balanced rubric. Motion: "The
events of Ghadir Khumm establish political and religious succession
rather than merely spiritual allegiance." Evidence: 1 `supports` and 1
`inconclusive` cited entry per side, rest `unreviewed`. Split ballots
exactly offsetting. **Result: TIE 70.50 – 70.50; both sides ratified
the tie.** Record: `sessions/debate-08-ghadir-khumm/`.

## Debate 09 — Temporary marriage (mutʿah)

Go engine, manual mode, three rounds, balanced rubric. Motion:
"Temporary marriage (mutʿah) remains permissible under Islamic law."
Evidence: 4 `supports` per side from fetched Qurʾān/hadith sources
(2 `inconclusive` FOR entries); AGAINST cited nothing in round 3. Both
ballots voted FOR. **Result: FOR won 76.00 – 72.50, mutual
ratification.** Record: `sessions/debate-09-mutah/`.

## Debate 10 — Ghadir Khumm rematch (five rounds)

Fresh five-round rematch of debate 08 (which tied 70.50–70.50), Go engine,
manual mode, balanced rubric, fresh agents. Evidence: FOR 8 `supports`,
AGAINST 6 `supports` from fetched hadith/Qurʾān/academic sources (6 uncited
entries `unreviewed`). Both ballots voted AGAINST. **Result: AGAINST won
76.25 – 71.00, mutual ratification.** Record:
`sessions/debate-10-ghadir-khumm-rematch/`.

## Debate 11 — Quran alone sufficient guidance

Go engine, manual mode, three rounds, balanced rubric, P0 quality gates on
(evidence floor, required justifications, neutral evaluator — verdict by
median of three). Motion: "The Quran alone provides sufficient guidance
for establishing Islamic religious obligations." Evidence: FOR 6
`supports` (all cited entries), AGAINST 5 `supports` + 1 `inconclusive`.
All three ballots voted AGAINST. **Result: AGAINST won 82.50 – 80.00,
mutual ratification.** Record: `sessions/debate-11-quran-alone/`.

## Debate 12 — Companions' uprightness presumption

Go engine, manual mode, three rounds, balanced rubric, P0 gates +
neutral evaluator (median-of-three). Motion: "The presumption of moral
uprightness of all the Prophet's companions is unjustified." Evidence:
12/12 `supports` under the review rubric. Ballots split (FOR/AGAINST own
evaluators for their sides; neutral FOR 81–71), medians exactly offset.
**Result: TIE 82.00 – 82.00; both sides ratified the tie.** Record:
`sessions/debate-12-companions-uprightness/`.

## Debate 13 — Tawassul through the deceased

Go engine, manual mode, three rounds, balanced rubric, P0 gates +
neutral evaluator (median-of-three). Motion: "Tawassul through deceased
prophets and righteous individuals is theologically legitimate."
Evidence: 12/12 `supports`. All three ballots voted AGAINST. **Result:
AGAINST won 78.50 – 70.50, mutual ratification.** (Session recovered once
mid-run: review-apply format error froze an empty ledger; session was
discarded and submissions replayed identically into a fresh session with
reviews verified before freezing — round agents were not rerun.) Record:
`sessions/debate-13-tawassul/`.

## Debate 14 — Companions' uprightness presumption, rematch

Go engine, manual mode, three rounds, balanced rubric, P0 gates + E1–E4
(claim-response matrix, red-team reviewer, freeze guard, bulk review
apply), neutral evaluator (median-of-three). Rematch of debate 12 (tied
82–82), fresh agents. Motion: "The presumption of moral uprightness of all
the Prophet's companions is unjustified." Claim responses enforced round
2+: FOR disputed 2 of AGAINST's round-1 claims, AGAINST disputed 1 of
FOR's; round 3 mostly accepted-with-scope-limits. Evidence: 15 'supports',
8 'inconclusive', 0 'contradicts' of 23 (4 disputed claims red-teamed: 3
supports, 1 inconclusive). Ballots: FOR evaluator FOR 79–78, AGAINST
evaluator AGAINST 81.8–78.8, neutral FOR 76.7–73.1 (AGAINST's narrowed
rebuttable transmitter-presumption for a filtered class scored as
conceding FOR's scope attack on blanket uprightness). **Result: FOR won
78.80–78.00, mutual ratification.** Record:
`sessions/debate-14-companions-uprightness-rematch/`.

## Debate 15 — Fadak (first expert-mode match)

Go engine, manual mode, five rounds, balanced rubric, P0 + E1–E4,
neutral evaluator (median-of-three). Expert mode per
`SHIA-SUNNI-TOPICS.md` motion 9: FOR = Twelver Shia expert, AGAINST =
Sunni expert. Motion: "Fatima's claim at Fadak was rightful, and Abu
Bakr's refusal rested on a hadith the Shia reading rejects." Claim
responses heavily used (12 of 21 evidence entries disputed, red-teamed:
7 supports, 5 inconclusive). Evidence: FOR 6 'supports' of 11, AGAINST 8
of 10; 0 'contradicts'. Ballots: FOR evaluator 75.3–72.6 FOR, AGAINST
evaluator 77–68 AGAINST, neutral 78.6–71.5 AGAINST (FOR's lifetime-gift
exercise premise rested on inconclusive WikiShia items and majhul-graded
al-Kafi 4:130:5; AGAINST's maxim/administration claims verbatim-supported).
**Result: AGAINST (Sunni) won 77.00–71.50, mutual ratification.**
Record: `sessions/debate-15-fadak/`.
## Note on the scores

Debates 02–04 scores are reproduced exactly as reported by the prior
Python system. They were produced under that system's rubric and review
process; because no transcripts were preserved in this repository, the
per-criterion breakdowns behind these totals are not available here.
Debates 05–15 were run with the Go engine in this repository; their
full records, including per-criterion ballots, are in `sessions/`.
