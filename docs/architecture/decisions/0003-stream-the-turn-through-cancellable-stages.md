# 3. Stream the turn through cancellable stages

Date: 2026-12-15

## Status

Accepted (2026-12-16, user review)

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision `dec-turn-pipeline`.

## Context

The goal `qg-performance` asks for less than 3 s from the confirmed end of the student's turn to
the start of the tutor's audio (`qs-latency-local-turn`), with STT, LLM and TTS running locally.

Learners pause long while speaking, so the end of a turn is confirmed only after a deliberately
long silence (1.8 s in `agentic-office`, adaptive to the learner's proficiency here). Within one turn, a shorter
silence (500 ms in `agentic-office`) already ends a sentence. The existing STT code transcribes
each sentence when it ends, so the transcript of a turn is mostly ready when the turn is confirmed.
The time that remains after confirmation is the LLM until the first sentence, TTS of that sentence
and the start of playback.

An LLM reply of several sentences generated and synthesized in full before playback would probably
miss the 3 s target; this is an estimate, not a measurement.

Alternatives considered:

- **A. Sequential batch.** After the confirmed end: transcribe the whole turn, generate the whole
  reply, synthesize all of it, then play.
- **B. Streaming pipeline.** Sentences are transcribed during the pause. After the confirmed end
  the LLM streams its reply, a splitter hands each finished sentence to TTS, and playback starts
  with the first synthesized sentence while the rest is still being produced.
- **C. B plus speculation.** The LLM already starts on the transcript while the silence is still
  running, and its work is cancelled if the student continues.

## Decision matrix (Pugh)

Three-point scale against the datum B: **+1** better, **0** same, **-1** worse. Weights 1 to 3.

| Criterion | Weight | A Batch | B Streaming (datum) | C Speculative |
|---|:-:|:-:|:-:|:-:|
| C1 Latency after the confirmed end of the turn | 3 | -1 | 0 | +1 |
| C2 Simplicity and quick iteration | 2 | +1 | 0 | -1 |
| C3 Robustness of cancellation and consistency | 2 | +1 | 0 | -1 |
| C4 Reuse of the sentence-level STT of `agentic-office` | 2 | -1 | 0 | 0 |
| C5 Cost and data exposure with remote adapters | 1 | 0 | 0 | -1 |
| **Sum, unweighted** | | **0** | **0** | **-2** |
| **Sum, weighted** | | **-1** | **0** | **-2** |

Reading the matrix:

- B leads weighted, but A is close. A's latency score is an estimate. If a measurement shows that
  A meets the target, A is simpler and wins.
- C buys latency with complexity and with earlier traffic to remote engines. It is not needed
  until a measurement shows that B misses the target.
- The scores are the architect's judgement, not benchmarks.

## Decision

The turn is processed by a **streaming pipeline of cancellable stages** (alternative B):

1. Sentences are transcribed as soon as the voice activity detection ends them.
2. After the confirmed end of the turn, the LLM stage streams its reply.
3. A sentence splitter passes each finished sentence to the TTS stage.
4. Playback starts with the first synthesized sentence.

Speculation (alternative C) is **not built now**, but the stage design keeps it possible.

## Consequences

Positive:

- Most of the STT time is hidden inside the pause that learners need anyway.
- The time to the first tutor audio depends on the first sentence, not on the length of the reply.
- The sentence-level STT code of `agentic-office` fits without change.

Negative:

- Several stages run at the same time. Cancellation (the student speaks again, the session ends)
  must stop all of them; every stage takes a context.
- The first sentence of a reply must be short enough to be produced quickly. This is a constraint
  on the tutor prompt.
- Whether judging the answer and writing the reply are one or two LLM calls changes the latency.
  OPEN: not decided; to be measured.

Rules that keep speculation possible:

1. **A turn has an identity.** Every stage output carries the identity of the turn state it was
   computed from. A later speculative start can discard outputs of an outdated state.
2. **Stages are cancellable and side-effect free until their output is accepted.** Nothing is
   played or stored from a stage before the turn is confirmed.
3. **Every stage emits timing events.** The time from confirmed end to first audio is measured
   per turn and per stage (see `qs-capability-test`).

Revisit this decision if the measured latency of B misses the target (then consider C), or if
A meets it (then consider A for its simplicity).
