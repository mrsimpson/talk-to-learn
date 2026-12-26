# 8. Describe engines as provider profiles with one adapter per wire protocol

Date: 2026-12-21

## Status

Accepted

Extends [record 4](0004-engine-ports-with-local-and-remote-adapters.md), which puts every engine
behind a port. It replaces one statement of that record: that a single generic HTTP adapter serves
all remote LLM providers.

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision
`dec-provider-profiles`.

## Context

The learner wants stronger language models and better voices than the local engines offer. The
providers differ in more than their address: Anthropic's Messages API is not OpenAI-compatible, and
speech providers have interfaces of their own. "OpenAI-compatible" describes the body of a request,
not how a client proves who it is.

Remote engines must stay an explicit choice per engine type (`con-local-first`).

Alternatives considered:

- **A. One adapter, proxy for the rest.** The program speaks the OpenAI-compatible protocol only. A
  proxy such as litellm translates for other providers.
- **B. Provider profiles, one adapter per wire protocol.** The learner names a provider. Its profile
  holds protocol, endpoint and whether it is remote. A factory per engine type picks the adapter.

## Decision matrix (Pugh)

Three-point scale against the datum B: **+1** better, **0** same, **-1** worse. Weights 1 to 3.

| Criterion | Weight | A Proxy | B Profiles (datum) |
|---|:-:|:-:|:-:|
| C1 Installation without extra server processes (`qs-packaged-install`) | 3 | -1 | 0 |
| C2 Schema-bound answers from each provider (`risk-structured-llm`) | 2 | 0 | 0 |
| C3 Replace or add an engine (`qs-replace-engine`) | 2 | 0 | 0 |
| C4 Little code to maintain | 2 | +1 | 0 |
| C5 Remote speech as well as LLM | 2 | -1 | 0 |
| **Sum, unweighted** | | **-1** | **0** |
| **Sum, weighted** | | **-3** | **0** |

The scores are the architect's judgement, not benchmarks. The proxy stays available as one more
OpenAI-compatible provider.

## Decision

1. **A provider is a profile**: wire protocol, default endpoint, and local or remote. Only the
   composition root knows profiles; the core never sees a provider name.
2. **One adapter per wire protocol**, all behind the unchanged port of their engine type. Code that
   does not depend on the protocol (prompts, answer schema, extraction of the answer) is shared.
3. **A factory per engine type** builds the adapter. The composition root imports the factories and
   no adapter.
4. **A remote provider needs its name and a key.** Without the key the run stops at the start; it
   never falls back to another engine. The run names the endpoint and the engine type that leave the
   machine, never the key.
5. **One provider per engine type and run.** Voices are chosen per language within it. A language of
   the pair without a voice stops the run at the start.

## Consequences

Positive:

- A provider with a known protocol is a new profile. A new protocol is a new adapter. Neither touches
  the core.
- LLM and speech opt in separately: a remote voice does not make the LLM remote (`qs-remote-opt-in`).

Negative:

- Each protocol adds an adapter that must follow the changes of its provider.
- What leaves the machine differs per engine type: for the LLM the conversation with the learner's
  transcripts, for speech the texts of the tutor. The learner's audio never leaves it, because speech
  recognition has a local adapter only.
- Whether an engine is remote is a property of the profile, not of the address. A local profile that
  is pointed at a remote address gives no notice and needs no key. OPEN: derive it from the address.

Revisit this decision if two adapters of one engine type begin to differ in behavior, not only in
protocol.
