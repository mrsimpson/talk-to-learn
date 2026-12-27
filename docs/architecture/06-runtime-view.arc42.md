# Runtime View

The scenarios show the interactions that carry the architecture. The conversation is a pure state
machine; the session executes its effects and feeds the results back as inputs
(`concept-conversation-machine`).

## Normal Turn

A turn flows through the ports in a streaming fashion (`concept-turn-pipeline`). The time from the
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
6. The session records the evidence, the updated capabilities and the expressions of the learner's
   sentence through the store contract. The new capabilities go out as an event, from which the vocabulary
   file is written.

```arc42
:::runtime-scenario
id: rs-turn
title: Normal Turn
trigger: The learner starts to speak
involves: bb-mic, bb-voice, bb-vad-silero, bb-stt-whispercpp, bb-session, bb-conversation, bb-learner, bb-llm-tutor, bb-llm-openai, bb-tts, bb-tts-piper, bb-playback-mac, bb-store-sqlite, bb-vocabulary-file, bb-tui
:::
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
involves: bb-conversation, bb-learner, bb-session, bb-llm-tutor, bb-llm-openai, bb-voice, bb-stt-whispercpp, bb-tts, bb-tts-piper, bb-playback-mac, bb-tui, bb-store-sqlite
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

## First Start

Nothing is installed beyond the program. The models come from the model manager
(`concept-model-management`).

1. The composition root reads the configuration and names the engines per engine type and per
   language. A remote engine is chosen only if the configuration names it.
2. The voice asks the model manager for the files of voice activity and transcription before the user
   interface starts; the local synthesis asks for a voice when its language is first spoken. The
   manager downloads a missing file from the model host and verifies it against the pinned checksum.
   Before the user interface starts, the program names the file that is being downloaded.
3. A capability test measures each stage and reports whether the latency target is met
   (`qs-capability-test`).

```arc42
:::runtime-scenario
id: rs-first-start
title: First Start
trigger: The learner starts the program for the first time
involves: bb-app, bb-models, bb-vad-silero, bb-stt-whispercpp, bb-tts, bb-tts-piper, bb-llm-tutor, bb-llm-openai, bb-session, bb-voice, bb-tui
:::
```
