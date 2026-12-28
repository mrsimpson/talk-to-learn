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

```arc42
:::concept
id: concept-adaptation-loop
title: Adaptation Loop
category: behavior
:::
```

## Turn Pipeline

A turn is processed by cancellable stages (`dec-turn-pipeline`). Work that can happen during the
learner's pause happens there: each sentence is transcribed as soon as it ends. The LLM delivers its
answer in one piece. The voice splits each text into sentences and synthesizes the next one while the
current one plays. Every stage takes a context, stops when the program ends and emits a timing event.

Two parts of the pipeline are planned:

- **Sentence by sentence from the LLM.** The reply streams from the LLM, and each finished sentence goes to
  speech synthesis at once. The first audio then no longer waits for the complete answer.
- **Barge-in.** The learner interrupts the tutor by speaking, and all running stages stop. Until then the
  voice drops what it hears while the tutor speaks. Stage outputs then carry the identity of the turn
  they were computed from, so that outdated ones can be dropped.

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
checksum, and refuses a file that does not match. The block that builds an engine asks the
manager for its files; an engine never downloads anything itself. Downloads carry no learner data.

```arc42
:::concept
id: concept-model-management
title: Model Management
category: portability
:::
```
