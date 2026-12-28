# Building Blocks

The program is one Go program: a pure core, a session that conducts it, and blocks around the session
that connect it to audio, language models, storage and the terminal. The packages below the path of a
building block belong to it. The architecture test checks the code and the diagrams of this chapter
against the elements declared here.

The root block, documented here at the top level. Its own code (`app`, `app/run`) is the composition
root: it reads the configuration, knows which provider speaks which protocol, constructs the blocks of
the first level, and starts and stops them in order. It holds no behavior of the conversation or of the
audio, and it cannot construct what is nested in a block.

```arc42
:::building-block
id: bb-app
title: Program and Composition Root
technology: Go
implements: concept-event-stream, concept-language-packs
path: app
:::
```

## Rules of the Structure

- **A contract has its own package.** It holds interfaces, plain types and constants, no functions.
  Whoever implements or calls it imports that package and nothing else of the block behind it.
- **The consumer defines the contract.** The session calls a language model, a store and a speaker, so
  it owns these contracts, and the blocks around it depend on the session's contracts, never the other
  way round. There is one exception: a service that any block may use, such as the model catalogue, defines
  its own. In this chapter the `provider` of an interface is the block that owns the contract.
- **A parent encapsulates its children.** Only the parent constructs a nested block, and nothing outside
  the parent knows it. A contract marked `x-visibility: internal` is for its owner and the owner's
  children.
- **Calling and implementing are different relations.** `requires` names a contract that a
  block uses, `realizes` one that it implements for the block that owns it. The diagrams draw them as
  solid and dotted arrows; the legend is below the first diagram.
- **A helper names its users.** Pure functions that blocks of different parents need are a block without
  a contract. Its `x-used-by` lists the only blocks that may use it. It depends on nothing.
- **The pure core needs no contract package.** The learner model and the conversation do no I/O and have
  one implementation, so their exported API is the interface.

Packages are named by what they are (`learner`, `whisper`, `sqlite`); there are no `api`, `adapter`,
`ports` or `common` packages. A block with `x-status: planned` has a place but no code yet. It is not in
the diagrams, and neither is a helper.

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
:::
```

## First Level

All arrows around the session point to it, because it owns the contracts. The composition root is the
frame: it constructs every block inside it.

```arc42
:::ignore H015 Planned: it has no code, so the diagrams leave it out :::
:::ignore H015 Planned: it has no code, so the diagrams leave it out :::
:::ignore H015 A helper of single functions; its arrows would say nothing about the structure :::
:::diagram
id: bb-app-whitebox
view: building-block
notation: mermaid
roots: bb-app
aliases: bb_app=bb-app, bb_learner=bb-learner, bb_conversation=bb-conversation, bb_session=bb-session, bb_voice=bb-voice, bb_llm_tutor=bb-llm-tutor, bb_models=bb-models, bb_store_sqlite=bb-store-sqlite, bb_vocabulary_file=bb-vocabulary-file, bb_tui=bb-tui
:::
```

```mermaid
flowchart TB
    subgraph bb_app [Program]
        bb_tui[Terminal UI]
        bb_vocabulary_file[Vocabulary file]
        bb_voice[Voice]
        bb_session[Session]
        bb_llm_tutor[LLM tutor]
        bb_store_sqlite[Store]
        bb_models[Model manager]
        bb_conversation[Conversation]
        bb_learner[Learner]
    end
    bb_tui -->|if-input| bb_session
    bb_tui -.->|if-events| bb_session
    bb_vocabulary_file -.->|if-events| bb_session
    bb_voice -->|if-input| bb_session
    bb_voice -.->|if-speech| bb_session
    bb_llm_tutor -.->|if-llm| bb_session
    bb_store_sqlite -.->|if-store| bb_session
    bb_session -->|if-conversation| bb_conversation
    bb_session -->|if-learner| bb_learner
    bb_store_sqlite -->|if-learner| bb_learner
    bb_voice -->|if-models| bb_models
```

How to read the arrows, here and in the detail diagrams:

| Arrow | Meaning | Who calls at run time | Example |
|---|---|---|---|
| Solid | The block uses the contract: it calls it or needs its types | The block at the start of the arrow | The voice pushes a finished turn into the session through `if-input` |
| Dotted | The block implements the contract | The block at the tip of the arrow | The session lets the voice speak through `if-speech` |

Every arrow points to the block that owns the contract. It shows the dependency in the code, not the
direction of the call: along a dotted arrow the call runs against the arrow.

A contract that only its owner calls, such as `if-llm`, therefore has dotted arrows only. The session does
not know who implements it: the composition root constructs the implementations and passes them to the
constructor of the session (constructor injection). Chapter 6 shows this in the program start, and the
calls in the other scenarios.

A part drawn inside the frame of a block often implements a contract of that block, such as the
microphone for the voice. The frame says so already, so there is no arrow; the section of the part
names the contract.

## Learner

The pure model of what the learner can do: proficiency per skill, recurring error patterns and known
vocabulary. It turns judged evidence into updated capabilities and derives the constraints and the
difficulty target for the LLM. It does no I/O.

The package `app/learner` is itself the contract: its exported data types (`Profile`, `Evidence`,
`Constraints`, `NewProfile`) and functions (`Apply`, `Derive`) are the interface other blocks use.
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
repeat and what follows from a verdict, and capability data changes only from judged evidence. A
repeat that matches is accepted by rule; for a near miss it asks the LLM for a verdict
(`dec-llm-judge`). It does no I/O and has no
concurrency.

Like the learner, the package `app/conversation` is itself the contract: states, inputs and effects
are plain data (`State`, `Mode`, `Input`, `Effect`, `New`) and the step function `Step` is exported
from it. The interface's path is the path of the block. It does not know
the learner model: it says that a sentence was demonstrated, and the session turns it into evidence.

```arc42
:::building-block
id: bb-conversation
title: Conversation State Machine
parent: bb-app
technology: Go (pure)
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

## Session

The conductor. It runs the effects that the conversation asks for through the language model, the
speech and the store, maps results back to inputs of the conversation, and publishes what happens as
events. It keeps the one queue through which everything enters, turns demonstrated sentences into
evidence, lets the learner model derive the profile from it, and checks each reply against the
difficulty. It decides nothing about the flow of the conversation and knows no audio, no wire format and
no SQL.

It owns the five contracts of its surroundings: one for what enters (`if-input`), one for what it
publishes (`if-events`) and three for what it calls (`if-llm`, `if-store`, `if-speech`).

It constructs none of the implementations and looks none of them up. Its constructor receives one for
each of the contracts that it calls, from the composition root in the program and as fakes in the tests
(constructor injection).

```arc42
:::building-block
id: bb-session
title: Session
parent: bb-app
technology: Go
requires: if-conversation, if-learner
implements: concept-event-stream, concept-turn-pipeline, concept-adaptation-loop
path: app/session
:::
```

### Input Contract

The one way into the session: ended turns, spoken or typed, and commands, as tagged plain data. A client
pushes; the session orders the inputs in its queue. A client that can no longer deliver closes the
stream, which ends the session.

```arc42
:::interface
id: if-input
title: Input Contract
provider: bb-session
protocol: In-process Go API, typed messages
path: app/session/input
:::
```

### Event Contract

What the session publishes: state, transcripts, the tutor's texts, difficulty, expressions, timings and
failures. Plain data with a documented, language-neutral encoding, for any listener, not only for a user
interface.

```arc42
:::interface
id: if-events
title: Event Contract
provider: bb-session
protocol: Typed events, JSON-encodable
path: app/session/events
:::
```

### Speech Contract

The session asks for a text to be spoken and names its language and its layer: feedback, scenario, the
partner's line or the practice sentence. Whether the text reaches the air is not the session's decision.

```arc42
:::interface
id: if-speech
title: Speech Contract
provider: bb-session
protocol: In-process Go API
path: app/session/speech
:::
```

### LLM Contract

A chat request carrying the conductor's log of prior exchanges and the current learner
sentence, and the structured answer the machine acts on. The answer separates the
instruction layer — the verdict, the mother-tongue feedback and the scenario narration —
from the partner's line, which the tutor says in its role, and from the practice layer: the
sentence the learner can answer with, or on a wrong verdict the sentence to repeat, with
word-part glosses. The conductor reduces the answer to the machine's language-blind
input; clients consume the layers separately. The same port judges a near-miss repeat: a
request that names a target asks for a verdict on the transcript against it and carries no
history. A scenario request carries the difficulty that the reply has
to keep to. The request is one-shot; a streamed answer is planned (`concept-turn-pipeline`).

```arc42
:::interface
id: if-llm
title: LLM Contract
provider: bb-session
protocol: In-process Go API
path: app/session/llm
:::
```

### Store Contract

The repository: every operation takes the user. It keeps the difficulty, the evidence and the
expressions the learner has met. It hands out the evidence as recorded; what the learner knows is derived
from it by the learner model, so no store repeats that rule.

```arc42
:::interface
id: if-store
title: Store Contract
provider: bb-session
protocol: In-process Go API
path: app/session/store
:::
```

## Voice

The whole audio side, in both directions. Inbound: frames, speech probability, the rules that end a
sentence and a turn, transcription, and the finished turn pushed into the session. Outbound: splitting
the text into sentences, synthesis and playback, so that the first sentence is heard while the next is
synthesized.

Both directions are one block because they depend on each other. While the tutor speaks, the microphone
hears the tutor, so the voice drops what it hears until the speech has ended. That the learner can
interrupt the tutor by speaking (barge-in) is planned (`concept-turn-pipeline`). The voice also owns what the
learner sets about the audio: the muted microphone and the voice mode. The voice alone decides, from the
mode and the layer of a text, whether the text is spoken; a sentence that the learner asks for by key is
spoken in every mode. It knows the layers, but nothing about why a text has one.

It constructs its engines. It alone asks the model manager for files: when it starts, it fetches the
models for voice activity, transcription and the local voices of the language pair, and gives each engine
the finished file.

```arc42
:::building-block
id: bb-voice
title: Voice
parent: bb-app
technology: Go
requires: if-input, if-models
realizes: if-speech
implements: concept-turn-pipeline
path: app/voice
:::
```

### Engines of the Voice

Each engine implements one internal contract of the voice. Nothing outside the voice sees the contracts
or the engines.

```arc42
:::diagram
id: bb-voice-whitebox
view: building-block
notation: mermaid
roots: bb-voice
aliases: bb_voice=bb-voice, bb_mic=bb-mic, bb_vad_silero=bb-vad-silero, bb_stt_whispercpp=bb-stt-whispercpp, bb_tts=bb-tts, bb_playback_mac=bb-playback-mac, bb_models=bb-models
:::
```

```mermaid
flowchart TB
    subgraph bb_voice [Voice]
        bb_mic[Microphone]
        bb_vad_silero[Voice activity]
        bb_stt_whispercpp[Speech-to-text]
        bb_tts[Speech synthesis]
        bb_playback_mac[Playback]
    end
    bb_models[Model manager]
    bb_voice -->|if-models| bb_models
```

### Audio Input Contract

A source of 20 ms frames of 16 kHz mono audio: a microphone, a WAV file in tests, later a network
stream.

```arc42
:::interface
id: if-audio-in
title: Audio Input Contract
provider: bb-voice
protocol: In-process Go API
path: app/voice/audioin
x-visibility: internal
:::
```

### Voice Activity Contract

The speech probability of one window of audio. When a turn has ended is decided by the voice, not by the
engine.

```arc42
:::interface
id: if-vad
title: Voice Activity Contract
provider: bb-voice
protocol: In-process Go API
path: app/voice/vad
x-visibility: internal
:::
```

### Speech-to-Text Contract

Transcribes one sentence of audio into words with timestamps and confidence.

```arc42
:::interface
id: if-stt
title: Speech-to-Text Contract
provider: bb-voice
protocol: In-process Go API
path: app/voice/stt
x-visibility: internal
:::
```

### Text-to-Speech Contract

Synthesizes one sentence into audio.

```arc42
:::interface
id: if-tts
title: Text-to-Speech Contract
provider: bb-voice
protocol: In-process Go API
path: app/voice/tts
x-visibility: internal
:::
```

### Playback Contract

Plays audio until it has ended or the run is cancelled.

```arc42
:::interface
id: if-playback
title: Playback Contract
provider: bb-voice
protocol: In-process Go API
path: app/voice/playback
x-visibility: internal
:::
```

### Word Timing Contract

Will find word timings for given audio and text when the synthesis delivers none. Still empty.

```arc42
:::interface
id: if-timing
title: Word Timing Contract
provider: bb-voice
protocol: In-process Go API
path: app/voice/timing
x-visibility: internal
:::
```

### Microphone

Captures audio from the microphone and delivers 20 ms frames. Derived from the audio source of the
`agentic-office` ears.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-mic
title: Microphone
parent: bb-voice
technology: Go, macOS recorder program
realizes: if-audio-in
path: app/voice/mic
:::
```

### Voice Activity

Voice activity detection with a local model.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-vad-silero
title: Voice Activity (Silero)
parent: bb-voice
technology: Go, whisper.cpp (cgo)
realizes: if-vad
path: app/voice/silero
:::
```

### Speech-to-Text

whisper.cpp with Metal, in-process.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-stt-whispercpp
title: Speech-to-Text (whisper.cpp)
parent: bb-voice
technology: Go, whisper.cpp (cgo, Metal)
realizes: if-stt
path: app/voice/whisper
:::
```

### Playback

Plays audio through the macOS audio output.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-playback-mac
title: Playback (macOS)
parent: bb-voice
technology: Go, macOS audio output
realizes: if-playback
path: app/voice/coreaudio
:::
```

### Speech Synthesis

Presents the engines for speech synthesis as one. It builds the engine that the configuration names; an
unknown name fails visibly when it is used and never falls back to another engine.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-tts
title: Speech Synthesis
parent: bb-voice
technology: Go
realizes: if-tts
path: app/voice/synthesis
:::
```

```arc42
:::diagram
id: bb-tts-whitebox
view: building-block
notation: mermaid
roots: bb-tts
aliases: bb_tts=bb-tts, bb_tts_piper=bb-tts-piper, bb_tts_remote=bb-tts-remote
:::
```

```mermaid
flowchart TB
    subgraph bb_tts [Speech synthesis]
        bb_tts_piper[Piper]
        bb_tts_remote[Remote]
    end
```

#### Local Speech Synthesis

A local engine (Piper); the voice is chosen per language by configuration, and the engine is given its
model file.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::ignore W018 The path nests under the path of the voice through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-tts-piper
title: Speech Synthesis (Piper)
parent: bb-tts
technology: Go, Piper (ONNX)
realizes: if-tts
path: app/voice/synthesis/piper
:::
```

#### Remote Speech Synthesis

The remote engines, one package with one file per provider (ElevenLabs, OpenAI TTS). Active only on
explicit opt-in with the provider's key; a language of the pair without a voice stops the run at the
start (`dec-provider-profiles`).

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::ignore W018 The path nests under the path of the voice through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-tts-remote
title: Speech Synthesis (Remote)
parent: bb-tts
technology: Go, HTTP
requires: bb-redaction
realizes: if-tts
path: app/voice/synthesis/remote
:::
```

##### Remote Speech APIs

The requests that this block sends to the speech providers. Each provider has its own format; all of
them take a text and a voice and return audio.

```arc42
:::interface
id: if-remote-tts-api
title: Remote Speech APIs
provider: bb-tts-remote
protocol: HTTPS, JSON request, audio response
path: app/voice/synthesis/remote/http.go
:::
```

### Word Timing

Will find word timings by transcribing the synthesized audio with the local speech model. OPEN: this is
an assumption to be verified by a spike.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-timing-whisper
title: Word Timing (Whisper)
parent: bb-voice
technology: Go, whisper.cpp (cgo)
realizes: if-timing
path: app/voice/wordtiming
x-status: planned
:::
```

## LLM Tutor

Fulfils the requests of the session with a language model. It builds the client for the wire protocol
that the configuration names and ends a request at its deadline. An unknown protocol fails visibly when
it is used. It does not know providers: which provider speaks which protocol is configuration.

```arc42
:::building-block
id: bb-llm-tutor
title: LLM Tutor
parent: bb-app
technology: Go
realizes: if-llm
path: app/llmtutor
:::
```

### Clients of the LLM Tutor

```arc42
:::ignore W022 Prompting is shared functions inside the LLM tutor, not a contract, so it has no interface :::
:::ignore W022 Prompting is shared functions inside the LLM tutor, not a contract, so it has no interface :::
:::diagram
id: bb-llm-tutor-whitebox
view: building-block
notation: mermaid
roots: bb-llm-tutor
aliases: bb_llm_tutor=bb-llm-tutor, bb_prompting=bb-prompting, bb_llm_openai=bb-llm-openai, bb_llm_anthropic=bb-llm-anthropic, bb_session=bb-session
:::
```

```mermaid
flowchart LR
    subgraph bb_llm_tutor [LLM tutor]
        bb_llm_openai[OpenAI-compatible client]
        bb_llm_anthropic[Anthropic client]
        bb_prompting[Prompting]
    end
    bb_session[Session]
    bb_llm_openai -->|prompts, schema, answer| bb_prompting
    bb_llm_anthropic -->|prompts, schema, answer| bb_prompting
    bb_llm_openai -.->|if-llm| bb_session
    bb_llm_anthropic -.->|if-llm| bb_session
    bb_prompting -->|if-llm| bb_session
    bb_llm_tutor -.->|if-llm| bb_session
```

### Prompting

What is said to the model and how its answer is read, independent of a wire protocol: the texts of the
tutor and judge prompts, the schema of the answer and the extraction of the answer from the model's text. It does no I/O.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-prompting
title: Prompting
parent: bb-llm-tutor
technology: Go
requires: if-llm
path: app/llmtutor/prompting
:::
```

### OpenAI-Compatible Client

One client for all OpenAI-compatible endpoints. It serves a local server such as Ollama or LM Studio and,
only on explicit opt-in, a remote provider such as OpenAI or a litellm proxy.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-llm-openai
title: LLM Client (OpenAI-compatible HTTP)
parent: bb-llm-tutor
technology: Go, HTTP
requires: bb-prompting, bb-redaction
realizes: if-llm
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

### Anthropic Client

Anthropic's Messages API is not OpenAI-shaped, so it is its own client behind the same contract. It is
active only on explicit opt-in, with the provider's key.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-llm-anthropic
title: LLM Client (Anthropic Messages)
parent: bb-llm-tutor
technology: Go, HTTP
requires: bb-prompting, bb-redaction
realizes: if-llm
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

### Embedded LLM

Will run a quantized model in the application's process through llama.cpp, for devices where no LLM
server can be installed. How llama.cpp is loaded (cgo, purego libraries or a child process) is decided
by a spike.

```arc42
:::ignore W018 The path nests under the root app path through its parent, not directly; the hierarchy is the parent chain :::
:::building-block
id: bb-llm-embedded
title: LLM (Embedded)
parent: bb-llm-tutor
technology: Go, llama.cpp
realizes: if-llm
path: app/llmtutor/llama
x-status: planned
:::
```

## Model Manager

Downloads speech models, engine libraries and the embedded LLM on first use, verifies them against
pinned checksums and reports a download that begins. It is the only code that reaches the network for
models. It loads and runs none of them.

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

### Model Catalogue Contract

A model with its source, size, checksum and language, and the way to get its verified file. Owned by the
model manager, because it is a service for any block that loads a model.

```arc42
:::interface
id: if-models
title: Model Catalogue Contract
provider: bb-models
protocol: In-process Go API; HTTPS download
path: app/models/catalog
:::
```

## Redaction

Makes the error text of a remote partner safe to show: it removes the API key, shortens the text and
drops the characters that would control the terminal. The clients that send a key use it, and nobody
else. It is one block, so that a leak is closed in one place.

```arc42
:::ignore W002 A helper has no contract; it names its users instead :::
:::building-block
id: bb-redaction
title: Redaction
parent: bb-app
technology: Go (pure)
path: app/redaction
x-used-by: bb-llm-openai, bb-llm-anthropic, bb-tts-remote
:::
```

## Store

Keeps the difficulty, the evidence and the expressions in SQLite, with user and target language on every
row and plain SQL migrations. It uses the data types of the learner model and none of its rules.

```arc42
:::building-block
id: bb-store-sqlite
title: Store (SQLite)
parent: bb-app
technology: Go, SQLite
requires: if-learner
realizes: if-store
path: app/sqlite
:::
```

## Vocabulary File

Writes the words the learner has demonstrated to a file that the learner can read. It listens to the
events and is a derived view: nothing reads the file back.

```arc42
:::building-block
id: bb-vocabulary-file
title: Vocabulary File
parent: bb-app
technology: Go
realizes: if-events
path: app/vocabularyfile
:::
```

## Terminal UI

Shows the events and turns keys and typed lines into inputs: transcript, turn state, help and a few key
commands. It holds no domain logic.

```arc42
:::building-block
id: bb-tui
title: Terminal UI
parent: bb-app
technology: Go, Bubble Tea v2, Lip Gloss v2
requires: if-input
realizes: if-events, if-terminal
path: app/tui
:::
```
