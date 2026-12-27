# Risks and Technical Debt

Ordered by severity. Risks marked with a spike are verified early in the Plan and Code phases.

## Turn Latency Target Missed

All stages of a turn must fit into less than 3 s from the confirmed end of the turn on local
engines. Estimates, not measurements, say that a streaming pipeline can do it; a slower machine or
a slow embedded LLM may not.

```arc42
:::risk
id: risk-latency
title: Turn Latency Target Missed
severity: high
mitigation: Streaming pipeline with timing events per stage (dec-turn-pipeline); early end-to-end measurement spike; capability test that recommends remote engines; speculative start kept possible
:::
```

## Speech Recognition Hides Learner Errors

Speech recognition models tend to correct what they hear toward valid language. The learner's error
can then disappear from the transcript, and verification would pass a wrong sentence.

```arc42
:::risk
id: risk-stt-masks-errors
title: Speech Recognition Hides Learner Errors
severity: high
mitigation: Spike with deliberately wrong input; use word confidences; never prime the recognizer with the expected result; a match is decided by rule and only a near miss by the LLM (dec-llm-judge)
:::
```

## Unreliable Structured LLM Answers

The conversation relies on a structured answer from the LLM: the verdict, the instruction layer
(mother-tongue feedback and scenario), the partner's line and the practice layer (the learner's
sentence with its glosses). The model may also mix up the two speakers. A malformed or wrong answer must not corrupt state or end verification wrongly; the
schema is enforced by grammar-constrained decoding on the server, and the adapter fails visibly
rather than guessing when an answer does not decode. Streaming a structured verdict together
with the reply text, and whether judging and replying are one or two calls, are open.

```arc42
:::risk
id: risk-structured-llm
title: Unreliable Structured LLM Answers
severity: high
mitigation: Defined fallback for malformed answers; machine invariants independent of the LLM (dec-conversation-machine); fake LLM in tests; spike for the call structure and its latency
:::
```

## Lenient Judgement of a Repeat

The LLM judges a repeat that does not match the target. It can accept a sentence with a real error, and
the error then counts as learned.

```arc42
:::risk
id: risk-lenient-judge
title: Lenient Judgement of a Repeat
severity: medium
mitigation: Only near misses reach the judge (dec-llm-judge); the judge sees target and repeat but cannot change the target; evaluate models with test sets of faulty repeats
:::
```

## Native Engines Clash in One Program

Two native machine-learning libraries that both contain the same low-level tensor library can clash
when linked into one program. This concerns the speech recognizer and the embedded LLM.

```arc42
:::risk
id: risk-engine-clash
title: Native Engines Clash in One Program
severity: medium
mitigation: Spike on loading the embedded LLM as a separate library or child process; pinned engine versions; the embedded adapter sits behind the LLM port so the loading technique can change
:::
```

## Embedded Model Too Weak or Too Slow

An embedded LLM that fits a weaker device may judge poorly or answer too slowly for the target
language and the latency goal.

```arc42
:::risk
id: risk-embedded-model
title: Embedded Model Too Weak or Too Slow
severity: medium
mitigation: Evaluate candidate models with test sets of faulty learner sentences; capability test reports per device; remote LLM on explicit opt-in as fallback
:::
```

## Word Timings Unavailable or Inaccurate

Highlighting words in step with the audio needs word timings. Engines may not deliver them, and a
terminal user interface depends on the accuracy of the playback position.

```arc42
:::risk
id: risk-word-timing
title: Word Timings Unavailable or Inaccurate
severity: medium
mitigation: Timing port with several sources (engine, alignment, estimate); spike for accuracy of the playback clock; accept coarser highlighting if needed
:::
```

## Capability Model Misleads the Adaptation

The method that turns judged evidence into proficiency is not final. A wrong estimate makes the
tutor too hard or too easy, and the adaptation loop would work against the learner.

```arc42
:::risk
id: risk-capability-model
title: Capability Model Misleads the Adaptation
severity: medium
mitigation: Slow-moving estimates based on evidence only; the model is a pure module that is replaced without touching others; review with real sessions
:::
```

## Wrong Intent from Natural Speech

The learner redirects only by speaking, and the LLM reports the intent. A wrong intent derails the
conversation.

```arc42
:::risk
id: risk-intent
title: Wrong Intent from Natural Speech
severity: medium
mitigation: Cheap recovery by speaking; conversation never changes capability data from an intent alone; observe in real sessions
:::
```

## Native Build and Platform Debt

Native engines bring a pinned, locally built tool chain, and the first version supports one
platform. Microphone, playback and acceleration are platform specific.

```arc42
:::risk
id: risk-native-build
title: Native Build and Platform Debt
severity: low
mitigation: Pin engine versions; keep platform-specific code in adapters behind ports (con-apple-silicon-first); document the build
:::
```
