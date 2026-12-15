# Quality Requirements

## 10.1 Quality Goals

## Performance (Latency)

A conversation only feels natural if the tutor answers promptly. Every conversational turn runs
through speech-to-text, the LLM and text-to-speech, so this goal drives the streaming and
pipelining structure of the core.

```arc42
:::quality-goal
id: qg-performance
title: Performance (Latency)
priority: high
:::
```

## Portability

The application is packaged and runs on one machine now, and may be split into a client and a
server later. The core must therefore not depend on where the user interface, the storage or an
engine runs, nor on one implementation language.

```arc42
:::quality-goal
id: qg-portability
title: Portability (Packaged Now, Client-Server Later)
priority: high
:::
```

## Internationalization

Mother tongue and target language are configuration, not code. Prompts, evaluation rubric, text normalization, user-visible texts and the choice of
speech models and voices are data that can be added per language.

```arc42
:::quality-goal
id: qg-i18n
title: Internationalization
priority: high
:::
```

## Extensibility (Local and Remote Models)

Speech-to-text, LLM and text-to-speech engines evolve quickly and differ per language. Each can
run locally or remotely, and each can be replaced or added without touching the rest of the system.
Local engines are the default; remote ones are strictly opt-in.

```arc42
:::quality-goal
id: qg-extensibility
title: Extensibility (Local and Remote Models)
priority: medium
:::
```

## 10.2 Quality Scenarios

## Performance — Local Turn

All three engines run locally. The measured time starts when the end of the student's turn is
confirmed, so the deliberately long silence tolerance for learners is reported separately.

```arc42
:::quality-scenario
id: qs-latency-local-turn
title: Local Turn Latency
quality: qg-performance
stimulus: The end of the student's turn is confirmed while STT, LLM and TTS all run locally
response: The tutor's spoken answer starts playing, produced by a streaming pipeline
metric: Less than 3 s from confirmed end of turn to start of tutor audio
:::
```

## Performance — Capability Test

Machines differ widely. A built-in benchmark tells the learner whether the local setup meets the
latency goal before a session starts.

```arc42
:::quality-scenario
id: qs-capability-test
title: Local Capability Test
quality: qg-performance
stimulus: The learner starts the capability test on a new machine
response: The system benchmarks STT, LLM and TTS locally and reports per-stage latency with a recommendation for local or remote engines
metric: The report states per stage the measured latency and whether the 3 s turn target is met
:::
```

## Portability — Packaged Installation

The first release is packaged for one machine. Installing it must not require the learner to set
up a language runtime or a dependency manager. Local speech models are downloaded on first use.
The LLM is either embedded or reached through a local OpenAI-compatible server such as Ollama.

```arc42
:::quality-scenario
id: qs-packaged-install
title: Packaged Installation
quality: qg-portability
stimulus: The learner installs the application on a new Apple Silicon Mac and starts the first session
response: The application starts from the packaged program, downloads the missing local speech models on first use and verifies them, and uses an embedded LLM or the local LLM server that is configured
metric: No programming-language runtime, virtual environment or package manager has to be installed; every downloaded model file matches its pinned checksum
:::
```

## Portability — Client-Server Split

The core publishes an event stream and accepts commands. Today the terminal UI reads and writes it
in-process; a later client would use the same stream over a network.

```arc42
:::quality-scenario
id: qs-client-server-split
title: Split into Client and Server
quality: qg-portability
stimulus: An operator runs the core on one machine and a user interface on another
response: The UI connects to the core over the network and shows the same session
metric: No change in the domain core; only the transport between UI and core and the storage adapter change
:::
```

## Portability — Replace the Storage

Persistence goes through a repository whose every query is scoped to a user. A later server
deployment may need a different database with row-level security.

```arc42
:::quality-scenario
id: qs-replace-storage
title: Replace the Storage Engine
quality: qg-portability
stimulus: The storage moves from SQLite to a server database with row-level security
response: Only the storage adapter and its migrations change, and every query stays scoped to one user
metric: No changes outside the storage adapter; the shared storage contract tests pass on both
:::
```

## Portability — Replace the Implementation Language

The backend starts in Go and may later move to Rust. The ports, the domain core and the UI protocol
must be defined by data contracts so that a single component can be reimplemented in another
language without touching the others (see `dec-go`).

```arc42
:::quality-scenario
id: qs-replace-language
title: Reimplement a Component in Another Language
quality: qg-portability
stimulus: A developer reimplements one component, for example the deterministic validator or an engine adapter, in Rust
response: The new component runs behind the same port, in-process or as a local process, while all other components stay unchanged
metric: The language-neutral test vectors for that port pass unchanged against both implementations
:::
```

## Internationalization — Add a Target Language

A new target language is added as data: a language pack with prompts, evaluation rubric and text
normalization, plus entries for a speech model and a voice. The engines must support the language.

```arc42
:::quality-scenario
id: qs-add-target-language
title: Add a Target Language
quality: qg-i18n
stimulus: A developer adds a new target language for which STT and TTS models exist
response: A language pack and configuration entries are added; a session in the new language works
metric: No change in the core or in the adapters
:::
```

## Internationalization — Add a Mother Tongue

The mother tongue is the language of the instructions, the explanations and the user interface.

```arc42
:::quality-scenario
id: qs-add-mother-tongue
title: Add a Mother Tongue
quality: qg-i18n
stimulus: A developer adds a new mother tongue
response: A locale file for the user-visible texts and a language pack for explanations are added
metric: No change in code; no user-visible string in code
:::
```

## Extensibility — Replace an Engine

Each engine type has a port and one or more adapters, local or remote. Replacing an engine is the
everyday extension case.

```arc42
:::quality-scenario
id: qs-replace-engine
title: Replace an STT, LLM or TTS Engine
quality: qg-extensibility
stimulus: A developer replaces one engine, for example the TTS voice, with another one
response: Only the adapter for that engine and the configuration change
metric: No changes outside the adapter and configuration; the shared adapter contract tests pass
:::
```

## Extensibility — Offline Session

Local engines are the default, so the application must work without any network connection once
the models are present. The download of a model on first use is the only permitted outbound
traffic, and it carries no learner data.

```arc42
:::quality-scenario
id: qs-offline-session
title: Fully Offline Session
quality: qg-extensibility
stimulus: The learner runs a complete session with the default configuration, all models present and no network access
response: All steps of the session work with local engines only
metric: Zero outbound network requests during a session in the default configuration
:::
```

## Extensibility — Remote Provider Opt-In

Remote engines, for example through the OpenAI API or a litellm proxy, are strictly opt-in and
enabled per engine type.

```arc42
:::quality-scenario
id: qs-remote-opt-in
title: Remote Provider Opt-In
quality: qg-extensibility
stimulus: The learner enables a remote provider for one engine type
response: Only data of that engine type is sent to that provider; all other engines stay local
metric: No audio or text leaves the machine for any engine that has not been explicitly enabled
:::
```
