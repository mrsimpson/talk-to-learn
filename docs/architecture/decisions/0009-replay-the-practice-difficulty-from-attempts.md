# 9. Replay the practice difficulty from the learner's attempts

Date: 2026-12-26

## Status

Proposed

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision `dec-practice-difficulty`.

## Context

The tutor practises at a level and a cap on the words of a sentence. Both are configuration, so they
never move. The program should move them as the learner improves or struggles.

Three things make a plain success rate wrong:

- The program shows the sentence to say. A correct answer can be reading aloud.
- Not every utterance is practice. A question in the mother tongue is answered and accepted.
- The verdict comes from a language model that judges a transcript. Both can be wrong, and nobody has
  measured how often.

Two things must hold, as in record 6: the difficulty changes only from judged evidence, and the same
evidence gives the same result.

"Practice difficulty" is how hard the tutor makes the practice. It is not a certified CEFR level.

Alternatives considered:

- **A. Keep the configured difficulty.** The learner changes it by hand.
- **B. The LLM rates the learner's level.**
- **C. Move after a number of correct answers in a row.**
- **D. A success rate with decay on a ladder of fixed steps.**
- **E. A fitted model of mastery**, for example Bayesian knowledge tracing.

## Decision matrix (Pugh)

Three-point scale against the datum D: **+1** better, **0** same, **-1** worse. Weights 1 to 3.

| Criterion | Weight | A Configured | B LLM rates | C In a row | D Decayed rate (datum) | E Fitted model |
|---|:-:|:-:|:-:|:-:|:-:|:-:|
| C1 Adapts to the learner | 3 | -1 | 0 | 0 | 0 | 0 |
| C2 Reproducible, testable without an LLM | 3 | 0 | -1 | 0 | 0 | 0 |
| C3 Tolerates a wrong verdict | 2 | +1 | -1 | -1 | 0 | +1 |
| C4 Needs no data to fit | 2 | 0 | 0 | 0 | 0 | -1 |
| C5 Simplicity | 1 | +1 | +1 | +1 | 0 | -1 |
| **Sum, unweighted** | | **+1** | **-1** | **0** | **0** | **-1** |
| **Sum, weighted** | | **0** | **-4** | **-1** | **0** | **-1** |

Reading the matrix:

- A ties with D and is still rejected. C1 is a knock-out criterion: adapting is the purpose.
- The scores are the architect's judgement, not benchmarks.

## Decision

The difficulty is **replayed from a log of attempts** (alternative D). The learner model does this
with pure functions.

- **Attempt.** One record per first attempt at a practice sentence: the run, the outcome, whether the
  sentence was shown or cued (said without seeing it), the error category and the step practised. An
  attempt with a missing or unknown outcome is not scored. Neither is an error that the judge puts
  down to the transcription. An attempt stays cued when the cue named a word the learner had not met.
- **Ladder.** 18 steps, three word caps for each of the six levels. A learner without a stored level
  starts at A1 with six words.
- **Rate.** Only cued attempts count. Older attempts weigh less.
- **Moves.** The rate is evaluated at the end of a run, once enough attempts have gathered. One step
  up or down needs two evaluations in a row.
- **Configuration wins.** A configured level or cap pins the difficulty. A pinned record in the log,
  or another step than the replayed one, starts the counting again.
- **Error categories** choose what to practise. They never move the difficulty.
- **Visible.** The learner is told the plain counts on the current step, or that the step is fixed, and
  once that a run starts on another step.

The numbers are judgement, not research. They are in one place in the code: the decay and the
thresholds in `app/learner/progress.go`, the ladder in `app/learner/ladder.go`.

## Consequences

Positive:

- The rule is tested with data, without an LLM, and a change of a number replays the old log.
- A short run is not lost: its attempts carry over to the next evaluation.

Negative:

- A judge that is often wrong can keep a learner from moving. No smoothing repairs that.
- A learner who never says a sentence without seeing it never moves.
- A word cap suits only languages that separate their words.

Revisit this decision if real sessions show moves that the learner or a teacher would not make.
