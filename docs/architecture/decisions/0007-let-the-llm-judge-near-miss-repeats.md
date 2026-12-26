# 7. Let the LLM judge near-miss repeats

Date: 2026-12-17

## Status

Accepted

Amends [record 6](0006-conversation-machine-with-llm-content.md): the exit of the correction loop is
no longer decided by the comparison alone. Everything else in record 6 stays in force.

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision `dec-llm-judge`.

## Context

In the correction loop the learner repeats a corrected sentence. Record 6 decided that only a
deterministic comparison of the transcript with the target ends the loop. Sessions with a real
learner showed the cost: a repeat that is acceptable but not identical, for example with another
word order, a polite filler or a slip of the speech recognizer, kept the learner in the loop.

A repeat is therefore one of three things: a match, silence, or something in between. Only the last
one needs an understanding of language.

Alternatives considered:

- **A. Comparison only.** Every deviation repeats the target. This is the rule of record 6.
- **B. Comparison first, LLM for the rest.** A match and silence are decided by rule. A near miss
  goes to the LLM, which judges it against the target and writes the short reaction in one call.
- **C. LLM for every repeat.** The comparison is dropped.

## Decision matrix (Pugh)

Three-point scale against the datum B: **+1** better, **0** same, **-1** worse. Weights 1 to 3.

| Criterion | Weight | A Comparison only | B Hybrid (datum) | C LLM only |
|---|:-:|:-:|:-:|:-:|
| C1 Accepts what a human tutor would accept | 3 | -1 | 0 | 0 |
| C2 Reproducible, testable without an LLM | 3 | +1 | 0 | -1 |
| C3 Latency of a repeat (`qg-performance`) | 2 | +1 | 0 | -1 |
| C4 Simplicity | 1 | +1 | 0 | 0 |
| **Sum, unweighted** | | **+2** | **0** | **-2** |
| **Sum, weighted** | | **+3** | **0** | **-5** |

Reading the matrix:

- A wins on the sums and is still rejected. C1 is a knock-out criterion: a loop that a correct
  speaker cannot leave defeats the product, however reproducible it is.
- C pays a call and its uncertainty for cases that a rule decides better.
- The scores are the architect's judgement, not benchmarks.

## Decision

The repeat check is a **hybrid** (alternative B):

1. A normalized match ends the loop by rule. The repeat continues as a fresh turn.
2. Silence repeats the target by rule. It is not worth a call.
3. Anything else is a near miss. The machine enters the mode `judging`, keeps the target and asks for
   a judgement of the repeat against it. The request carries no history and no difficulty.
4. An accepted repeat ends the loop, and the reaction in the same answer continues the conversation.
   A rejected one repeats the **same** target; a target in the judge's answer is ignored.
5. A malformed judgement ends the request cycle without a verdict and without evidence.

## Consequences

Positive:

- The learner leaves the loop with an acceptable repeat, at the cost of one call.
- The machine still owns the modes, the target and every transition. The judge supplies a verdict
  only.

Negative:

- The LLM can end the correction loop. A lenient or wrong judgement lets an error pass
  (`risk-lenient-judge`).
- An accepted near miss is weaker evidence than a match, but both are recorded alike today: each
  marks every word of the target as known. OPEN: whether to weigh them differently.
- An utterance in the mother tongue is treated as an interaction and accepted, so the learner is not
  trapped. It is recorded as a demonstrated target, although the learner did not say the sentence.
  OPEN: such an utterance needs an outcome of its own.

Revisit this decision if sessions show that wrong repeats pass too often.
