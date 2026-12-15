# Architecture Constraints

## Local First, Remote Only on Opt-In

Learner speech and text stay on the learner's machine by default. A remote engine (for example
through the OpenAI API or a litellm proxy) is used only when the learner enables it explicitly,
per engine type. Downloading a model on first use is allowed because it carries no learner data.
Origin: the product owner. Impact: every engine type needs a local adapter, and no code path may
reach the network outside a remote adapter.

```arc42
:::constraint
id: con-local-first
title: Local First, Remote Only on Opt-In
category: organizational
source: Product owner
:::
```

## No Language Runtime to Install

The packaged application must not require the learner to install a programming-language runtime,
a virtual environment or a package manager. Python packaging and dependency management are
explicitly unwanted. Origin: the product owner. Impact: engines are linked into the program or
loaded as libraries and models that the application downloads itself.

```arc42
:::constraint
id: con-no-runtime
title: No Language Runtime to Install
category: technical
source: Product owner
:::
```

## One User on One Machine First

The first version serves one user on one machine. Multi-user operation, accounts and client-server
deployment come later. Impact: no authentication in the first version, but every stored record and
every repository call carries the user, so that the later step does not change the core.

```arc42
:::constraint
id: con-single-user-first
title: One User on One Machine First
category: organizational
source: Product owner
:::
```

## Apple Silicon First

The first version runs on macOS with Apple Silicon (Metal acceleration). Other platforms come
later. Origin: the product owner. Impact: platform-specific parts (microphone capture, audio
playback, GPU acceleration of engines) sit behind ports in their own adapters, so that other
platforms add adapters and change nothing else.

```arc42
:::constraint
id: con-apple-silicon-first
title: Apple Silicon First
category: technical
source: Product owner
:::
```

## Architecture Documented in arc42 with Records

The architecture is documented with arc42 in `docs/architecture/`, checked by the arc42 CLI in a
pinned version. Each significant decision is a Nygard-style record under `decisions/` with a
three-point Pugh matrix where real alternatives exist, linked from chapter 9. Code organization
rules live in the design document, not here. Origin: the product owner.

```arc42
:::ignore H006 A documentation convention, it drives no architecture decision :::
:::constraint
id: con-documentation
title: Architecture Documented in arc42 with Records
category: convention
source: Product owner
:::
```
