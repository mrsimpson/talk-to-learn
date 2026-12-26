# Glossary

Terms with a specific meaning in this architecture.

## Learner

The person who practises. The first user is the product owner.

```arc42
:::glossary-term
id: term-learner
title: Learner
definition: The person who practises the target language by speaking with the tutor.
:::
```

## Tutor

The conversation partner of the learner. It is produced by the conversation, the learner model and
the LLM together, and it is not a separate component.

```arc42
:::glossary-term
id: term-tutor
title: Tutor
definition: The conversation partner as the learner experiences it, produced jointly by the conversation state machine, the learner model and the LLM.
:::
```

## Situation

What the conversation is about at the moment. The learner sets and changes it by speaking; it may be
empty.

```arc42
:::glossary-term
id: term-situation
title: Situation
definition: The current subject or scene of the conversation, chosen and changed by the learner by speaking; may be empty.
:::
```

## Turn

A turn is the unit that the pipeline, the conversation and the timing measurements share.

```arc42
:::glossary-term
id: term-turn
title: Turn
definition: One contribution of the learner, from the start of listening to the confirmed end, followed by the tutor's reply.
:::
```

## Endpointing

Endpointing decides when the system may start working on what the learner said, and it must not cut learners off.

```arc42
:::glossary-term
id: term-endpointing
title: Endpointing
definition: Deciding from voice activity where a sentence and where a turn end, with tolerance for the long pauses of learners.
:::
```

## Capability Model

The capability model is the learner's side of the adaptation.

```arc42
:::glossary-term
id: term-capability-model
title: Capability Model
definition: The pure model of what the learner can do: proficiency per skill, recurring error patterns and known vocabulary, updated only from judged evidence.
:::
```

## Evidence

Evidence is the only thing that may change the capability model.

```arc42
:::glossary-term
id: term-evidence
title: Evidence
definition: A judged observation about the learner's language, for example a verdict on an answer, from which the capability model is updated.
:::
```

## Attempt

The difficulty follows what the learner can say without seeing the sentence.

```arc42
:::glossary-term
id: term-attempt
title: Attempt
definition: The record of a learner's first try at a practice sentence, with its outcome, whether the sentence was shown or had to be recalled, and the difficulty practised.
:::
```

## Cued Sentence

A practice sentence the learner is asked for by its meaning alone, without seeing it.

```arc42
:::glossary-term
id: term-cued-sentence
title: Cued Sentence
definition: A practice sentence the learner sees only in the mother tongue and says in the target language; apart from words not met before, its text stays hidden until the learner has tried or asked for it.
:::
```

## Practice Difficulty

What the tutor adjusts to the learner.

```arc42
:::glossary-term
id: term-practice-difficulty
title: Practice Difficulty
definition: The level and the sentence-length cap at which the tutor makes the practice; not a certified language level.
:::
```

## Verdict and Expected Result

The verdict is part of the structured answer that the conversation relies on.

```arc42
:::glossary-term
id: term-verdict
title: Verdict
definition: The LLM's judgement of a learner answer, delivered together with an expected result and the learner's intent in a structured answer.
:::
```

## Correction Loop

The machine sets the target and leads through the loop; the LLM only judges a near miss.

```arc42
:::glossary-term
id: term-correction-loop
title: Correction Loop
definition: The mode in which the learner repeats an expected result until the repeat matches it by rule or the LLM accepts it as a near miss.
:::
```

## Intent

The learner redirects only by speaking, so the intent comes from the LLM.

```arc42
:::glossary-term
id: term-intent
title: Intent
definition: What the learner wants next, as understood by the LLM from natural speech, for example to continue, to change the situation or to stop.
:::
```

## Effect

Effects are how the pure conversation touches the world.

```arc42
:::glossary-term
id: term-effect
title: Effect
definition: A request that the pure conversation state machine returns, such as asking the LLM or speaking a text; the session executes it and feeds the result back as an input.
:::
```

## Port and Adapter

Ports are the seams that make engines, devices and storage replaceable.

```arc42
:::glossary-term
id: term-port
title: Port
definition: A contract defined by its consumer, in plain data, behind which an engine, device, storage or user interface sits; implemented by one or more adapters.
:::
```

## Engine

Engines are the replaceable workers behind the ports.

```arc42
:::glossary-term
id: term-engine
title: Engine
definition: A component that does speech recognition, language modelling or speech synthesis, run locally by default and remotely only on explicit opt-in.
:::
```

## Adaptation Loop

The adaptation loop keeps the tutor's replies at the learner's level.

```arc42
:::glossary-term
id: term-adaptation-loop
title: Adaptation Loop
definition: The cycle in which the capability model constrains the LLM, a deterministic check compares each reply with the difficulty target, and a reply that does not fit is regenerated a bounded number of times.
:::
```

## Language Pack

Language packs keep language-specific behavior out of the code.

```arc42
:::glossary-term
id: term-language-pack
title: Language Pack
definition: The data that makes the program work for a language: prompts, evaluation rubric, text normalization, user-visible texts and the choice of models and voices.
:::
```

## Event Stream

The event stream is the seam between the core and any user interface.

```arc42
:::glossary-term
id: term-event-stream
title: Event Stream
definition: The plain-data events that the session publishes and the commands it accepts, the only way a user interface talks to the core.
:::
```
