# talk-to-learn

A conversational language-learning application for the terminal. You talk, the tutor talks back,
and everything that is said appears on screen with each word highlighted as it is spoken.
The first language pair is **German, learned via English**.

**Status:** architecture phase. Nothing is implemented yet. The architecture is in
[docs/architecture/](docs/architecture/) (arc42, with decision records under
[decisions/](docs/architecture/decisions/)).

## How it works

1. **You choose where to go, by speaking.** In English, or simply by starting to speak German, you
   say which situation you want to practise: ordering food, a job interview, small talk. You can
   change direction at any time, again by speaking. There is no menu of lessons.
2. **The tutor answers in German, by voice.** It adapts to what you can do now: your CEFR level,
   the vocabulary you already know, the mistakes you keep making. Its sentences are slightly above
   your level, not far beyond it.
3. **You answer in German, by voice.** Push a key to start; the end of your turn is detected
   automatically and tolerates the long pauses that learners need to think.
4. **Your answer is transcribed and judged strictly.** Grammar, word choice and meaning are
   checked in the context of the conversation.
5. **If something is wrong, the tutor corrects you and you repeat it.** The loop ends only when
   what you say matches the corrected sentence. A deterministic comparison of the transcript with
   the target decides this, not the tutor's goodwill. Keys let you say it again or listen again.
6. **Your capabilities are remembered.** Level, recurring errors and vocabulary persist between
   sessions and shape the next conversation.
7. **Everything is visible.** Tutor and learner speech are shown on screen, with the current word
   highlighted. Syllable-level highlighting is planned.

Speech recognition, the language model and speech synthesis run **locally by default**, and
models are downloaded on first use. Remote services (for example the OpenAI API) are used only if
you explicitly enable them for one engine type.

## How it differs from traditional learning

| | Traditional course or app | talk-to-learn |
|---|---|---|
| Direction | The curriculum decides: unit 3, lesson 2 | You decide, by speaking. The conversation follows you. |
| Content | Fixed texts, dialogues and exercises | Generated for the situation you chose, at your level |
| Practice | Reading, typing, multiple choice, tapping | Speaking and listening in a real conversation |
| Difficulty | The same for everyone in a unit | Matched to your measured capabilities, continuously |
| Correction | A mark or a score, then on to the next item | The tutor explains the error and you say it correctly before moving on |
| Feedback strictness | Often lenient: "close enough" | Strict on grammar and word choice, with a deterministic check of your repetition |
| Progress | Units completed, streaks | A capability profile: level, error patterns, vocabulary |
| Privacy | Your recordings go to a provider | Local by default; remote only on explicit opt-in |
| Pauses | Not an issue in typing | The turn does not end while you are still thinking |

The idea is closer to talking with a patient conversation partner who knows exactly what you can
and cannot do yet, than to working through a course.

## Under the hood, in one paragraph

A small deterministic state machine runs the conversation and guards the rules that must hold
(the correction loop, the capability record). The language model supplies the content and
understands what you want. A model of your capabilities tells the model what is appropriate and
checks that its replies are not too hard. Speech engines, the language model and the storage are
replaceable parts behind clear contracts, so the program can later be split into client and
server, or switch engines and languages, without changing the core.

## Development

Needs Go and Node.js (Node only runs the pinned arc42 CLI).

```sh
make hooks      # install the pre-commit hook once per clone
make build      # build ./app into bin/
make check      # lint and tests
make arch       # architecture documents (arc42, strict) and the architecture test
```

The pre-commit hook runs `make pre-commit`: gofmt and `go vet` (and golangci-lint if installed), the
strict arc42 validation of `docs/architecture/`, and all tests, including the architecture test that
checks the code against the building blocks of chapter 5. Skip it once with `git commit --no-verify`.
The hook checks the working tree, and the arc42 path check resolves only files that git tracks, so
stage new files first.

## Documentation

- [docs/architecture/](docs/architecture/): goals, constraints, strategy, building blocks and
  decisions (arc42). Start with `01-introduction-and-goals.arc42.md`.
- [docs/architecture/decisions/](docs/architecture/decisions/): one record per significant
  decision, each with a comparison of alternatives.
