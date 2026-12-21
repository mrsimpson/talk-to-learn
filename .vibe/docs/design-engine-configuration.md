# Engine Configuration

Status: accepted (2026-12-21, user review). The user-facing reference is
[docs/users/engine-configuration.md](../../docs/users/engine-configuration.md); this document keeps
the design rationale.

Designs **how** engines are configured — which provider backs the LLM and the TTS, how local and
remote are told apart, how a provider is added. The *what and why* (the port-and-adapter pattern, the
local-first constraint, the building blocks) live in ADR 0004, chapter 5 and `design.md`; this
document adds the configuration rules on top and duplicates none of it.

## Core principles

1. **Configuration is a plan, not wiring.** The learner declares which provider backs each engine;
   the composition root is the only code that knows adapters exist and turns the plan into a wired
   engine. The core never sees a provider name.
2. **Local is the default; remote is never.** With no configuration the app runs local engines (an
   Ollama-class LLM server, piper). A remote engine requires an explicit provider choice *and* a key
   — the `qs-remote-opt-in` promise, made real.
3. **A provider is a profile, not a URL.** "OpenAI-compatible" is a promise about the request body,
   not about authentication. The provider name selects a profile that bundles the things that
   actually vary — the wire protocol (OpenAI-compatible, or a vendor's own), the endpoint (where),
   and the auth scheme (how you prove you may call it). A provider whose body is not OpenAI-shaped
   — Anthropic is the first — gets its own adapter behind the same port; the port is what stays one,
   not the wire format. Auth is a property of the profile, with a standard default and an escape hatch.
4. **Secrets live only in the environment.** Keys arrive through environment variables — optionally
   from a gitignored `.env` — never through flags, never logged, never shown in the panel. The panel
   names providers, not credentials.
5. **Engines are chosen per engine type; voices per language within the chosen engine.** One TTS
   provider serves the whole run, and each language maps to a voice that provider offers; a language
   it cannot voice falls back to the local engine, visibly.
6. **Network lives only inside an adapter marked remote.** The standing rule — it is what makes the
   opt-in honest.

## The configuration model

Two records, **LLM** and **TTS**. Each is a provider selection plus the fields that provider needs:

- **LLM** — provider, endpoint, model, key. The profile supplies the wire protocol, the default
  endpoint and the auth scheme.
- **TTS** — provider (the engine's *kind*), command (local engines), key (remote engines), and a
  voice per language.

Which fields matter follows the engine's kind:

- **Local engines** run as a process: the provider is `local` and `TTS_COMMAND` is the engine
  (piper today, kokoro tomorrow — the app runs whatever the command points at and reads audio back).
- **Remote engines** (elevenlabs, openai-tts, kokoro-hosted) take an endpoint and a key; no command.

## Naming conventions

- **Prefix groups.** One short prefix per record (`LLM_`, `TTS_`); the field is the suffix. `.env`
  loads into this app's process only, so there is nothing to collide with and no application prefix.
- **Role, not instance.** A variable names the role (`TTS_COMMAND` — the command that runs the local
  speech engine), never the incumbent (`TTS_PIPER_BINARY`). The provider enum follows the same rule:
  `TTS_PROVIDER=local` names the *kind* of engine, and `TTS_COMMAND` names the engine — so piper and
  kokoro are not two provider values, and a new local engine needs no new value at all.
- **Selectors and secrets are uniform.** `<ENGINE>_PROVIDER` selects, `<ENGINE>_KEY` is the secret,
  `<ENGINE>_VOICE_<LANG>` carries a per-language voice (uppercase ISO code).

The agreed schema:

```
LLM_PROVIDER   omlx | litellm | openai | anthropic | local
LLM_ENDPOINT   base URL of the server; the profile supplies the default
LLM_MODEL      the model name the server serves
LLM_KEY        secret; required only for remote providers

TTS_PROVIDER   local | elevenlabs | openai-tts
TTS_COMMAND    the local engine's command (piper today, kokoro tomorrow); default: piper
TTS_KEY        secret; required only for remote providers
TTS_VOICE_DE   voice id for German
TTS_VOICE_EN   voice id for English
```

The existing variables are renamed into the scheme: the piper binary override becomes `TTS_COMMAND`,
the model directory becomes `MODELS_DIR`, the recorder command becomes `MIC_COMMAND`.

## The `.env` surface

Two gitignored files, the standard convention (Next.js, Vite, Rails, dotenv):

- **`.env`** — the stable setup: provider choices, endpoints, models, keys. The file you edit when
  you change your mind about the configuration.
- **`.env.local`** — machine-specific overrides and experiments. Never committed; takes precedence
  over `.env`. Where `MODELS_DIR` lives (it differs per machine), where you try a different voice,
  where you test a provider for an afternoon without disturbing the stable setup.

Neither is written by hand from scratch: the app may emit a starter `.env.example` (committed, no
secrets) that you copy to `.env` and fill in.

**Precedence, strongest first:**

```
flags  >  real environment  >  .env.local  >  .env  >  defaults
```

- **Flags** win for one-off experiments (`-llm-model gpt-4o` for an afternoon).
- **Real environment variables** win over both files — an `export` or a CI secret overrides anything
  on disk, so nothing is trapped in a file.
- **`.env.local`** overrides `.env` — the local layer is always the more specific one.
- **`.env`** carries the persistent setup.
- **Defaults** are the local engines: zero configuration, zero network.

The files load into this app's process only; a variable set in the shell is never clobbered by a
file (the loader fills what is unset, it does not overwrite what is set). Both files are gitignored;
the app warns if either is tracked, and refuses to print either.

## Opt-in and privacy

A remote engine is active only when the provider names it **and** a key is present. On first use the
run prints a one-line notice naming what will leave the machine — the endpoint and the engine type,
never the key. A remote provider with no key fails visibly rather than silently falling back to a
local engine. Local engines print no notice.

## How to add a provider

1. Decide the wire protocol. If the provider speaks a protocol an adapter already implements, add a
   profile for it — no new adapter. If it speaks its own (Anthropic's Messages API is not
   OpenAI-shaped), write a new adapter that implements the engine's existing port: a remote TTS
   adapter implements the same synthesis port piper does, and an Anthropic adapter implements the
   same LLM port the OpenAI-compatible client does.
2. Declare the languages it can voice (TTS) and whether it is remote (both).
3. Add its profile: the wire protocol, the default endpoint and the auth scheme (LLM), or the voice
   defaults (TTS).
4. Register it in the composition root's factory.

No other code changes. A provider that cannot voice a language declares so, and the fallback covers
it.

## What a defect looks like

- A network call outside an adapter marked remote.
- A key in a flag, a log line, or the config panel.
- A remote engine reachable by default, or a missing key silently ignored.
- A variable named after an instance where the role fits.
- Provider knowledge leaking into the core, or the root's factory spreading beyond the root.
- A per-language *provider* selection creeping back in after the global-provider decision.
- A second wire protocol folded into an adapter that speaks the first: each protocol is its own
  adapter, behind the shared port.

## Known debt and implementation notes

- **Kokoro has no German voices.** German falls back to the local engine (piper) until a German
  voice exists; the fallback is visible, not silent.
- **The `custom` LLM profile** — an explicit auth-header override for unknown OpenAI-compatible
  servers — is the designed escape hatch for principle 3. It is deferred until a real server needs
  it, so the profile table stays small.
- **Anthropic is reached natively**, through its own adapter behind the LLM port — its Messages API
  is not OpenAI-shaped, so it is a second wire protocol, not a profile of the first. litellm stays
  available as an OpenAI-compatible option for those who prefer a proxy.
- **The renames break setups that export the old `TALK_TO_LEARN_*` names.** Whether the loader honours
  the old names as deprecated aliases for one release, or cuts over cleanly, is decided at
  implementation.