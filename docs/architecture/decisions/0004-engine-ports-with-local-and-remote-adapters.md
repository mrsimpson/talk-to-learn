# 4. Put every engine behind a port with local and remote adapters

Date: 2026-12-15

## Status

Accepted (2026-12-16, user review)

Extended by [record 8](0008-describe-engines-as-provider-profiles.md): remote providers are profiles,
with one adapter per wire protocol instead of one generic HTTP adapter.

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision `dec-engine-ports`.

## Context

The application uses several engines: speech-to-text (STT), an LLM, text-to-speech (TTS) and a way
to find word timings in audio. They differ per language (`qg-i18n`), evolve quickly
(`qg-extensibility`), run locally by default and remotely only on explicit opt-in. Local models
are downloaded on first use. A local LLM is either embedded or reached through a local server such
as Ollama.

Facts that shape the choice:

- Engines support different languages: a voice engine may lack a language that another has. The best engine differs per language.
- Local STT (whisper.cpp with Metal) and Piper run in-process. Streaming audio and word timings
  need data that a plain text API does not carry.
- Ollama, LM Studio, the OpenAI API and a litellm proxy all offer OpenAI-compatible HTTP
  endpoints. OpenAI also offers transcription and speech endpoints.
- The architecture test of the repository requires every port to be an interface with its own
  package (design document).

Alternatives considered:

- **A. One port per engine type, several adapters per port.** Configuration chooses the adapter
  per engine type and per language. In-process adapters for local engines; one generic
  OpenAI-compatible HTTP adapter for local servers and remote providers.
- **B. One generic OpenAI-compatible HTTP gateway for everything.** Local engines would run as
  separate server processes (whisper server, Piper server, Ollama), remote ones through OpenAI or
  litellm.
- **C. No ports.** Wire the local engines directly (YAGNI); introduce ports when a second engine
  is needed.

## Decision matrix (Pugh)

Three-point scale against the datum A: **+1** better, **0** same, **-1** worse. Weights 1 to 3.

| Criterion | Weight | A Ports and adapters (datum) | B HTTP gateway only | C No ports |
|---|:-:|:-:|:-:|:-:|
| C1 Installation without extra server processes (`qs-packaged-install`) | 3 | 0 | -1 | 0 |
| C2 Turn latency (`qg-performance`) | 3 | 0 | -1 | 0 |
| C3 Replace or add an engine (`qs-replace-engine`) | 2 | 0 | 0 | -1 |
| C4 Language-specific engine choice (`qg-i18n`) | 2 | 0 | 0 | -1 |
| C5 Testability with fakes and contract tests | 2 | 0 | 0 | -1 |
| C6 Access to audio data (streams, word timings) | 2 | 0 | -1 | 0 |
| C7 Simplicity and quick iteration | 2 | 0 | +1 | +1 |
| **Sum, unweighted** | | **0** | **-2** | **-2** |
| **Sum, weighted** | | **0** | **-6** | **-4** |

Reading the matrix:

- B is simplest but needs several server processes for a local installation and carries audio
  through HTTP. It conflicts with the packaged-install and latency goals.
- C is simplest to start with, but it makes engine replacement, per-language choice and test fakes
  expensive later. The architecture test and the contract tests need ports anyway.
- The HTTP adapter of A is the right tool for LLMs and for remote providers. It is one adapter,
  not the architecture.
- The scores are the architect's judgement, not benchmarks.

## Decision

Every engine type is a **port** with one or more **adapters** (alternative A):

- **Ports:** speech-to-text, LLM, text-to-speech and word timing. The exact set is fixed in
  chapter 5.
- **Local adapters:** whisper.cpp for STT and Piper for TTS, in-process. Models come from the
  model manager (download on first use, pinned checksum).
- **LLM adapters:** one generic adapter for OpenAI-compatible HTTP endpoints. It serves a local
  server such as Ollama or LM Studio and, by configuration, OpenAI or a litellm proxy. An
  **embedded LLM adapter** (llama.cpp in the application process) is a required option, because
  Ollama cannot be installed on every device. The embedded engine and the model are downloaded on
  first use like the speech models.
- **Configuration:** the adapter is chosen per engine type and per language. A remote adapter is
  active only when the configuration names it explicitly.

## Consequences

Positive:

- Engines are replaced or added with an adapter and configuration (`qs-replace-engine`).
- A new language needs entries for its models and voices, not code (`qs-add-target-language`).
- Every port has a fake adapter and one contract test suite that all adapters pass.

Negative:

- A port contract has to be right for streaming data (audio frames, partial text, word timings)
  without leaking engine types. Getting it wrong is expensive; the first contracts are validated
  by spikes.
- A local LLM through a server needs that server installed and running, which is not possible on
  every device. The embedded LLM adapter covers those devices, but it adds risks: it must coexist
  with whisper.cpp in one program (both contain the ggml library, and two statically linked
  copies can clash), it needs a quantized model that fits the memory and the latency target of the
  device, and its acceleration differs per platform (Metal, CUDA, Vulkan). The capability test
  reports what a device can run.
- Remote adapters send learner data to a third party. Opt-in must be explicit per engine type
  (`qs-remote-opt-in`).

Revisit this decision if one engine type never gets a second adapter, or if the embedded LLM
becomes the default.
