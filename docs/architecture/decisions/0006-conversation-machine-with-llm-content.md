# 6. Let the LLM converse inside a deterministic state machine

Date: 2026-12-15

## Status

Accepted (2026-12-16, user review)

Amended by [record 7](0007-let-the-llm-judge-near-miss-repeats.md): an exact repeat still ends the
correction loop by comparison, a near miss is judged by the LLM.

Amended (2026-12-28): the LLM reports no separate intent, and the machine has no mode for redirecting.
The LLM answers a wish of the learner with the new situation, and the history of the conversation keeps
it. Where this record speaks of the intent, it no longer applies.

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision `dec-conversation-machine`.

## Context

The application is not a classical tutoring course with fixed lessons. The learner directs where
the conversation goes, by speaking naturally, and the application adapts to the learner's
capabilities together with the LLM, so that the experience matches the learner (proficiency
level, vocabulary, grammar, difficulty of the tutor's replies). The learner redirects only by speaking.
A few keys in the terminal UI manage the correction loop and the program.

Two things must hold whatever the LLM says:

- The correction loop ends only when the learner's repetition matches the corrected target
  sentence. The LLM must not end it.
- The learner's capability data changes only from judged evidence, so that it is reproducible.

Alternatives considered:

- **A. A fixed lesson state machine.** Lessons, phases and a curriculum decide what is said next.
  Rejected by the product: the learner directs.
- **B. A deterministic state machine with the LLM for content and intent.** The LLM writes the
  tutor's replies and reports, as structured output, a verdict, a corrected target sentence and the
  learner's intent (continue, change the topic, ask for an explanation, stop). A small pure state
  machine owns the modes (listening, replying, correcting, redirecting) and the invariants. A pure
  capability model of the learner constrains the LLM and checks its replies.
- **C. A fully LLM-driven flow.** The LLM decides everything, including when a correction is done,
  perhaps through tool calls as in the agent runner of `agentic-office`.

## Decision matrix (Pugh)

Three-point scale against the datum B: **+1** better, **0** same, **-1** worse. Weights 1 to 3.

| Criterion | Weight | A Fixed lessons | B Machine plus LLM (datum) | C LLM-driven |
|---|:-:|:-:|:-:|:-:|
| C1 Fit with the learner-directed product | 3 | -1 | 0 | 0 |
| C2 Strict, reproducible correction loop (feature `F4` in the plan) | 3 | 0 | 0 | -1 |
| C3 Testability without an LLM | 2 | +1 | 0 | -1 |
| C4 Adapting to the learner's capabilities | 2 | -1 | 0 | 0 |
| C5 Effort and quick iteration | 2 | -1 | 0 | +1 |
| C6 Logic stays portable (no logic hidden in prompts) | 1 | 0 | 0 | -1 |
| **Sum, unweighted** | | **-2** | **0** | **-2** |
| **Sum, weighted** | | **-5** | **0** | **-4** |

Reading the matrix:

- B leads on both sums. A fails the product principle. C is cheapest to build but cannot
  guarantee the strict correction loop and cannot be tested without an LLM.
- C5 favors C only on effort. The deterministic part of B is small, because the LLM supplies
  content and intent.
- The scores are the architect's judgement, not benchmarks.

## Decision

The conversation is run by a **small pure state machine** with the **LLM supplying content and
intent** (alternative B), supported by a **pure capability model** of the learner:

- The state machine is a function from state and input to a new state and a list of effects. It
  does no I/O. A separate conductor executes the effects and feeds the results back as inputs.
- The LLM answers in a structured form: verdict, corrected target sentence, intent and the reply
  text. The machine acts on the intent; the learner redirects only by speaking.
- The correction loop is a mode of the machine. Its exit is decided by a deterministic comparison
  of the transcript with the target, never by the LLM.
- The capability model turns judged evidence into the learner's level, error patterns and known
  vocabulary, and produces constraints for the LLM and a difficulty target.
- An adaptation loop checks every reply against the difficulty target before it is spoken and asks
  for at most one regeneration.

## Consequences

Positive:

- The deterministic part is testable with scripted inputs and a fake LLM. Test vectors are plain
  data that any later implementation can reuse (`qs-replace-language`).
- The learner can go anywhere; the structure only guards correctness and adapts difficulty.
- Replacing the LLM, or the prompts per language, does not touch the invariants.

Negative:

- The LLM's structured answer is a contract that can break. A malformed answer needs a defined
  fallback (speak the reply, no verdict, no capability update).
- The adaptation loop can cost latency through a regeneration. This interacts with `dec-turn-pipeline`:
  the check must run on the first sentence before it is spoken. OPEN: whether verdict and reply
  are one or two LLM calls, and how a structured verdict is streamed together with the reply
  text. To be settled in a spike.
- Intent detection from natural speech can be wrong. A wrong detection must be cheap to undo, for
  example by the learner saying so.

Revisit this decision if the LLM's intent detection proves unreliable (then consider more
explicit commands), or if the state machine grows into a lesson plan.
