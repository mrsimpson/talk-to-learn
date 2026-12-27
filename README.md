# talk-to-learn

A conversational language-learning application for the terminal. You talk, the tutor talks back,
and everything that is said appears on screen.
The default language pair is **German, learned via English**. The pair is configuration —
`MOTHER_TONGUE` and `TARGET_LANGUAGE` choose it by name or ISO code from English, French, German,
Italian, Spanish and Turkish (see [engine configuration](docs/users/engine-configuration.md)).

**Status:** early code phase. The conversation runs from the source code (`make run`); there is no
packaged release yet. The architecture is in
[docs/architecture/](docs/architecture/) (arc42, with decision records under
[decisions/](docs/architecture/decisions/)).

## How it works

1. **You choose where to go, by speaking.** In English, or simply by starting to speak German, you
   say which situation you want to practise: ordering food, a job interview, small talk. You can
   change direction at any time, again by speaking. There is no menu of lessons.
2. **The tutor plays a person in that situation and speaks German to you.** You also get a
   sentence you can answer with, or you say something of your own. The tutor keeps to your CEFR level
   and to a sentence length you can set. You choose how much it speaks aloud — nothing, its role only
   or everything — and one key switches the mode mid-conversation.
3. **You answer in German, by voice.** Push a key to start; the end of your turn is detected
   automatically and tolerates the long pauses that learners need to think.
4. **Your answer is transcribed and judged in the context of the conversation.** What counts is
   whether the person you talk to would understand you.
5. **A small mistake is corrected in passing:** the reply uses the right form. **If your sentence
   cannot be understood, you get the right one and repeat it.** A repetition that matches
   is accepted by rule; the language model judges only a near miss.
6. **Your capabilities are remembered.** Your level, the words you repeated and the
   expressions you met persist between sessions, and you can look at them at any time.
7. **Everything is visible.** Tutor and learner speech are shown on screen. Highlighting the
   current word is planned.

Speech recognition, the language model and speech synthesis run **locally by default**, and
models are downloaded on first use. Remote services (for example the OpenAI API) are used only if
you explicitly enable them for one engine type.

## How it differs from traditional learning

| | Traditional course or app | talk-to-learn |
|---|---|---|
| Direction | The curriculum decides: unit 3, lesson 2 | You decide, by speaking. The conversation follows you. |
| Content | Fixed texts, dialogues and exercises | Generated for the situation you chose, at your level |
| Practice | Reading, typing, multiple choice, tapping | Speaking and listening in a real conversation |
| Difficulty | The same for everyone in a unit | Your level and sentence length, which you can change |
| Correction | A mark or a score, then on to the next item | The right form comes back in the reply; what cannot be understood you say again before moving on |
| Feedback strictness | Often lenient: "close enough" | What counts is whether you would be understood; a repetition is checked by rule |
| Progress | Units completed, streaks | Your level, your words and the expressions you met |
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
- [The conversation on screen](docs/users/conversation.md): what a turn shows, the keys and the list of
  expressions. [Configure engines](docs/users/engine-configuration.md): languages, level, voices and
  the language model.
- [docs/developers/](docs/developers/): how to build, test and maintain the documentation.
- [docs/architecture/](docs/architecture/): goals, constraints, strategy, building blocks and
  decisions (arc42). Start with `01-introduction-and-goals.arc42.md`.
- [docs/architecture/decisions/](docs/architecture/decisions/): one record per significant
  decision, each with a comparison of alternatives.
