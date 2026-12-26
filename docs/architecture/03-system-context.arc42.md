# System Scope and Context

talk-to-learn is one program on the learner's machine. The learner speaks and listens, and uses the
keyboard for a few commands. The program downloads models from a model
host on first use. For the LLM it talks to a local server with an OpenAI-compatible endpoint. Only on
explicit opt-in, and separately for each engine type, it uses a remote LLM provider or a remote voice
provider.

## Learner

The only human user. The learner speaks into the microphone, hears the tutor through the loudspeaker
and reads the screen. The keyboard serves only a few commands that manage the correction loop and
the program; the learner steers the conversation by speaking. Data flowing in: the learner's speech.
Data flowing out: the tutor's speech and the transcript with highlighted words.

```arc42
:::actor
id: actor-learner
title: Learner
type: person
description: Speaks, hears the tutor, reads the screen, uses a few keys for commands
requires: if-terminal
:::
```

## Model Host

A public host from which models and engine libraries are downloaded on first use, for example
Hugging Face or a release page. It receives only download requests, no learner data.

```arc42
:::actor
id: actor-model-host
title: Model Host
type: system
description: Serves model files and engine libraries; checksums are pinned in the catalogue
requires: if-models
:::
```

## Local LLM Server

A server on the learner's machine that offers an OpenAI-compatible endpoint, for example Ollama or
LM Studio. It is used when no embedded model is configured.

```arc42
:::actor
id: actor-llm-server
title: Local LLM Server
type: system
description: Local OpenAI-compatible endpoint for chat requests
requires: if-openai-api
:::
```

## Remote LLM Provider

A remote language model, reached through an OpenAI-compatible endpoint (OpenAI, a litellm proxy) or
through the Anthropic API. It is used only after the learner has named it and given its key. It then
receives the text of the conversation, including the learner's transcripts, but no audio.

```arc42
:::actor
id: actor-remote-provider
title: Remote LLM Provider (Opt-In)
type: system
description: Remote language model, active only on explicit opt-in; receives the conversation text
requires: if-openai-api, if-anthropic-api
:::
```

## Remote Voice Provider

A remote speech synthesis service such as ElevenLabs or OpenAI. The learner enables it independently
of the LLM. It receives the texts that the tutor speaks, not what the learner said.

```arc42
:::actor
id: actor-remote-voice
title: Remote Voice Provider (Opt-In)
type: system
description: Remote speech synthesis, active only on explicit opt-in; receives the tutor's texts
requires: if-remote-tts-api
:::
```

## Context Diagram

```arc42
:::diagram
id: context-overview
view: context
notation: mermaid
aliases: actor_learner=actor-learner, actor_model_host=actor-model-host, actor_llm_server=actor-llm-server, actor_remote_provider=actor-remote-provider, actor_remote_voice=actor-remote-voice, bb_app=bb-app, bb_models=bb-models, bb_llm_openai=bb-llm-openai, bb_llm_anthropic=bb-llm-anthropic, bb_tts_remote=bb-tts-remote
:::
```

```mermaid
flowchart LR
    actor_learner([Learner])
    actor_model_host([Model host])
    actor_llm_server([Local LLM server])
    actor_remote_provider([Remote LLM provider])
    actor_remote_voice([Remote voice provider])
    subgraph program [talk-to-learn]
        bb_app[Program]
        bb_models[Model manager]
        bb_llm_openai[LLM OpenAI-compatible]
        bb_llm_anthropic[LLM Anthropic]
        bb_tts_remote[Remote TTS]
    end
    actor_learner -->|if-terminal| bb_app
    actor_model_host -->|if-models| bb_models
    actor_llm_server -->|if-openai-api| bb_llm_openai
    actor_remote_provider -->|if-openai-api| bb_llm_openai
    actor_remote_provider -->|if-anthropic-api| bb_llm_anthropic
    actor_remote_voice -->|if-remote-tts-api| bb_tts_remote
```
