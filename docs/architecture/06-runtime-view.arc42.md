# Runtime View

The scenarios show the interactions that carry the architecture. The conversation is a pure state
machine; the session executes its effects and feeds the results back as inputs
(`concept-conversation-machine`).

In the sequence diagrams an arrow is a call or a message at run time. That is why the session calls the
LLM tutor here, while the dotted arrow of `if-llm` in chapter 5 points from the LLM tutor to the
session: the building block view shows who knows whose contract, this view shows who calls whom. A
dashed arrow is an answer.

## Program Start

The session owns contracts and never learns who implements them. The composition root knows both sides:
it constructs the implementations and passes them to the constructor of the session (constructor
injection). A test passes fakes in the same way.

1. The composition root reads the configuration and opens the store.
2. It constructs the voice, which constructs its own engines, and then the terminal UI.
3. It constructs the LLM tutor and passes the implementations of `if-llm`, `if-speech`, `if-store` and
   `if-events` to the constructor of the session. The terminal UI and the vocabulary file both listen to
   the events; the composition root passes them as one listener.
4. It hands the input side of the session (`if-input`) to the voice and the terminal UI, and starts the
   session. From here on the session calls the implementations through its contracts.

```arc42
:::runtime-scenario
id: rs-start
title: Program Start
trigger: The learner starts the program
involves: bb-app, bb-store-sqlite, bb-vocabulary-file, bb-voice, bb-tui, bb-llm-tutor, bb-session
:::
```

```arc42
:::diagram
id: rs-start-sequence
view: sequence
notation: mermaid-sequence
scenario: rs-start
aliases: app=bb-app, store=bb-store-sqlite, vocab=bb-vocabulary-file, voice=bb-voice, tui=bb-tui, llm=bb-llm-tutor, session=bb-session
:::
```

```mermaid
sequenceDiagram
    participant app as Program
    participant store as Store
    participant vocab as Vocabulary file
    participant voice as Voice
    participant tui as Terminal UI
    participant llm as LLM tutor
    participant session as Session
    app->>store: construct
    app->>vocab: construct
    app->>voice: construct
    app->>tui: construct with if-input
    app->>voice: listen, push into if-input
    app->>llm: construct
    Note over app,session: Constructor injection
    app->>session: construct with if-llm, if-speech, if-store, if-events
    app->>session: run
    Note over llm,session: The session knows only its contracts
    session->>llm: call through if-llm
    llm-->>session: answer
```

## Normal Turn

The stages of a turn overlap where they can (`concept-turn-pipeline`). The time from the
confirmed end of the learner's turn to the first tutor audio must stay below 3 s on local engines
(`qs-latency-local-turn`).

1. The voice listens on its own and drops what it hears while the tutor speaks or the microphone is
   muted.
2. The voice turns audio into sentences through its engines and transcribes a sentence as soon as it
   is cut, still inside the pause.
3. When the end of the turn is confirmed, the voice pushes the whole turn as one input. The session
   passes the transcript to the conversation, which answers with effects.
4. The session executes the request effect through the LLM contract, with constraints from the learner
   model, and feeds the structured answer back to the conversation.
5. The conversation asks for the reply to be spoken: the partner's line, then the sentence the learner
   can answer with. The session publishes each text as an event and hands it to the voice with its layer.
   The voice decides from its mode whether to speak it, and synthesizes and plays it sentence by
   sentence.
6. Before the reply is spoken, the session keeps the expressions of the new sentence through the store
   contract. Evidence is recorded only when the learner has demonstrated a sentence, as the correction
   loop shows.

Planned: the reply streams from the LLM and is spoken sentence by sentence, and the learner can interrupt
the tutor by speaking (barge-in). The diagrams show the turn without both.

```arc42
:::runtime-scenario
id: rs-turn
title: Normal Turn
trigger: The learner starts to speak
involves: bb-mic, bb-voice, bb-vad-silero, bb-stt-whispercpp, bb-session, bb-conversation, bb-learner, bb-llm-tutor, bb-llm-openai, bb-tts, bb-tts-piper, bb-playback-mac, bb-store-sqlite, bb-vocabulary-file, bb-tui
:::
```

The turn between the blocks of the first level:

```arc42
:::diagram
id: rs-turn-sequence
view: sequence
notation: mermaid-sequence
scenario: rs-turn
aliases: learner=actor-learner, voice=bb-voice, session=bb-session, conv=bb-conversation, model=bb-learner, llm=bb-llm-tutor, store=bb-store-sqlite, tui=bb-tui
:::
```

```mermaid
sequenceDiagram
    participant learner as Learner
    participant voice as Voice
    participant session as Session
    participant conv as Conversation
    participant model as Learner model
    participant llm as LLM tutor
    participant store as Store
    participant tui as Terminal UI
    learner->>voice: speaks
    voice->>session: finished turn (if-input)
    session->>tui: transcript (if-events)
    session->>conv: transcript
    conv-->>session: effect: ask the LLM
    opt First request of a run
        session->>store: load difficulty and evidence (if-store)
        store-->>session: difficulty and evidence
        session->>model: derive the constraints
        model-->>session: constraints
    end
    session->>llm: request with constraints (if-llm)
    llm-->>session: structured answer
    session->>model: does the reply fit the difficulty?
    model-->>session: yes or no
    opt Reply too difficult, at most once
        session->>llm: request again
        llm-->>session: structured answer
    end
    session->>store: keep the expressions
    session->>conv: answer
    conv-->>session: effects: speak the reply
    loop Each text of the reply
        session->>tui: text (if-events)
        session->>voice: text with its layer (if-speech)
        voice->>learner: speaks it, if the mode allows
    end
```

The same turn inside the voice. Listening and speaking overlap in time: a sentence is transcribed while
the learner pauses, and the next sentence is synthesized while the current one plays.

```arc42
:::diagram
id: rs-turn-voice-sequence
view: sequence
notation: mermaid-sequence
scenario: rs-turn
aliases: voice=bb-voice, mic=bb-mic, vad=bb-vad-silero, stt=bb-stt-whispercpp, session=bb-session, tts=bb-tts, play=bb-playback-mac
:::
```

```mermaid
sequenceDiagram
    participant voice as Voice
    participant mic as Microphone
    participant vad as Voice activity
    participant stt as Speech-to-text
    participant session as Session
    participant tts as Speech synthesis
    participant play as Playback
    loop Until the turn has ended
        voice->>mic: next audio
        mic-->>voice: audio frames
        voice->>vad: is this speech?
        vad-->>voice: probability
        opt A sentence is complete
            voice->>stt: sentence audio
            stt-->>voice: transcript
        end
    end
    voice->>session: finished turn (if-input)
    session->>voice: text with its layer (if-speech)
    loop Each sentence, if the mode allows
        voice->>tts: sentence
        tts-->>voice: audio
        voice->>play: play the audio
    end
```

## Correction Loop

The LLM supplies the expected result. Whether the learner has met it is decided by rule where a rule
can decide it, and by the LLM for a near miss (`dec-llm-judge`).

1. The structured answer of the LLM carries a verdict and an expected result. The conversation
   enters its verification mode and asks the session to speak.
2. The learner's next sentence arrives as an input. The conversation compares it with the expected
   result by rule. A match ends the loop, is recorded as evidence and continues the conversation as a
   fresh turn, so the tutor can react and advance the situation. Silence speaks the target again.
3. Anything else is a near miss. The conversation enters its judging mode, and the session asks the
   LLM for a verdict on the repeat against the target. An accepted repeat ends the loop, is recorded
   as evidence, and the reaction in the same answer continues the conversation. A rejected one speaks
   the same target again.
4. A malformed verdict, or a failed call, ends the request cycle without evidence.
5. Commands from the user interface to manage the loop enter through the session, which routes them
   to the voice or the conversation.

```arc42
:::runtime-scenario
id: rs-correction-loop
title: Correction Loop
trigger: The LLM judges the learner's answer as wrong
involves: bb-conversation, bb-learner, bb-session, bb-llm-tutor, bb-llm-openai, bb-voice, bb-stt-whispercpp, bb-tts, bb-tts-piper, bb-playback-mac, bb-tui, bb-store-sqlite, bb-vocabulary-file
:::
```

```arc42
:::diagram
id: rs-correction-loop-sequence
view: sequence
notation: mermaid-sequence
scenario: rs-correction-loop
aliases: learner=actor-learner, voice=bb-voice, session=bb-session, conv=bb-conversation, llm=bb-llm-tutor, store=bb-store-sqlite, vocab=bb-vocabulary-file, tui=bb-tui
:::
```

```mermaid
sequenceDiagram
    participant learner as Learner
    participant voice as Voice
    participant session as Session
    participant conv as Conversation
    participant llm as LLM tutor
    participant store as Store
    participant vocab as Vocabulary file
    participant tui as Terminal UI
    session->>conv: answer with verdict wrong
    conv-->>session: effects: speak feedback and target
    session->>tui: texts (if-events)
    session->>voice: texts (if-speech)
    learner->>voice: repeats the sentence
    voice->>session: finished turn (if-input)
    session->>conv: transcript
    alt Repeat matches by rule
        conv-->>session: effects: ask the LLM to go on, record evidence
        session->>llm: request (if-llm)
        llm-->>session: next answer, spoken as in a normal turn
        session->>store: save the evidence (if-store)
        session->>tui: new capabilities (if-events)
        session->>vocab: new capabilities (if-events)
    else Silence
        conv-->>session: effect: speak the target again
        session->>voice: target (if-speech)
    else Near miss
        conv-->>session: effect: judge the repeat
        Note over session,llm: See the next diagram
    end
```

A near miss goes to the LLM for a verdict:

```arc42
:::diagram
id: rs-correction-loop-judge-sequence
view: sequence
notation: mermaid-sequence
scenario: rs-correction-loop
aliases: voice=bb-voice, session=bb-session, conv=bb-conversation, llm=bb-llm-tutor, store=bb-store-sqlite, vocab=bb-vocabulary-file, tui=bb-tui
:::
```

```mermaid
sequenceDiagram
    participant voice as Voice
    participant session as Session
    participant conv as Conversation
    participant llm as LLM tutor
    participant store as Store
    participant vocab as Vocabulary file
    participant tui as Terminal UI
    conv-->>session: effect: judge the repeat
    session->>llm: repeat and target (if-llm)
    llm-->>session: verdict
    session->>conv: verdict
    alt Accepted
        conv-->>session: effects: speak the reaction, record evidence
        session->>voice: reaction (if-speech)
        session->>store: save the evidence (if-store)
        session->>tui: new capabilities (if-events)
        session->>vocab: new capabilities (if-events)
    else Rejected
        conv-->>session: effect: speak the target again
        session->>voice: target (if-speech)
    else Malformed verdict or failed call
        conv-->>session: end of the cycle, no evidence
    end
```

## Learner Changes the Situation

The learner redirects the conversation only by speaking. The LLM understands the wish and answers with
the new situation; no other block has to recognize it.

1. The turn runs as in the normal turn. The structured answer describes the new situation.
2. The session has the new situation spoken and keeps it in the history of the conversation. The next
   request carries the history, so the LLM stays in the new situation. The learner model is unchanged.

```arc42
:::runtime-scenario
id: rs-redirect
title: Learner Changes the Situation
trigger: The learner says that they want to do something else
involves: bb-voice, bb-session, bb-conversation, bb-learner, bb-llm-tutor, bb-llm-openai
:::
```

```arc42
:::diagram
id: rs-redirect-sequence
view: sequence
notation: mermaid-sequence
scenario: rs-redirect
aliases: learner=actor-learner, voice=bb-voice, session=bb-session, conv=bb-conversation, llm=bb-llm-tutor
:::
```

```mermaid
sequenceDiagram
    participant learner as Learner
    participant voice as Voice
    participant session as Session
    participant conv as Conversation
    participant llm as LLM tutor
    learner->>voice: "I would rather order in a restaurant"
    voice->>session: finished turn (if-input)
    session->>conv: transcript
    conv-->>session: effect: ask the LLM
    session->>llm: history and transcript (if-llm)
    llm-->>session: answer with the new situation
    session->>conv: answer
    conv-->>session: effects: speak the new situation
    session->>voice: texts (if-speech)
    Note over session: The history now holds the new situation
    learner->>voice: answers in the new situation
    voice->>session: finished turn (if-input)
    session->>llm: history with the new situation (if-llm)
```

## Start with Remote Engines

The learner decides per engine type what may leave the machine (`dec-provider-profiles`).

1. The composition root reads the configuration and resolves the named provider of each engine type to
   its profile. A remote provider without a key stops the run.
2. For each remote engine the program names the endpoint and the engine type, never the key.
3. The LLM tutor and the voice each build the client or engine behind the same contract. From here on
   the session does not know that an engine is remote.
4. During a turn the remote LLM receives the conversation text, and the remote voice receives the
   texts to speak. A failed LLM call becomes a visible failure event and a malformed answer; it never
   switches to another engine.

```arc42
:::runtime-scenario
id: rs-remote-engines
title: Start with Remote Engines
trigger: The learner starts the program with a remote provider named for an engine type
involves: bb-app, bb-llm-tutor, bb-prompting, bb-llm-openai, bb-llm-anthropic, bb-tts, bb-tts-remote, bb-session, bb-voice, bb-tui
:::
```

```arc42
:::diagram
id: rs-remote-engines-sequence
view: sequence
notation: mermaid-sequence
scenario: rs-remote-engines
aliases: learner=actor-learner, app=bb-app, llm=bb-llm-tutor, voice=bb-voice, session=bb-session, rllm=actor-remote-provider, rvoice=actor-remote-voice
:::
```

```mermaid
sequenceDiagram
    participant learner as Learner
    participant app as Program
    participant llm as LLM tutor
    participant voice as Voice
    participant session as Session
    participant rllm as Remote LLM
    participant rvoice as Remote voice
    learner->>app: starts with a remote provider
    app->>app: resolve the provider to its profile
    alt Key is missing
        app-->>learner: error, the run stops
    else Key is present
        app-->>learner: names endpoint and engine type
        app->>voice: construct with the engine configuration
        app->>llm: construct with protocol, endpoint and key
        app->>session: construct with if-llm and if-speech
    end
    Note over session,rvoice: During a turn
    session->>llm: request (if-llm)
    llm->>rllm: conversation text
    alt Answer
        rllm-->>llm: answer
        llm-->>session: structured answer
        session->>voice: text (if-speech)
        voice->>rvoice: text to speak
        rvoice-->>voice: audio
    else Failure
        rllm-->>llm: error
        llm-->>session: error
        Note over session: Failure event, no other engine
    end
```

## First Start

Nothing is installed beyond the program. The models come from the model manager
(`concept-model-management`).

1. The composition root reads the configuration and names the engines per engine type and per
   language. A remote engine is chosen only if the configuration names it.
2. Before the user interface starts, the voice asks the model manager for the files of voice activity,
   transcription and the local voices of the language pair. The manager downloads a missing file from
   the model host and verifies it against the pinned checksum, and the program names the file.
3. The voice gives each engine its finished file. The program goes on as in the program start.

```arc42
:::runtime-scenario
id: rs-first-start
title: First Start
trigger: The learner starts the program for the first time
involves: bb-app, bb-models, bb-vad-silero, bb-stt-whispercpp, bb-tts, bb-tts-piper, bb-llm-tutor, bb-llm-openai, bb-session, bb-voice, bb-tui
:::
```

```arc42
:::diagram
id: rs-first-start-sequence
view: sequence
notation: mermaid-sequence
scenario: rs-first-start
aliases: learner=actor-learner, app=bb-app, voice=bb-voice, models=bb-models, host=actor-model-host, tui=bb-tui
:::
```

```mermaid
sequenceDiagram
    participant learner as Learner
    participant app as Program
    participant voice as Voice
    participant models as Model manager
    participant host as Model host
    participant tui as Terminal UI
    learner->>app: starts the program
    app->>voice: construct with if-models
    loop Each model that the voice needs
        voice->>models: file for this model (if-models)
        opt File is missing
            models->>app: download begins
            app-->>learner: names the file in the terminal
            models->>host: download
            host-->>models: file
            models->>models: verify the checksum
        end
        models-->>voice: path of the file
    end
    voice->>voice: construct the engines
    app->>tui: construct and show
```
