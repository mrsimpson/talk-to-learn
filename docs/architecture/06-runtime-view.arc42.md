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
6. The session records the evidence, and the attempt if the conversation reports one, through the
   store port.

The first request of a run loads the profile and the attempt log. The learner model chooses the
difficulty from them and the configuration, and it stays for the run. It chooses the focus from the log
too, which every scenario request of the run carries. The first difficulty event says whether the step
differs from the last run's; later ones bring the counts up to date after an attempt.

```arc42
:::runtime-scenario
id: rs-turn
title: Normal Turn
trigger: The learner starts to speak
involves: bb-mic, bb-voice, bb-vad-silero, bb-stt-whispercpp, bb-session, bb-conversation, bb-learner, bb-llm-tutor, bb-llm-openai, bb-tts, bb-tts-piper, bb-timing-whisper, bb-playback-mac, bb-store-sqlite, bb-tui
:::
```

## Cued Sentence

A sentence made mostly of known words is asked for by its meaning, so that the learner has to recall it
(`concept-adaptation-loop`).

1. The structured answer brings the next sentence. The session asks the learner model whether it can be
   recalled from the known vocabulary, and passes that to the conversation with the answer.
2. If it can, the conversation asks for the mother-tongue side to be spoken instead of the sentence.
   The event stream and the voice get the meaning only. The one part of the sentence shown with it is
   the words the learner has not met, which the learner model names and no voice says. The history of
   the LLM keeps the sentence.
3. The learner may ask for the sentence. The conversation then reveals it, the session shows and voices
   it, and the next attempt counts as shown.
4. When the learner's sentence arrives, the session tells the LLM port that only the meaning was seen,
   so that another correct wording is accepted.
5. The conversation reveals the sentence before the tutor's reaction and records the attempt.

```arc42
:::runtime-scenario
id: rs-cued-sentence
title: Cued Sentence
trigger: The next sentence consists mostly of known words
involves: bb-session, bb-conversation, bb-learner, bb-llm-tutor, bb-voice, bb-tui, bb-store-sqlite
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
4. A malformed verdict, or a failed call, ends the request cycle without evidence. Nothing in this
   loop is an attempt: only the first try at a sentence counts.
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
3. The factory of the engine type builds the adapter behind the same port. From here on the session
   and the voice do not know that an engine is remote.
4. During a turn the remote LLM receives the conversation text, and the remote voice receives the
   texts to speak. A failed LLM call becomes a visible failure event and a malformed answer; it never
   switches to another engine.

```arc42
:::runtime-scenario
id: rs-remote-engines
title: Start with Remote Engines
trigger: The learner starts the program with a remote provider named for an engine type
involves: bb-app, bb-llm-tutor, bb-llm-tutor-shared, bb-llm-openai, bb-llm-anthropic, bb-tts, bb-tts-remote, bb-session, bb-voice, bb-tui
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
