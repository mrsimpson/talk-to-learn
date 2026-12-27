# Learner Progression

Status: agreed with the product owner on 2026-12-27; step 1 is built, and of step 3 the list of expressions.
It replaces the brief of 2026-12-26, in which the program moved the difficulty by itself. That version
is on the branch `claude/learner-progression` and is not merged. Its proposed decision record is not
taken over; a new one is written when step 2 is built.

Numbers marked * are judgement, not research.

## Goal

The learner understands what somebody says in a situation and answers in their own words.

Before step 1 the program practised something else: the learner read a sentence aloud, and everything
around it was in the mother tongue. Nobody spoke the target language to them.

## Principles

1. **A conversation, not a series of sentences.** The tutor plays a person who speaks the target
   language. The learner shows by a fitting answer that they understood.
2. **The program observes and suggests, the learner decides.** Nothing gets harder or easier by itself.
3. **Help is there when asked for**, in small steps, and never on screen unasked.
4. **Correction inside the conversation.** The partner uses the right form in the reply. Repeating a
   sentence is for errors that prevent understanding or keep coming back.
5. **Expressions, not single words.** "einen Tee" is learned with its article and its form. No
   dictionary and no base forms are needed for that.

## Three controls

| Control | Easier | Harder |
|---|---|---|
| Language | A1 | C2 |
| Sentence length | short | long |
| Support | repeat, then build from parts | answer freely |

- The learner changes them at any time, by key or by saying so. The values are stored per target
  language.
- The support control sets how a turn starts. Help for a single sentence never changes it.

## Suggestions

- The program decides from the recorded answers when a suggestion is due. The LLM only words it.
- One control at a time: first less support, then longer sentences, then harder language.
- In both directions, at the end of a scene, never in the middle of one.
- After a "no" the same suggestion rests for some scenes*.

## Help in a turn

Hear it again; see the text; see the parts with their meaning; get an idea of what to say; get one or
two expressions for it; see a whole sentence.

## Vocabulary

A store of expressions the learner can look at: the expression, its meaning, the situations it was used
in, and whether with help or without. The LLM already sends such parts with every sentence.

- An expression is learned when it was used without help in another situation than the first one.
- The learner can mark an expression to practise again.
- To bring one back, two or three* of them go into a request, so that the LLM creates a situation for
  them. The full list stays out of the prompt, as decided on 2026-12-22.
- The LLM cuts sentences differently each time. So the program names the stored expressions and the LLM
  says which of them the learner used.

Built: every part of the learner's suggested sentences is stored per user and target language, and the key `#`
lists them with their meaning and how often they were met. Not built: the situation, the help marker,
the mark to practise again, the return.

## Who does what

| | |
|---|---|
| LLM | the situation, the partner, language that fits the controls, whether an answer was understood and correct, the parts |
| Program | what help was needed, what goes wrong again and again, the store of expressions, when to suggest |
| Learner | the three controls, what to practise again |

## Steps

1. **The partner.** The built-in prompt makes the tutor a person in the situation. After the partner's line
   the learner gets a sentence they can answer with, and may say something else. The key `+` shows the
   parts of this sentence and the meaning of the partner's line. See the trial below.
2. **Controls and suggestions.** Reuses from the unmerged branch: the record of attempts, the success
   rate as the trigger of a suggestion, the focus on a frequent error, the hidden sentence. Not reused:
   the automatic change of difficulty and the rule that 80 % known words hide a sentence.
3. **Vocabulary**: help marker, situations and the return of expressions, on top of the list.

## The trial

It answers three questions before the controls are built: does it feel like a conversation, does the
model stay in its role, and are the parts usable?

1. Leave `TUTOR_PROMPT_FILE` empty. The panel (Tab) must show "conversation partner (built-in)".
2. Start with a situation in your mother tongue ("I am in a café") and answer the partner freely.
3. Press `+` with an empty input line to see the parts of your sentence and what the partner
   said, and again to hide both. Press `#` for the list of all expressions, and again to return.
4. Ask for help in your mother tongue ("what can I say?").

Watch for: a partner who praises, explains or swaps the two sentences; corrections that do not appear in the
reply; parts that are missing or wrong.

Limits: both sentences are on screen, also in the speaking modes. The words of free answers do
not enter the vocabulary. After an answer that could not be understood, the program asks for a repeat.

## What the research supports

| Finding | Confidence | Consequence |
|---|---|---|
| Interaction and output help, input alone is not enough ([Shintani et al.](https://espace.curtin.edu.au/handle/20.500.11937/54469)) | moderate to strong | A conversation at the centre |
| Prompting the learner to find the form beats handing it over ([Lyster and Saito](https://www.cambridge.org/core/product/4999EE1C8379B2BF026B148EAF373CA1)) | moderate | Help in small steps; compare with correction in the reply after the trial |
| Later use in a new sentence predicts development, immediate repetition does not ([study](https://eprints.lancs.ac.uk/id/eprint/59835)) | moderate, correlational | Learned means used in another situation |
| An echo of what the tutor just said is not evidence of a structure ([Pallotti and Peloso](https://benthamopen.com/DOWNLOAD-PDF/TOALJ-1-77)) | moderate | Record with or without help |
| Spacing helps ([meta-analysis](https://eld.bl.uk/catalog/100152978253_0x000001)) | strong | Bring expressions back later, not at once |
| LLM level ratings are unreliable without examples ([Finnish study](https://aclanthology.org/2025.aaas-1.2.pdf)) | high | The LLM never rates the level |

Several sources were read as abstracts only. Verify a source before you cite it in a decision record.
