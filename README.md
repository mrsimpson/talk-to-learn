# talk-to-learn

A conversational language-learning application for the terminal. You talk, the tutor talks back,
and everything that is said appears on screen with each word highlighted as it is spoken.
The default language pair is **German, learned via English**. The pair is configuration —
`MOTHER_TONGUE` and `TARGET_LANGUAGE` choose it by name or ISO code from English, French, German,
Italian, Spanish and Turkish (see [engine configuration](docs/users/engine-configuration.md)).

**Status:** architecture phase. Nothing is implemented yet. The architecture is in
[docs/architecture/](docs/architecture/) (arc42, with decision records under
[decisions/](docs/architecture/decisions/)).

## How it works

1. **You choose where to go, by speaking.** In English, or simply by starting to speak German, you
   say which situation you want to practise: ordering food, a job interview, small talk. You can
   change direction at any time, again by speaking. There is no menu of lessons.
2. **The tutor plays a person in that situation and speaks German to you.** You
   also get a sentence you can answer with, or you say something of your own. The tutor
   adapts to what you can do now: your CEFR level, the vocabulary you already know, the mistakes you
   keep making. Its sentences are slightly above your level, not far beyond it. You choose how much
   it speaks aloud — its role only, with your sentence on request, or everything — and one key
   switches the mode mid-conversation.
3. **You answer in German, by voice.** Push a key to start; the end of your turn is detected
   automatically and tolerates the long pauses that learners need to think.
4. **Your answer is transcribed and judged in the context of the conversation.** What counts is
   whether the person you talk to would understand you.
5. **A small mistake is corrected in passing:** the reply uses the right form. **If your sentence
   cannot be understood, you get the right one and repeat it.** The loop ends only when
   what you say matches the corrected sentence. A deterministic comparison of the transcript with
   the target decides this, not the tutor's goodwill. Keys let you say it again or listen again.
6. **Your capabilities are remembered.** Level, recurring errors and vocabulary persist between
   sessions and shape the next conversation. The expressions you met are kept too: `+` explains the
   current sentences, `#` lists them all.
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
| Correction | A mark or a score, then on to the next item | The right form comes back in the reply; what cannot be understood you say again before moving on |
| Feedback strictness | Often lenient: "close enough" | Never praise for its own sake; the right form comes back in the reply, and a repetition is checked by rule |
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

## Documentation

- The documentation site: <https://mrsimpson.github.io/talk-to-learn/>.
- [docs/developers/](docs/developers/): how to build, test and maintain the documentation.
- [docs/architecture/](docs/architecture/): goals, constraints, strategy, building blocks and
  decisions (arc42). Start with `01-introduction-and-goals.arc42.md`.
- [docs/architecture/decisions/](docs/architecture/decisions/): one record per significant
  decision, each with a comparison of alternatives.
