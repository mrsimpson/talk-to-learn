# 1. Implement talk-to-learn in Go

Date: 2026-12-15

## Status

Accepted

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision `dec-go`.

## Context

talk-to-learn is a local-first voice application. Every conversational turn runs through voice
activity detection, speech-to-text (STT), an LLM and text-to-speech (TTS), and the whole turn
should take less than 3 s (`qg-performance`). The engines that matter (whisper.cpp, Piper and
other ONNX models, llama.cpp or Ollama) are native libraries, so the choice of language decides
how we bind to them, how we build and ship, and how fast we can iterate.

Decision drivers:

- **Quick iteration.** Thresholds, silence timeouts, prompts and the verification logic need many
  small experiments by ear.
- **Working code to start from.** The author's Go project `agentic-office` already contains a
  local STT pipeline: whisper.cpp linked statically through cgo with Metal, Silero VAD with an
  end-of-sentence rule, a model catalogue, audio sources, a fake STT for tests and WAV-driven
  end-to-end tests.
- **No Python packaging and dependency management.** The author dislikes it. In `agentic-office`
  Python survives only in the TTS helper scripts (`uvx piper-tts`), which we replace.
- **Cancellation and concurrency.** Speculative processing during pauses, barge-in and cutting
  off speech map directly onto goroutines and `context.Context`.
- **A possible later move to Rust.** We might switch for pure-Rust engines or a Tauri shell, so
  the architecture has to keep that move manageable.

Alternatives considered:

- **Python (uv, lockfile).** Best ML ecosystem and mlx-whisper, but packaging and dependency
  management are the pain we want to avoid. Rejected.
- **TypeScript on Node with sherpa-onnx.** One language for backend and browser UI, prebuilt
  native packages. No existing code to reuse; the speed of STT and TTS is unmeasured.
  Rejected for the first version.
- **Rust.** Good engine crates (`whisper-rs`, `llama-cpp-2`, `ort`, `sherpa-rs`), strong
  modelling of state machines, a path to Tauri. Slower compile and iteration cycle, would
  require rewriting the existing STT pipeline, and `ort` is still a release candidate.
  Deferred, not rejected.

## Decision matrix (Pugh)

A Pugh matrix on a three-point scale compares the alternatives against a datum. The datum is Go:
each cell says whether an alternative is better (**+1**), the same (**0**) or worse (**-1**) than
Go for that criterion. The weight (1 to 3) expresses the importance of the criterion. The author
named quick iteration, reuse of the existing code and avoiding Python packaging as the decisive
drivers, so these have weight 3.

| Criterion | Weight | Go (datum) | Python (uv) | Node / TypeScript | Rust |
|---|:-:|:-:|:-:|:-:|:-:|
| C1 Quick iteration (build, test and tuning cycle) | 3 | 0 | 0 | 0 | -1 |
| C2 Reuse of the existing STT and VAD code | 3 | 0 | -1 | -1 | -1 |
| C3 No Python-style packaging and dependency pain | 3 | 0 | -1 | 0 | 0 |
| C4 In-process access to native engines (whisper.cpp, ONNX, llama.cpp) | 2 | 0 | +1 | -1 | 0 |
| C5 Concurrency and cancellation for the streaming turn pipeline | 2 | 0 | -1 | 0 | 0 |
| C6 Single-binary distribution | 1 | 0 | -1 | -1 | 0 |
| C7 Breadth of the ML ecosystem for future engines | 1 | 0 | +1 | -1 | +1 |
| C8 Modelling of the turn state machine (type safety) | 1 | 0 | -1 | +1 | +1 |
| C9 Sharing code with the browser UI | 1 | 0 | 0 | +1 | 0 |
| **Sum, unweighted** | | **0** | **-3** | **-2** | **0** |
| **Sum, weighted** | | **0** | **-7** | **-5** | **-4** |

Reading the matrix:

- Unweighted, Rust ties with Go. Its advantages (ML ecosystem, type safety for the state machine)
  offset its slower iteration and the lost reuse. This is why Rust is deferred, not rejected.
- Weighted by the stated drivers, Go leads clearly. If C1 and C2 were weighted 0, for example
  once the STT code is rewritten anyway and the design has settled, Rust would lead by +2.
  That is the trigger to revisit this decision.
- Python's gains (C4, C7) do not outweigh its packaging pain (C3), the lost reuse (C2) and the
  weaker cancellation model (C5).
- Node's gains (C8, C9) do not outweigh weaker engine access (C4, C7) and the lost reuse (C2).

The scores are the architect's judgement, based on the code of `agentic-office` and the crate and
package registries as of 2026-12-15. They are not benchmarks. In particular, C4 for Node and
the speed of STT and TTS with sherpa-onnx are unmeasured.

## Decision

We implement the backend in **Go**. It is one binary that hosts the voice pipeline, the tutor
logic, the persistence and the local web endpoint for the UI. Native engines are linked through
cgo or reached over local HTTP (LLM). No Python at runtime.

The STT and VAD code of `agentic-office` is the starting point. How it is brought over (copy or
shared module) is decided separately.

## Consequences

Positive:

- The STT and VAD pipeline exists and works; the first end-to-end turn is reachable quickly.
- Fast compile and test cycles.
- Simple concurrency and cancellation for the streaming turn pipeline.
- One binary, no interpreter or virtual environment to install.

Negative:

- cgo and a pinned, locally built whisper.cpp remain part of the build, as in `agentic-office`.
- Go models state machines and sum types less strictly than Rust; the turn state machine needs
  disciplined tests.
- The pure-ML ecosystem is smaller than Rust's or Python's. New engines may need our own
  bindings or a local process boundary.

## Keeping the move to Rust manageable

To keep a later move to Rust (all at once or component by component) cheap, the architecture
follows these rules from the start:

1. **Ports with data contracts.** STT, VAD, LLM, TTS, word timing and storage are ports defined
   by their data (PCM frames, text, word timings, JSON messages), not by Go types alone. An
   adapter can run in-process or behind a process boundary (stdio or local HTTP). A single
   component can then be replaced in Rust while the rest stays in Go.
2. **A pure domain core.** Conversation logic, validator, learner model and the turn state
   machine contain no I/O, no cgo and no engine types. They are specified by language-neutral
   test vectors (JSON fixtures and WAV files) that a Rust implementation can run unchanged.
3. **A language-neutral UI protocol.** The browser and the backend talk over a documented
   WebSocket event protocol with JSON messages. No Go-specific encodings.
4. **Plain SQL.** The SQLite schema and migrations are SQL files, owned by no language.
5. **Prompts and rubrics are data.** The prompts and the evaluation rubric live in files, not in
   Go code.
6. **No Go-only features across boundaries.** No channels, `gob`, or reflection-driven
   frameworks in any contract.

Revisit this decision if cgo builds become the main source of friction, if we want a Tauri
desktop app or pure-Rust engines, or if the latency target proves unreachable with the Go
orchestration.
