# Deployment View

The first version is one program on one machine. The program contains every building block, in a
single process. Optional neighbours are a local LLM server on the same machine and, only on explicit
opt-in, remote services. A later split into client and server moves the user interface and the
session to different nodes along the event stream (`dec-core-seams`); the building blocks stay the
same.

## Deployment Overview

```arc42
:::diagram
id: deployment-overview
view: deployment
notation: mermaid-architecture
:::
```

```mermaid
architecture-beta
    group dn-learner-machine(server)[Learner machine]
    group dn-local-llm-server(server)[Local LLM server] in dn-learner-machine
    group dn-remote-services(cloud)[Remote services]
    service bb-app(server)[Program] in dn-learner-machine
```

The program talks to the local LLM server on the same machine, and, only where configured, to the
model host and a remote provider in the remote services.

## Learner Machine

A personal computer, Apple Silicon first (`con-apple-silicon-first`). It runs the program as one
process. Microphone, loudspeaker and screen belong to this node. Models, engine libraries and the
learner's data are stored in the program's directories on this machine. Nothing is sent elsewhere
in the default configuration (`con-local-first`).

```arc42
:::deployment-node
id: dn-learner-machine
title: Learner Machine
type: device
hosts: bb-app, bb-redaction, bb-vocabulary-file, bb-learner, bb-conversation, bb-voice, bb-session, bb-models, bb-mic, bb-vad-silero, bb-stt-whispercpp, bb-tts, bb-tts-piper, bb-tts-remote, bb-timing-whisper, bb-playback-mac, bb-llm-tutor, bb-prompting, bb-llm-openai, bb-llm-anthropic, bb-llm-embedded, bb-store-sqlite, bb-tui
:::
```

## Local LLM Server

An optional server on the learner machine that offers an OpenAI-compatible endpoint. It is used
when no embedded LLM is configured. It is not part of the program and is installed by the learner.

```arc42
:::ignore H012 External software that the learner installs; it hosts no building block of this program :::
:::deployment-node
id: dn-local-llm-server
title: Local LLM Server
type: server
parent: dn-learner-machine
:::
```

## Remote Services

Services outside the machine. The model host is used on first use to download files and receives no
learner data. A remote LLM provider and a remote voice provider are used only after explicit opt-in,
each for its engine type, and receive that engine's data (`con-local-first`).

```arc42
:::ignore H012 External services; they host no building block of this program :::
:::deployment-node
id: dn-remote-services
title: Remote Services
type: cloud-region
:::
```
