# Introduction and Goals

## 1.1 Requirements Overview

talk-to-learn is a voice-first conversational tutor for learning a foreign language. The learner
talks, the system listens, converses, corrects and shows what was said. The product is described in
the README, the features in the development plan; this documentation covers the architecture.

The principles that shape the architecture:

- **The learner directs.** There is no curriculum and there are no fixed lessons. The conversation
  follows what the learner says.
- **Capabilities and an LLM together.** A model of what the learner can do constrains and checks
  what the LLM says. The LLM supplies content and understanding. Deterministic logic holds the rules
  that must hold, such as when the learner is asked to repeat and what. The LLM judges a repeat only
  where a rule cannot.
- **Replaceable engines.** Speech recognition, the LLM and speech synthesis are engines behind
  ports. They run locally by default and remotely only on explicit opt-in.
- **Everything spoken is visible.** What the tutor and the learner say is shown on screen.
- **Languages are data.** Mother tongue and target language are configuration.

Scope of the first version: one user on one machine, one terminal user interface, all engines local.
Out of scope for now: other user interfaces, accounts and authentication, client-server deployment,
and other platforms.

## 1.2 Quality Goals

The top quality goals are performance (latency per conversational turn), portability (packaged
now, client-server later), internationalization (any language pair) and, with lower priority,
extensibility (local and remote models).

See [10-quality-requirements.arc42.md](10-quality-requirements.arc42.md) for the complete
quality catalog with priorities and measurable scenarios.

## 1.3 Stakeholders

| Role | Contact | Expectations |
|------|---------|--------------|
| Learner (first user: the product owner) | — | Natural, low-latency conversation with a partner; understandable correction; privacy of recorded speech |
| Product owner / developer | — | Local-first operation, easily exchangeable engines, a path to client-server later, a clear architecture to extend |
| Remote provider operators | — | Used only on explicit opt-in by the learner |
