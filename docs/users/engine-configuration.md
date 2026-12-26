# Configure engines

By default talk-to-learn runs entirely on your machine: a local language model and the local Piper
voice. You can point the LLM and the voice at stronger or nicer engines — a hosted model or an
OpenAI-compatible server for the conversation, a cloud voice for speech. Everything stays local
until you say otherwise, and every change you make is explicit.

## The two engines you can configure

| Engine | What it does | Default |
|---|---|---|
| **LLM** | Understands you and writes the tutor's replies | a local OpenAI-compatible server |
| **TTS** | Speaks the tutor's replies aloud | local Piper |

Each engine is chosen by a *provider*. The provider decides the defaults — the endpoint, how the
app proves who you are, and the wire format — so you usually set one name and a key, nothing else.

## The variables

Configuration lives in environment variables. They are grouped by a short prefix per engine.

```
MOTHER_TONGUE     the language you speak — an ISO code (de) or a name (German); known: en, fr, de, it, es, tr
TARGET_LANGUAGE   the language you learn; with nothing set the pair is English → German
VOICE_MODE        how much the tutor speaks aloud: silent | conversation | hands-off (default: silent)
LEVEL             the CEFR level the practice is fixed at (A1-C2); empty lets the difficulty follow your answers
MAX_WORDS         the maximum words per practice sentence; empty lets the difficulty follow your answers

LLM_PROVIDER   omlx | litellm | openai | anthropic | local
LLM_ENDPOINT   base URL of the server; the provider supplies the default
LLM_MODEL      the model name the server serves
LLM_KEY        secret; required only for remote providers

TTS_PROVIDER   local | elevenlabs | openai-tts
TTS_COMMAND    the local engine's command (Piper today, Kokoro tomorrow); default: piper
TTS_KEY        secret; required only for remote providers
TTS_VOICE_<CODE>   voice id per language, e.g. TTS_VOICE_DE, TTS_VOICE_ES — one per known code

TUTOR_PROMPT_FILE   the file the tutor's instructions are read from; empty uses the built-in prompt
```

A few rules make the scheme predictable:

- **`<ENGINE>_PROVIDER` selects, `<ENGINE>_KEY` is the secret.** The same shape for both engines.
- **Voices are per language.** `TTS_VOICE_<CODE>` carries the voice id for each language, using the
  uppercase ISO code — one variable per language the app knows (en, de, fr, es, it, tr); a variable
  for an unknown code is never read, so a typo cannot create a voice.
- **The local voice is named by its command, not its brand.** `TTS_PROVIDER=local` says "run a local
  engine", and `TTS_COMMAND` says which one. Piper is today's occupant; Kokoro can take the role
  later without a new provider name.
- **Keys are only for remote providers.** A local engine needs no key and no endpoint.
- **Paths may start with `~`.** It means your home directory, and the app expands it wherever it
  reads a path — from a file, a quoted export, or a flag. `MODELS_DIR=~/models` finds your models
  instead of looking for a folder named `~`.

## The language you learn

The pair is configuration: `MOTHER_TONGUE` is the language you speak, `TARGET_LANGUAGE` the one you
learn. Each takes an **ISO code** (`de`, `es` — case-insensitive) or the **display name**
(`German`, `Spanish`); both land on the same pair. With nothing set, the pair is English → German.
Known: English (en), French (fr), German (de), Italian (it), Spanish (es), Turkish (tr) — an
unknown value fails the run at startup and lists them.

To learn Spanish from German:

```
MOTHER_TONGUE=de
TARGET_LANGUAGE=es
```

The whole app follows the pair: the tutor's prompt anchors it, the microphone listens for both
languages (an utterance in your mother tongue is an interaction, one in the target is practice),
and the verdict carries both. The voices follow it too — every language of the pair needs a voice
(`TTS_VOICE_<CODE>`), and a language without one fails the run at startup, naming the variable to
set. The local engine ships voices for English, German and Spanish; a remote provider takes its own
voice ids.

## Voice modes: how much the tutor speaks

The conversation is text-first: every word the tutor speaks is on screen, and by default nothing
reaches the air. `VOICE_MODE` chooses how much the tutor says aloud:

| Mode | Spoken aloud | On screen |
|---|---|---|
| `silent` (default) | nothing on its own — `s` voices the sentence to say when you ask | everything |
| `conversation` | the role (the scenario narration) and every sentence you shall say | everything |
| `hands-off` | everything — the feedback included | everything |

```
VOICE_MODE=conversation
```

`v` cycles the mode mid-run — silent → conversation → hands-off — and the header shows the current
one, so you can settle into a conversation or put the screen away without restarting. The mode is
configuration like the pair: an unknown value fails the run at startup and lists the known ones,
and a speaking mode with no voices fails too — the modes speak, and a run with nothing to voice
them with is a contradiction. The on-demand `s` key works in every mode.

## The difficulty you practise at

The tutor practises at a level, A1 to C2, and keeps every practice sentence within a word cap. This
is practice difficulty, not a certified CEFR level.

### It follows your answers

With nothing set, the difficulty moves by itself. There are 18 steps, three word caps in each level:
A1 4/5/6, A2 7/8/9, B1 10/11/12, B2 13/15/17, C1 18/20/22, C2 24/26/28. You start at A1 with six
words.

- Only answers you give without the sentence in front of you count: your own sentences, and the ones
  you say [from memory](#saying-a-sentence-from-memory). An answer to a sentence the tutor showed you
  does not count, and neither does a repeat or a question.
- It moves one step at a time, and only between two runs.

A stored pair that is not a step moves to the nearest step of its level. For example, B1 with 6 words
becomes B1 with 10.

### What the panel tells you

The panel beside the conversation (`tab` on a narrow screen) shows the step and one line about it:

| Line | Meaning |
|---|---|
| `getting to know you: 7 of 20 free answers` | Fewer than 20 answers count on this step so far, too few to judge it. |
| `31 of your last 40 free answers were right` | All the answers that count on this step. |
| `fixed by your settings` | `LEVEL` or `MAX_WORDS` is set, so nothing moves. |

A "free answer" is one you gave without the sentence in front of you. The numbers follow each answer,
but the step only changes between two runs. Older answers weigh less when the step is judged, so the
share you read is not exactly what decides it. When a run starts on another step than the last one, the
conversation says so once, for example `practice is now A2, 7 words`.

The step is how hard the practice is made. It is not a certificate and not a measure of your CEFR
level.

### What you tend to get wrong

When the same kind of form has gone wrong at least three times among your last 30 errors (word order,
agreement, verb forms, noun forms, or small words such as articles and prepositions), the tutor is
asked to give you a natural reason to use it. It does not announce it and does not set exercises. This
also works with your own prompt file and with a fixed difficulty, and is chosen once when a run starts.

### Saying a sentence from memory

When you already know most of the words of the next sentence (80 percent), the tutor does not give it
to you. You see its meaning in your mother tongue, marked with `?`, and say it in the language you are
learning. Any correct wording with the same meaning is accepted. After your answer you see the sentence
the tutor had in mind.

A word of that sentence you have not used yet is given to you under the meaning, as `new: Tee`. The
tutor does not read it aloud, and your answer counts as usual.

- `s` shows the sentence early, and voices it if you have voices. Your answer then does not count
  toward the difficulty.
- `l` repeats the meaning. A speaking voice mode reads the meaning aloud, not the sentence.
- A question such as "how do I say coffee?" keeps the sentence hidden, but your next answer does not
  count.

A sentence with many new words is shown as before, and so is every sentence you have to repeat after a
correction. Words become known when you use them in a correct answer, so early in a language most
sentences are shown. There is no setting that switches this off.

If you use your own prompt file (`TUTOR_PROMPT_FILE`), tell it not to write the next sentence into its
feedback or scenario. A sentence that appears there is shown instead of hidden.

### Fixing it yourself

```
LEVEL=B2
MAX_WORDS=10
```

While either variable is set, the difficulty does not move. What you do not set stays as it was (A1
and six words on the first run). Remove both and it follows your answers again, from the step nearest
to what you practised last. The `-level` and `-max-words` flags override the variables for a single
run. An unknown level code fails the run at startup, and a non-numeric `MAX_WORDS` does too. Each
language has its own difficulty: a B2 French one and an A1 German one coexist.

## Where the variables live: `.env` and `.env.local`

You do not have to export variables by hand. The app reads two files, both gitignored:

- **`.env`** — your stable setup: provider choices, endpoints, models, keys.
- **`.env.local`** — machine-specific overrides and experiments. It wins over `.env`. This is where
  `MODELS_DIR` lives (it differs per machine) and where you try a voice for an afternoon.

A key set **twice in one file** fails the run at startup, naming the file and the key — the files
carry one value each, and a duplicate is a contradiction, never a preference. The same key in both
files is not a duplicate: `.env.local` wins, as below.

Neither file is written from scratch by you: the app can emit a starter `.env.example` (committed,
no secrets) that you copy to `.env` and fill in.

### What wins when

The same setting can come from several places. The strongest wins:

```
flags  >  real environment  >  .env.local  >  .env  >  defaults
```

- **Flags** win for one-off experiments (`-llm-model gpt-4o` for an afternoon).
- **Real environment variables** win over both files, so an `export` or a CI secret always applies
  and nothing is trapped in a file.
- **`.env.local`** overrides `.env` — the local layer is the more specific one.
- **`.env`** carries the persistent setup.
- **Defaults** are the local engines: zero configuration, zero network.

The files load into this app's process only. A variable you set in your shell is never overwritten
by a file — the loader fills what is unset, it does not clobber what is set.

## Remote engines are opt-in, and you are told

A remote engine is active only when the provider names it **and** a key is present. On first use the
run prints a one-line notice naming what will leave the machine — the endpoint and the engine type,
never the key.

- A remote provider with no key **fails visibly**; it does not silently fall back to a local engine.
- Local engines print no notice.
- Keys never appear in flags, logs, or the on-screen panel. The panel names providers, not
  credentials.

## Using a stronger model or a better voice

A few common setups:

- **A hosted model (OpenAI).** Set `LLM_PROVIDER=openai`, `LLM_MODEL` to the model you want, and
  `LLM_KEY` to your OpenAI key.
- **Anthropic.** Set `LLM_PROVIDER=anthropic` and `LLM_KEY` to your Anthropic key. Anthropic is
  spoken to natively, through its own adapter.
- **A local or self-hosted server (Ollama, LM Studio, oMLX, a litellm proxy).** These are
  OpenAI-compatible, so set `LLM_PROVIDER` to the matching name and `LLM_ENDPOINT` if it is not the
  default. oMLX and loopback servers may run without a key.
- **A cloud voice.** Set `TTS_PROVIDER=elevenlabs` (or `openai-tts`) and `TTS_KEY`, then give a
  voice per language with `TTS_VOICE_<CODE>` — for a German→Spanish pair, `TTS_VOICE_DE` and
  `TTS_VOICE_ES`.

A language of your pair without a voice fails the run at startup, naming the language and the
variable to set — the app never starts a session it cannot voice.

## Tuning the tutor's behaviour

The conversation is driven by a set of instructions — the tutor's prompt — that the app ships with.
If the tutor asks questions that don't suit or teaches in a way that misses the mark, you can
rewrite those instructions yourself instead of waiting for a code change.

Point `TUTOR_PROMPT_FILE` at a file holding the prompt you want; a leading `~` is expanded:

```
TUTOR_PROMPT_FILE=~/tutor.md
```

The simplest start is to copy the app's own default — the very template it renders when you set
nothing — and edit it:

```
cp app/llmtutor/shared/tutor.md ~/tutor.md
```

**The file is the whole prompt.** What you write — after placeholders are filled — is exactly what
the model sees. No hidden instructions are appended and nothing is silently repaired. Your answer is
still guaranteed to be a valid, machine-readable verdict, because the response format is enforced by
the grammar; what the tutor *says* and *does* is yours to shape.

**Placeholders** the app fills on every turn:

| Placeholder | Carries |
|---|---|
| `{{mother_tongue}}`, `{{target_language}}` | the language names (English, German) |
| `{{mother_tongue_code}}`, `{{target_language_code}}` | the ISO codes (en, de) that key the bilingual fields |
| `{{difficulty}}` | the learner's level and sentence cap — empty when there is none |
| `{{regeneration}}` | the rejected sentence the model must replace — empty except when regenerating |

The learned vocabulary is not among them. It used to ride `{{difficulty}}` ("prefer these words…")
and grew without bound; the app now writes it to a file beside the database instead — regenerated
on every run and after every demonstrated repeat — so `{{difficulty}}` carries the level and the
cap only. The file is **per target language** (`vocabulary-de.md`, `vocabulary-es.md`, …), because
the words you demonstrate in one language are not the words you know in another: switching the pair
never overwrites the other language's list, and each language's vocabulary and difficulty start
clean and persist on their own.

Keep the example's descriptions of `utterance`, `verdict`, `verdict_category`, `guidance` and
`translation`: the machine reads those fields, and the example shows where each belongs. If you copied
the prompt before `utterance` and `verdict_category` existed, copy their descriptions into your file.
Without them the model has to guess both, and your difficulty follows those guesses.

**A typo'd placeholder fails the run** — the app names the unknown token and lists the known set at
startup rather than send literal braces to the model. With `TUTOR_PROMPT_FILE` empty or unset, the
built-in prompt is used.

## Renamed variables

The earlier variable names are folded into this scheme. If you exported the old names, update them:

| Old | New |
|---|---|
| `TALK_TO_LEARN_PIPER` | `TTS_COMMAND` |
| `TALK_TO_LEARN_MODELS` | `MODELS_DIR` |
| `TALK_TO_LEARN_MIC_COMMAND` | `MIC_COMMAND` |

## How this is put together

The configuration is a plan the app executes, not wiring baked into the program: you name the
providers, and the composition root — the only code that knows the adapters exist — turns that plan
into a running engine. The core never sees a provider name, which is what lets engines be swapped
without touching the conversation logic. The full design, including how a new provider is added and
what a defect looks like, is in the
[engine-configuration design doc](https://github.com/mrsimpson/talk-to-learn/blob/main/.vibe/docs/design-engine-configuration.md).