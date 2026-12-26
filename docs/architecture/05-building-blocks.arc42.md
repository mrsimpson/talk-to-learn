# Building Blocks

The program is one Go program with a pure core, a real-time speech part, a conductor and engines
around it. The packages below the path of a building block belong to it. The architecture test
checks that every package belongs to exactly one building block and that imports follow the
declared `requires`.

Packages are named semantically, by what they are: a concept owns one package (`learner`,
`conversation`, `voice`, `whisper`, `sqlite`), and there are no `api`, `adapter` or `common`
packages. An interface is a file inside the package of its provider that defines its contract. A
pure concept — the learner model and the conversation machine — has an interface whose path is the
package itself: the exported API is the contract, and there is no contract package beside it. Each
module owns its own data types, so that no shared package couples the modules.

The root block, documented here at the top level. Its own code is the composition root: it reads the configuration, picks the
engines per engine type and per language, and wires everything together. It is the only place that
imports both a contract and its engines.

```arc42
:::building-block
id: bb-app
title: Program and Composition Root
technology: Go
implements: concept-event-stream, concept-language-packs
path: app
:::
```

## Terminal Interface of the Program

What the learner sees and which keys they press. The program is a black box for the learner; the
terminal UI realizes this interface.

```arc42
:::interface
id: if-terminal
title: Terminal Interface
provider: bb-app
protocol: Terminal, keyboard
path: app/tui/keys.go
x-realized-by: bb-tui
:::
```

## Overview

The white box of the program. Subgraphs nest the children inside their parent: the TTS and the LLM
factories hold their adapters, and the composition root imports only the factories. An arrow points
from the consumer of an interface to its provider. The plain arrows are requires between blocks: the
pure core depends on the pure core, and the session conducts the three. The ports are provided by the
voice and the session, which consume them; the engines implement them and point to them.

```arc42
:::diagram
id: bb-app-whitebox
view: building-block
notation: mermaid
roots: bb-app
aliases: bb_app=bb-app, bb_learner=bb-learner, bb_conversation=bb-conversation, bb_voice=bb-voice, bb_session=bb-session, bb_models=bb-models, bb_mic=bb-mic, bb_vad_silero=bb-vad-silero, bb_stt_whispercpp=bb-stt-whispercpp, bb_tts=bb-tts, bb_tts_piper=bb-tts-piper, bb_tts_remote=bb-tts-remote, bb_timing_whisper=bb-timing-whisper, bb_playback_mac=bb-playback-mac, bb_llm_tutor=bb-llm-tutor, bb_llm_tutor_shared=bb-llm-tutor-shared, bb_llm_openai=bb-llm-openai, bb_llm_anthropic=bb-llm-anthropic, bb_llm_embedded=bb-llm-embedded, bb_store_sqlite=bb-store-sqlite, bb_tui=bb-tui
:::
```

```mermaid
flowchart LR
    subgraph bb_app [Program]
        bb_learner[Learner]
        bb_conversation[Conversation]
        bb_voice[Voice]
        bb_session[Session]
        bb_models[Model manager]
        bb_mic[Microphone]
        bb_vad_silero[Voice activity]
        bb_stt_whispercpp[Speech-to-text]
        subgraph bb_tts [TTS factory]
            bb_tts_piper[Text-to-speech]
            bb_tts_remote[Remote TTS]
        end
        bb_timing_whisper[Word timing]
        bb_playback_mac[Playback]
        subgraph bb_llm_tutor [LLM tutor factory]
            bb_llm_tutor_shared[LLM shared protocol]
            bb_llm_openai[LLM OpenAI-compatible]
            bb_llm_anthropic[LLM Anthropic]
        end
        bb_llm_embedded[LLM embedded]
        bb_store_sqlite[Store]
        bb_tui[Terminal UI]
    end
    bb_conversation -->|if-learner| bb_learner
    bb_session -->|if-conversation| bb_conversation
    bb_session -->|if-learner| bb_learner
    bb_session -->|if-voice| bb_voice
    bb_mic -->|if-audio-in| bb_voice
    bb_vad_silero -->|if-vad| bb_voice
    bb_stt_whispercpp -->|if-stt| bb_voice
    bb_tts -->|if-tts| bb_voice
    bb_tts -->|if-models| bb_models
    bb_tts_piper -->|if-tts| bb_voice
    bb_tts_remote -->|if-tts| bb_voice
    bb_timing_whisper -->|if-timing| bb_voice
    bb_playback_mac -->|if-playback| bb_voice
    bb_llm_tutor -->|if-llm| bb_session
    bb_llm_tutor_shared -->|if-llm| bb_session
    bb_llm_openai -->|if-llm| bb_session
    bb_llm_anthropic -->|if-llm| bb_session
    bb_llm_openai -->|shared protocol| bb_llm_tutor_shared
    bb_llm_anthropic -->|shared protocol| bb_llm_tutor_shared
    bb_llm_embedded -->|if-llm| bb_session
    bb_store_sqlite -->|if-store| bb_session
    bb_tui -->|if-ui| bb_session
    bb_vad_silero -->|if-models| bb_models
    bb_stt_whispercpp -->|if-models| bb_models
    bb_tts_piper -->|if-models| bb_models
    bb_timing_whisper -->|if-models| bb_models
    bb_llm_embedded -->|if-models| bb_models
```

## Learner

The pure model of what the learner can do: proficiency per skill, recurring error patterns and known
vocabulary. It turns judged evidence into updated capabilities and derives the constraints and the
difficulty target for the LLM. It also owns the rule that moves the practice difficulty
(`dec-practice-difficulty`): it replays a log of attempts on a ladder of levels and sentence caps,
and names the error category to practise. It supplies the plain counts that explain the current step
and says whether a run starts on another step. A configured difficulty takes precedence over the replay.
It also judges from the known vocabulary whether a sentence can be asked for from memory, and names its unknown words.
It does no I/O and reads no clock.

The package `app/learner` is itself the contract: its exported data types (`Profile`, `Evidence`,
`Constraints`, `Attempt`, `Rung`, `Progress`) and functions (`NewProfile`, `Apply`, `Derive`,
`Replay`, `Practise`, `Focus`, `Ladder`, `NearestRung`,
`Words`, `Recallable`, `Unknown`, `StepChanged`) are the interface other blocks use.
The block is pure and has one implementation forever, so the interface has no contract package
beside the block; its path is the path of the block.

```arc42
:::building-block
id: bb-learner
title: Learner Capability Model
parent: bb-app
technology: Go (pure)
implements: concept-adaptation-loop
path: app/learner
:::
```

### Learner Model Interface

The data types of the capability model and the functions that update it and derive constraints.

```arc42
:::interface
id: if-learner
title: Learner Model Interface
provider: bb-learner
protocol: In-process Go API
path: app/learner
:::
```

## Conversation

The small pure state machine of the conversation. It takes an input (a transcribed sentence, the
LLM's structured answer, a command, a timer) and returns a new state and a list of effects. Its
behavior is a set of modes. It owns the invariants: it alone decides which sentence the learner must
repeat and what follows from a verdict, and capability data changes only from judged evidence. It
also decides what counts as an attempt at a practice sentence and whether the sentence was in view:
it asks for a sentence by its meaning alone when it is told the learner can recall it, keeps it hidden
until the learner has tried or asked for it, and then reveals it. A
repeat that matches is accepted by rule; for a near miss it asks the LLM for a verdict
(`dec-llm-judge`). It does no I/O and has no
concurrency.

Like the learner, the package `app/conversation` is itself the contract: states, inputs and effects
are plain data (`State`, `Mode`, `Input`, `Effect`, `New`) and the step function `Step` is exported
from it. The interface's path is the path of the block.

```arc42
:::building-block
id: bb-conversation
title: Conversation State Machine
parent: bb-app
technology: Go (pure)
requires: if-learner
implements: concept-conversation-machine, concept-adaptation-loop
path: app/conversation
:::
```

### Conversation Interface

States, inputs and effects as plain data, and the step function.

```arc42
:::interface
id: if-conversation
title: Conversation Interface
provider: bb-conversation
protocol: In-process Go API
path: app/conversation
:::
```

## Voice

The real-time speech flow. Inbound: audio frames, speech probability, endpointing rules (sentence
end, turn end, adaptive timeout), transcription of each sentence. Outbound: splitting of the reply
into sentences, synthesis, word timings and playback. It cancels work when the learner speaks
again, and it emits a timing event for every stage. It knows nothing about pedagogy.

The voice provides its contracts as files inside its package: the speak commands of the block
(`if-voice` — the voice is the OUTPUT side; its turn-end events reach the conductor through the
merged input source, `if-input`, which a production adapter feeds from the voice engine) and the
six engine ports it consumes.

```arc42
:::building-block
id: bb-voice
title: Voice
parent: bb-app
technology: Go
implements: concept-turn-pipeline
path: app/voice
:::
```

### Voice Interface

Speak commands to the voice, as typed messages. The voice is the output side of the program: the
turn-end events it produces reach the conductor through the merged input source (`if-input`), which
a production adapter feeds from the voice engine.

```arc42
:::interface
id: if-voice
title: Voice Interface
provider: bb-voice
protocol: In-process Go API, typed messages
path: app/voice/voice.go
:::
```

### Audio Input Port

A source of 20 ms frames of 16 kHz mono audio: a microphone, a WAV file in tests, later a network
stream.

```arc42
:::interface
id: if-audio-in
title: Audio Input Port
provider: bb-voice
protocol: In-process Go API
path: app/voice/audioin.go
:::
```

### Voice Activity Port

The speech probability of one window of audio.

```arc42
:::interface
id: if-vad
title: Voice Activity Port
provider: bb-voice
protocol: In-process Go API
path: app/voice/vad.go
:::
```

### Speech-to-Text Port

Transcribes one sentence of audio into words with timestamps and confidence.

```arc42
:::interface
id: if-stt
title: Speech-to-Text Port
provider: bb-voice
protocol: In-process Go API
path: app/voice/stt.go
:::
```

### Text-to-Speech Port

Synthesizes one sentence into audio chunks, optionally with word timings.

```arc42
:::interface
id: if-tts
title: Text-to-Speech Port
provider: bb-voice
protocol: In-process Go API
path: app/voice/tts.go
:::
```

### Word Timing Port

Finds word timings for given audio and text when the TTS engine delivers none.

```arc42
:::interface
id: if-timing
title: Word Timing Port
provider: bb-voice
protocol: In-process Go API
path: app/voice/timing.go
:::
```

### Playback Port

Plays audio and reports the playback position, which drives the highlighting.

```arc42
:::interface
id: if-playback
title: Playback Port
provider: bb-voice
protocol: In-process Go API
path: app/voice/playback.go
:::
```

## Session

The conductor. It runs the effects that the conversation asks for through the voice, the LLM and the
store, maps results back to inputs of the conversation, and publishes the event stream to the user
interface. When it loads the profile, it chooses the difficulty of the run from the stored profile,
the configuration and the attempt log, and keeps it for the whole run. For each next sentence it asks
the learner model whether the learner can recall it and passes the answer to the conversation. No
event carries a hidden sentence, only its unknown words. The focus is chosen with the difficulty and
goes with every scenario request of the run; the counts that explain the step follow each attempt in the
difficulty event. It executes the streaming of the reply and the adaptation loop. All timing is measured
here and in the voice.

It requires the conversation and the learner through their interfaces, which are the packages
themselves, and the voice through its interface. It provides the contracts its clients and engines
use: the event stream (`if-ui`), the merged input source (`if-input`), the LLM port (`if-llm`) and
the repository port (`if-store`).

```arc42
:::building-block
id: bb-session
title: Session
parent: bb-app
technology: Go
requires: if-conversation, if-learner, if-voice
implements: concept-event-stream, concept-turn-pipeline, concept-adaptation-loop
path: app/session
:::
```

### Merged Input Source

The conductor reads everything that enters it as tagged plain data from one stream: voice turn-ends
and learner commands. In production an adapter merges the voice engine's events and the command
queue of the user interface into this stream; the merge of goroutines happens inside the adapter, so
channels never appear in the contract. The drain method is provisional: it exists for the
synchronous M2 conductor and is retired with the M3 pump.

```arc42
:::interface
id: if-input
title: Merged Input Source
provider: bb-session
protocol: In-process Go API, typed messages
path: app/session/input.go
:::
```

### UI Interface

Events from the session (state, transcripts, highlight positions, timings) and commands to it. Plain
data with a documented, language-neutral encoding.

```arc42
:::interface
id: if-ui
title: UI Interface
provider: bb-session
protocol: Typed events and commands, JSON-encodable
path: app/session/ui.go
:::
```

### LLM Port

A chat request carrying the conductor's log of prior exchanges and the current learner
sentence, and the structured answer the machine acts on. The answer separates the
instruction layer — the verdict, the mother-tongue feedback and the scenario narration —
from the practice layer: the sentence to repeat in both languages of the pair, with
word-part glosses. It also says whether the learner tried a sentence or asked something, and the
kind of the main error; an answer without them is not scored. The conductor reduces the answer to the machine's language-blind
input; clients consume the layers separately. The same port judges a near-miss repeat: a
request that names a target asks for a verdict on the transcript against it and carries no
history. The request is one-shot today; streaming
(ADR 0003), capability constraints (adaptation-loop concept) and redirect intent join
the contract as those land.

```arc42
:::interface
id: if-llm
title: LLM Port
provider: bb-session
protocol: In-process Go API
path: app/session/llm.go
:::
```

### Store Port

The repository: every operation takes the user. It stores the learner profile, evidence, the log of
attempts and session records.

```arc42
:::interface
id: if-store
title: Store Port
provider: bb-session
protocol: In-process Go API
path: app/session/store.go
:::
```

## Model Manager

Downloads speech models, engine libraries and the embedded LLM on first use, verifies them against
pinned checksums and tells the user what is happening. It is the only code that reaches the network
for models.

```arc42
:::building-block
id: bb-models
title: Model Manager
parent: bb-app
technology: Go
implements: concept-model-management
path: app/models
:::
```

### Model Catalogue Interface

The catalogue of models and libraries with source, size, checksum and language, and the way they
are fetched.

```arc42
:::interface
id: if-models
title: Model Catalogue Interface
provider: bb-models
protocol: In-process Go API; HTTPS download
path: app/models/catalog.go
:::
```

## Microphone

Captures audio from the microphone on macOS and delivers 20 ms frames. Derived from the audio source
of the `agentic-office` ears.

```arc42
:::building-block
id: bb-mic
title: Microphone
parent: bb-app
technology: Go, macOS recorder program
requires: if-audio-in
path: app/mic
:::
```

## Voice Activity

Voice activity detection with a local model.

```arc42
:::building-block
id: bb-vad-silero
title: Voice Activity (Silero)
parent: bb-app
technology: Go, whisper.cpp (cgo)
requires: if-vad, if-models
path: app/silero
:::
```

## Speech-to-Text

whisper.cpp with Metal, in-process.

```arc42
:::building-block
id: bb-stt-whispercpp
title: Speech-to-Text (whisper.cpp)
parent: bb-app
technology: Go, whisper.cpp (cgo, Metal)
requires: if-stt, if-models
path: app/whisper
:::
```

## Text-to-Speech

The parent of the speech synthesis adapters. It builds the engine that the configuration names and
hands it out as the synthesis port, so the composition root imports this one package and no
adapter. An engine that is not built yet fails visibly when it is used.

```arc42
:::building-block
id: bb-tts
title: Text-to-Speech Factory
parent: bb-app
technology: Go
requires: if-tts, if-models
path: app/tts
:::
```

### Local Text-to-Speech

A local speech synthesis engine (Piper), in-process; the voice is chosen per language by
configuration.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-tts-piper
title: Text-to-Speech (Piper)
parent: bb-tts
technology: Go, Piper (ONNX)
requires: if-tts, if-models
path: app/tts/piper
:::
```

### Remote Text-to-Speech

The remote speech synthesis adapters, one package with one file per provider (ElevenLabs,
OpenAI TTS). Each implements the same synthesis port the local engine does, so the voice picks a
speaker without knowing which provider answers. Remote only, on explicit opt-in with the provider's
key; a language of the pair without a voice stops the run at the start (`dec-provider-profiles`).

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-tts-remote
title: Text-to-Speech (Remote)
parent: bb-tts
technology: Go, HTTP
requires: if-tts
path: app/tts/remote
:::
```

#### Remote Speech APIs

The requests that this block sends to the speech providers. Each provider has its own format; all of
them take a text and a voice and return audio.

```arc42
:::interface
id: if-remote-tts-api
title: Remote Speech APIs
provider: bb-tts-remote
protocol: HTTPS, JSON request, audio response
path: app/tts/remote/http.go
:::
```

## Word Timing

Finds word timings by transcribing the synthesized audio with the local speech model. OPEN: this is
an assumption to be verified by a spike.

```arc42
:::building-block
id: bb-timing-whisper
title: Word Timing (Whisper)
parent: bb-app
technology: Go, whisper.cpp (cgo)
requires: if-timing, if-models
path: app/wordtiming
:::
```

## Playback

Plays audio through the macOS audio output and reports the playback position.

```arc42
:::building-block
id: bb-playback-mac
title: Playback (macOS)
parent: bb-app
technology: Go, macOS audio output
requires: if-playback
path: app/coreaudio
:::
```

## LLM Tutor

The parent of the LLM adapters. It builds the adapter that the configuration names and hands it
out as the LLM port, so the composition root imports this one package and no adapter. A provider
that is not built yet fails visibly when it is used.

```arc42
:::building-block
id: bb-llm-tutor
title: LLM Tutor Factory and Shared Protocol
parent: bb-app
technology: Go
requires: if-llm
path: app/llmtutor
:::
```

### Shared Tutor Protocol

The code that does not depend on a wire format and that every adapter needs: the tutor and judge
prompts, the answer schema, the extraction of the answer from the model's text and the redaction
of the key from an error body. It does no I/O, so each adapter encodes only its own envelope.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-llm-tutor-shared
title: LLM Tutor Shared Protocol
parent: bb-llm-tutor
technology: Go
requires: if-llm
path: app/llmtutor/shared
:::
```

### LLM Client for HTTP Endpoints

One client for all OpenAI-compatible endpoints. It serves a local server such as Ollama or
LM Studio and, only on explicit opt-in, a remote provider such as OpenAI or a litellm proxy.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-llm-openai
title: LLM Client (OpenAI-compatible HTTP)
parent: bb-llm-tutor
technology: Go, HTTP
requires: if-llm, bb-llm-tutor-shared
path: app/llmtutor/openai
:::
```

#### OpenAI-Compatible API

The wire format that this client speaks to the server.

```arc42
:::interface
id: if-openai-api
title: OpenAI-Compatible API
provider: bb-llm-openai
protocol: HTTP, JSON, server-sent events
path: app/llmtutor/openai/wire.go
:::
```

### LLM Client for the Anthropic API

The second LLM wire protocol: Anthropic's Messages API is not OpenAI-shaped, so it is its own
adapter behind the same LLM port. It serves Anthropic only on explicit opt-in, with the provider's
key; the port is what stays one, not the wire format.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-llm-anthropic
title: LLM Client (Anthropic Messages)
parent: bb-llm-tutor
technology: Go, HTTP
requires: if-llm, bb-llm-tutor-shared
path: app/llmtutor/anthropic
:::
```

#### Anthropic Messages API

The wire format that this client speaks to the provider.

```arc42
:::interface
id: if-anthropic-api
title: Anthropic Messages API
provider: bb-llm-anthropic
protocol: HTTPS, JSON
path: app/llmtutor/anthropic/wire.go
:::
```

## Embedded LLM

Runs a quantized model in the application's process through llama.cpp, for devices where no LLM
server can be installed. How llama.cpp is loaded (cgo, purego libraries or a child process) is
decided by a spike.

```arc42
:::building-block
id: bb-llm-embedded
title: LLM (Embedded)
parent: bb-app
technology: Go, llama.cpp
requires: if-llm, if-models
path: app/llama
:::
```

## Store

The first implementation of the store port: SQLite with a user on every row, plain SQL migrations.

```arc42
:::building-block
id: bb-store-sqlite
title: Store (SQLite)
parent: bb-app
technology: Go, SQLite
requires: if-store, if-learner
path: app/sqlite
:::
```

## Terminal UI

The first client of the event stream: transcript, highlighted words, turn state and a few key commands.
It holds no domain logic.

```arc42
:::building-block
id: bb-tui
title: Terminal UI
parent: bb-app
technology: Go, Bubble Tea v2, Lip Gloss v2
requires: if-ui
path: app/tui
:::
```