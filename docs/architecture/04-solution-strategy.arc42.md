# Solution Strategy

The solution is a single program with a small core and replaceable engines around it. A turn flows
through a streaming pipeline; everything that varies (engine, language, user interface, storage,
deployment) sits behind a contract. The details live in the building blocks (chapter 5) and the
decision records (chapter 9).

```arc42
:::solution-strategy
id: strategy-architecture
title: Streaming core with replaceable engines and seams
addresses: qg-performance, qg-portability, qg-i18n, qg-extensibility
:::
```

## Quality goals and approaches

| Quality goal | Approach | Decision |
|---|---|---|
| Performance (`qg-performance`) | The turn runs through a streaming pipeline of cancellable stages. Sentences are transcribed during the learner's pause. The LLM streams, and each finished sentence goes to TTS, so playback starts with the first one. Every stage emits timing events. A capability test benchmarks a device. | `dec-turn-pipeline` |
| Portability (`qg-portability`) | One Go program, no language runtime to install. Models and engine libraries are downloaded on first use with pinned checksums. The core talks to the UI through events and commands, and to storage through a user-scoped repository. Contracts are language-neutral data. | `dec-go`, `dec-tui`, `dec-core-seams` |
| Internationalization (`qg-i18n`) | Mother tongue and target language are configuration. Prompts, evaluation rubric, text normalization, user-visible texts and the choice of models and voices are data in language packs and locale files. | `dec-engine-ports` |
| Extensibility (`qg-extensibility`) | Every engine type is a port with local and remote adapters, chosen by configuration per engine type and per language. Local is the default; remote is opt-in. An embedded LLM adapter covers devices where no LLM server can be installed. | `dec-engine-ports` |

## System decomposition

The program has these building blocks (details in chapter 5):

- **Conversation.** A small pure state machine that runs the conversation and holds its invariants
  (`dec-conversation-machine`). The learner directs; there are no fixed lessons.
- **Learner.** A pure capability model: level, error patterns, vocabulary. It constrains the LLM and
  checks its replies.
- **Voice.** The real-time speech flow: microphone, voice detection, endpointing, transcription,
  sentence splitting, synthesis, word timing and playback.
- **Session.** The conductor that executes the conversation's effects through the ports and
  publishes the event stream.
- **Adapters.** Local and remote implementations of the engine, device, storage and UI ports.
- **Model manager.** Downloads and verifies models and engine libraries on first use.
- **Composition root.** The program itself: reads the configuration and wires the parts together.

## Technology and communication approach

- The implementation language is Go (`dec-go`). The first interface is a terminal UI
  (`dec-tui`); a web UI is deferred.
- Inside the program, stages and parts communicate through typed messages. Between the core and
  any UI, only events and commands cross the boundary, with a language-neutral encoding.
- Local engines run in the program's own process: whisper.cpp for STT and Piper for TTS. LLMs are
  embedded or reached through an OpenAI-compatible HTTP endpoint such as Ollama.
- Remote providers are reached only by adapters that the learner has enabled.

## Operational approach

- **Measure every turn.** Stage timings are part of the event stream, so latency is visible in a
  session and in tests.
- **Model downloads are visible and verified.** The only outbound traffic in the default
  configuration is the first-use download of a model or engine library, with a pinned checksum.
- **Fakes for everything external.** Every port has a fake adapter, so tests need no network,
  microphone or real model.
