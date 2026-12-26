# Cross-cutting Concepts

## Conversation State Machine

The conversation is a pure function from a state and an input to a new state and a list of effects
(`dec-conversation-machine`). A conductor executes the effects and feeds the results back as
inputs, the same pattern as the update function of Bubble Tea. The machine has no I/O and no
concurrency, so it is tested by feeding scripted inputs and asserting effects.

The machine holds the invariants, whatever the LLM says:

- The machine alone sets the expected result and moves between modes. A repeat that matches it is
  accepted by rule; a near miss is judged by the LLM, whose verdict is one more input
  (`dec-llm-judge`).
- Capability data changes only from judged evidence.
- A malformed LLM answer has a defined fallback and never corrupts the state.

```arc42
:::concept
id: concept-conversation-machine
title: Conversation State Machine
category: behavior
:::
```

## Adaptation Loop

The experience matches the learner's capabilities (`dec-conversation-machine`). The capability model
produces constraints for the LLM and a difficulty target. A deterministic check compares each reply
with the target before it is spoken. A reply that does not fit is regenerated a bounded number of
times. The loop stays inside the latency budget; its cost is measured.

The difficulty is practice difficulty, not a certified level. The capability model computes it from
the learner's attempts (`dec-practice-difficulty`): only unaided attempts count, a doubtful one
counts for nothing, a configured difficulty wins, and it moves only between runs.

So that attempts can be unaided, a sentence the learner knows most words of is asked for by its meaning.
What is hidden stays hidden on every output until the learner has tried or asked for it.

The learner is not tested openly. The most frequent kind of error becomes a focus that the LLM serves
with a natural reason to use the form, and the interface words the model's plain numbers to explain the
step.

```arc42
:::concept
id: concept-adaptation-loop
title: Adaptation Loop
category: behavior
:::
```

## Turn Pipeline

A turn is processed by cancellable stages (`dec-turn-pipeline`). Work that can happen during the
learner's pause happens there. After the end of the turn is confirmed, the reply streams from the LLM
to speech synthesis to playback sentence by sentence. Every stage takes a context, stops when the
learner speaks again and emits a timing event. Stage outputs carry the identity of the turn state
they were computed from, which keeps speculative work possible later.

```arc42
:::concept
id: concept-turn-pipeline
title: Turn Pipeline
category: performance
:::
```

## Event Stream

The core talks to a user interface only through events and commands (`dec-core-seams`), plain data
with a documented, language-neutral encoding, independent of the transport. Persistence follows the
same idea: every operation of the store port takes the user.

```arc42
:::concept
id: concept-event-stream
title: Event Stream and User Scope
category: portability
:::
```

## Language Packs

Everything that depends on a language is data (`qg-i18n`): prompts, evaluation rubric, text
normalization, user-visible texts and the choice of models and voices. The code contains no
user-visible string and no branch on a language. The composition root selects a pack per session.

```arc42
:::concept
id: concept-language-packs
title: Language Packs
category: internationalization
:::
```

## Model Management

Local models and engine libraries are downloaded on first use (`con-local-first`,
`con-no-runtime`). The model manager owns a catalogue with source, size, language and a pinned
checksum, and refuses a file that does not match. Adapters ask the manager for files and never
download anything themselves. Downloads carry no learner data.

```arc42
:::concept
id: concept-model-management
title: Model Management
category: portability
:::
```
