# Runtime View

The scenarios show the interactions that carry the architecture. The conversation is a pure state
machine; the session executes its effects and feeds the results back as inputs
(`concept-conversation-machine`).

## Normal Turn

A turn flows through the ports in a streaming fashion (`concept-turn-pipeline`). The time from the
confirmed end of the learner's turn to the first tutor audio must stay below 3 s on local engines
(`qs-latency-local-turn`).

1. The session tells the voice to listen, with parameters that the conversation derived from the
   learner model.
2. The voice turns audio into sentences through the audio, voice-activity and speech-to-text ports,
   and emits a sentence event as soon as a sentence is transcribed, still inside the pause.
3. When the end of the turn is confirmed, the session passes the transcript to the conversation,
   which answers with effects.
4. The session executes the request effect through the LLM port, with constraints from the learner
   model, and feeds the structured answer back to the conversation.
5. The conversation asks for the reply to be spoken. The voice synthesizes it sentence by sentence,
   finds word timings and plays it. Playback position and timing events reach the user interface
   through the event stream.
6. The session records the evidence and the updated capabilities through the store port.

```arc42
:::runtime-scenario
id: rs-turn
title: Normal Turn
trigger: The learner starts to speak
involves: bb-mic, bb-voice, bb-vad-silero, bb-stt-whispercpp, bb-session, bb-conversation, bb-learner, bb-llm-tutor, bb-llm-openai, bb-tts, bb-tts-piper, bb-timing-whisper, bb-playback-mac, bb-store-sqlite, bb-tui
:::
```

## Correction Loop

Verification of what the learner repeats is deterministic. The LLM supplies the expected result; it
never decides whether the learner has met it.

1. The structured answer of the LLM carries a verdict and an expected result. The conversation
   enters its verification mode and asks the session to speak.
2. The learner's next sentence arrives as an input. The conversation compares it with the expected
   result by rules, without the LLM.
3. The outcome becomes effects: a mismatch speaks the target again and keeps the mode; a match ends
   the loop deterministically — the exit is never an LLM decision — and continues the conversation
   as a fresh turn, so the tutor can react and advance the situation. Recording judged evidence
   belongs to the adaptation loop.
4. Commands from the user interface to manage the loop enter through the session, which routes them
   to the voice or the conversation.

```arc42
:::runtime-scenario
id: rs-correction-loop
title: Correction Loop
trigger: The LLM judges the learner's answer as wrong
involves: bb-conversation, bb-learner, bb-session, bb-voice, bb-stt-whispercpp, bb-tts, bb-tts-piper, bb-playback-mac, bb-tui, bb-store-sqlite
:::
```

## Intent Changes the Situation

The learner redirects the conversation only by speaking; the LLM reports the intent.

1. The turn runs as in the normal turn until the structured answer arrives. It carries an intent.
2. The conversation changes its situation. The next request to the LLM carries the new situation;
   the learner model is unchanged.

```arc42
:::runtime-scenario
id: rs-redirect
title: Intent Changes the Situation
trigger: The learner says that they want to do something else
involves: bb-voice, bb-session, bb-conversation, bb-learner, bb-llm-tutor, bb-llm-openai
:::
```

## First Start

Nothing is installed beyond the program. Adapters get their files from the model manager
(`concept-model-management`).

1. The composition root reads the configuration and chooses the adapters per engine type and per
   language. A remote adapter is chosen only if the configuration names it.
2. Each local adapter asks the model manager for its file. The manager downloads the missing file
   from the model host, verifies it against the pinned checksum and reports progress through the
   event stream.
3. A capability test measures each stage and reports whether the latency target is met
   (`qs-capability-test`).

```arc42
:::runtime-scenario
id: rs-first-start
title: First Start
trigger: The learner starts the program for the first time
involves: bb-app, bb-models, bb-vad-silero, bb-stt-whispercpp, bb-tts, bb-tts-piper, bb-timing-whisper, bb-llm-embedded, bb-llm-tutor, bb-llm-openai, bb-session, bb-voice, bb-tui
:::
```
