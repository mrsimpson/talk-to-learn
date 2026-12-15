# Architecture Decisions

Each significant decision is documented as a Nygard-style record (title, status, context,
decision, consequences) in its own file under [decisions/](decisions/). This chapter lists them
and links to the files.

## Implement in Go

The backend is implemented in Go, reusing the STT pipeline of the author's `agentic-office`
project, because quick iteration counts and Python packaging is unwanted. Rust and Node were
evaluated; Rust is deferred. The record also lists the rules that keep a later move to Rust
manageable: ports with data contracts, a pure domain core, a language-neutral UI protocol, plain
SQL, and prompts as data.

Full record: [decisions/0001-implement-in-go.md](decisions/0001-implement-in-go.md).

```arc42
:::decision
id: dec-go
title: Implement in Go
status: accepted
date: 2026-12-15
addresses: qg-performance, qg-portability, qg-i18n, qg-extensibility, con-no-runtime, risk-native-build
:::
```

## Terminal UI with Bubble Tea First

The first user interface is a terminal UI with Bubble Tea v2, adapted from the TUI of
`agentic-office`; font size is a terminal setting. A browser page and a desktop shell were
compared with a three-point Pugh matrix. The TUI and the browser tie when weighted, and the
author's stated driver, quick iteration, breaks the tie. The UI is a client of a language-neutral
event stream, so a browser client can follow without backend changes.

Full record: [decisions/0002-terminal-ui-with-bubble-tea.md](decisions/0002-terminal-ui-with-bubble-tea.md).

```arc42
:::decision
id: dec-tui
title: Terminal UI with Bubble Tea First
status: accepted
date: 2026-12-15
addresses: qg-portability
:::
```

## Stream the Turn Through Cancellable Stages

Sentences are transcribed during the pause that learners need anyway. After the confirmed end of
the turn, the LLM streams its reply, each finished sentence goes to TTS, and playback starts with
the first one. Speculative LLM start was weighed and is not built now, but the stage design keeps
it possible. A sequential batch pipeline is the closest alternative; its latency is estimated, not
measured.

Full record: [decisions/0003-stream-the-turn-through-cancellable-stages.md](decisions/0003-stream-the-turn-through-cancellable-stages.md).

```arc42
:::decision
id: dec-turn-pipeline
title: Stream the Turn Through Cancellable Stages
status: proposed
date: 2026-12-15
addresses: qg-performance, risk-latency
:::
```

## Engine Ports with Local and Remote Adapters

Speech-to-text, LLM, text-to-speech and word timing are ports with adapters chosen per engine type
and per language. Local engines run in-process with models downloaded on first use. One generic
OpenAI-compatible HTTP adapter serves local servers such as Ollama and, on explicit opt-in, remote
providers; an embedded llama.cpp adapter is a required option for devices where no server can be
installed. A single HTTP gateway for everything and hard-wired engines were rejected.

Full record: [decisions/0004-engine-ports-with-local-and-remote-adapters.md](decisions/0004-engine-ports-with-local-and-remote-adapters.md).

```arc42
:::decision
id: dec-engine-ports
title: Engine Ports with Local and Remote Adapters
status: proposed
date: 2026-12-15
addresses: qg-extensibility, qg-i18n, qg-performance, con-local-first, con-apple-silicon-first, risk-engine-clash, risk-embedded-model, risk-word-timing
:::
```

## Event Stream and User-Scoped Repository

The core talks to a UI only through events and commands, in-process now and over a network later,
and all persistence goes through a repository whose every operation takes the user. These two
seams keep a later split into client and server, and a later change of database, away from the
core. The comparison of library, event stream and server-from-start does not separate the options;
the event stream gives the seam of a server at the cost of a library.

Full record: [decisions/0005-event-stream-and-user-scoped-repository.md](decisions/0005-event-stream-and-user-scoped-repository.md).

```arc42
:::decision
id: dec-core-seams
title: Event Stream and User-Scoped Repository
status: proposed
date: 2026-12-15
addresses: qg-portability, con-single-user-first
:::
```

## Conversation as a Deterministic State Machine with LLM Content

The learner directs the conversation by speaking; there are no fixed lessons. A small pure state
machine owns the modes (listening, replying, correcting, redirecting) and the invariants: the
correction loop ends only by a deterministic comparison with the target, and capability data
changes only from judged evidence. The LLM supplies content and intent in a structured answer. A
fixed lesson machine and a fully LLM-driven flow were compared; the first violates the product
principle, the second cannot guarantee strict correction.

Full record: [decisions/0006-conversation-machine-with-llm-content.md](decisions/0006-conversation-machine-with-llm-content.md).

```arc42
:::decision
id: dec-conversation-machine
title: Conversation as a Deterministic State Machine with LLM Content
status: proposed
date: 2026-12-15
addresses: qg-i18n, qg-extensibility, risk-stt-masks-errors, risk-structured-llm, risk-capability-model, risk-intent
:::
```
