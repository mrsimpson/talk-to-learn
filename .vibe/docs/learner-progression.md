# Learner Progression

Status: brief for the implementation (2026-12-26). Based on two literature reviews and on the code.
Numbers marked * are judgement, not research. They live in one place in the code, so they can change.

## Problem

The level never moves: it is configuration. Error patterns are never written. The learner record holds
only words from repeated corrections.

A plain success rate would not fix this. The program shows the next practice sentence in full, so a
"correct" attempt is often reading aloud. An utterance in the mother tongue also gets the verdict
"correct" although nothing was practised. Counting either would promote almost everybody.

## What the research supports

| Finding | Confidence | Consequence |
|---|---|---|
| Interaction and output help, input alone is not enough ([Shintani et al.](https://espace.curtin.edu.au/handle/20.500.11937/54469)) | moderate to strong | Keep the conversation, no lessons |
| Prompting the learner to find the form beats handing it over ([Lyster and Saito](https://www.cambridge.org/core/product/4999EE1C8379B2BF026B148EAF373CA1)) | moderate | Cue first, show second |
| Later use in a new sentence predicts development, immediate repetition does not ([study](https://eprints.lancs.ac.uk/id/eprint/59835)) | moderate, correlational | A repeat never counts toward the level |
| An echo of what the tutor just said is not evidence of a structure ([Pallotti and Peloso](https://benthamopen.com/DOWNLOAD-PDF/TOALJ-1-77)) | moderate | Separate supported from independent attempts |
| Spacing helps ([meta-analysis](https://eld.bl.uk/catalog/100152978253_0x000001)) | strong | Bring a weak spot back later, not at once |
| A decayed success rate mostly agrees with complex mastery models; "N in a row" is poor under noise ([Pelanek](https://www.fi.muni.cz/~xpelanek/publications/mastery-modeling.pdf)) | high | Simple model, no fitted parameters |
| The "85 % rule" is derived for binary classifiers, not for language ([preprint](https://www.biorxiv.org/content/10.1101/255182v1.full.pdf)) | high | Do not cite it as a reason |
| LLM level ratings are unreliable without examples ([Finnish study](https://aclanthology.org/2025.aaas-1.2.pdf)) | high | The LLM never rates the level |

Several sources were read as abstracts only. Verify a source before you cite it in a decision record.

## Principles

1. **The learner notices a conversation, not a test.** No scores or exercises in the dialogue.
2. **The level is practice difficulty**, not a certified CEFR level. Say so in the interface.
3. **Pure and replayable.** Same log, same result. No clock, no I/O in `app/learner`.
4. **The configuration wins.** `LEVEL` or `MAX_WORDS` set means pinned: attempts are recorded, nothing
   moves. Without them the difficulty moves by itself.
5. **It never moves during a run.** Difficulty is computed when the profile loads.
6. **In doubt, do not count.** Missing or unknown data is unscored.

## Model

**Attempt.** One record per first attempt at a practice sentence: run, outcome (correct or wrong),
support (shown or cued), error category if wrong, and the rung at that time.

Not scored: a repeat in the correction loop, an interaction in the mother tongue, an empty transcript,
a malformed or failed answer, the category `likely-transcription`, and anything on the correction loop's judge path.

**Support.** While a presented practice sentence is open, an attempt counts as shown, whatever the
learner said. With none open (the first turn, or after an accepted near miss), the learner's own
sentence in the target language counts as cued. An interaction leaves the sentence open unless the
answer brings a new one.

**Ladder.** 18 rungs: six levels, three word caps each*.
A1 4/5/6, A2 7/8/9, B1 10/11/12, B2 13/15/17, C1 18/20/22, C2 24/26/28.
Without a stored level a learner starts at A1/6, as today. A stored pair that is not on the ladder maps
to the nearest rung of its level.

**Rate.** Only cued attempts count. Per attempt: `s = 0.97 s + y`, `f = 0.97 f + (1 - y)`,
rate `m = (s + 3) / (s + f + 4)`*. `n` counts the cued attempts on the rung.

**Moves.** Evaluate at the end of a run once 20* cued attempts have gathered since the last evaluation;
shorter runs carry over. Up one rung: `m >= 0.85`* in two evaluations in a row. Down one rung:
`m <= 0.60`* in two in a row. After a move, or when the learner sets the level or
cap by configuration, `s`, `f`, `n` and the streak start again.

**Error categories** (the LLM picks one, only for a wrong verdict): `word-choice`, `missing-word`,
`extra-word`, `word-order`, `agreement`, `verb-form`, `noun-form`, `function-word`, `meaning`,
`likely-transcription`, `other`. They choose the focus; they never move the level.

**Focus.** At most one category goes into the scenario request: the most frequent one among the last 30*
wrong attempts, if it occurs at least 3* times. Only `word-order`, `agreement`, `verb-form`,
`noun-form` and `function-word` can be the focus: the tutor can give a natural reason to use them. The
tutor is asked to give the learner a natural reason to use it, without naming it and without turning the
conversation into an exercise. The focus is computed once when the profile loads, also in a pinned run.
It goes into the scenario request, never the judge request, and is added outside the prompt template.
No focus means no text.

## Visibility

The panel explains the step in one line, from plain numbers that the learner model supplies in the
difficulty event; the interface only words them.

- Fewer than 20 counted attempts on the step: "getting to know you: 7 of 20 free answers".
- Otherwise: "31 of your last 40 free answers were right", all counted attempts on the step, without
  decay.
- Pinned: "fixed by your settings".

The line follows each attempt; the step changes only between runs. A run that starts on another step
than the last one says so once ("practice is now A2, 7 words"), without praise or blame, and never for a
configured difficulty.

## Cue first

The next practice sentence is **cued** when at least 80 %* of its words are known: the learner sees the
mother-tongue side and says the sentence in the target language. Otherwise it is **shown**, as today.
Every correct first attempt adds its words to the known ones, shown or cued, so new material becomes
cued material. There is no setting that switches cueing off.

**Who decides.** "At least 80 % of its words are known" is a pure function in `app/learner`. The session
evaluates it when an answer brings a next sentence and passes the result to the conversation as plain
data. The conversation keeps the state (shown or cued) and decides the support. Without a
mother-tongue side in the answer the sentence is shown, so an empty vocabulary always means shown. It
is also shown when the guidance or the cue already contains it.

**Known words.** A correct first attempt adds the words of the learner's transcript, not those of the
target: another wording may be correct. Words are compared without regard to case, and a word known in
another case is not added again. Stored words stay as they are.

**New words.** At 80 % a sentence may hold a word the learner has never met, which nobody can recall.
The cue names the words not known yet, in the target language, as they stand in the sentence and each
once ("new: Tee"). They come from the same function that decides recall, so "known" has one definition.
No voice says them, and the attempt still counts as cued. A sentence of only new words is shown anyway.

**Hidden means hidden.**

- A cued sentence is neither spoken nor shown in the target language before the attempt or the reveal.
  No event carries the sentence: not the tutor-text event, not a replay, no other field. The new words
  of a cue are the only exception, in a field of their own that is left out when empty. This holds in
  every voice mode.
- A speaking voice mode speaks the mother-tongue cue, tagged with the mother tongue. Listen-again
  repeats the cue and reveals nothing.
- The speak key reveals: the sentence appears on screen and is voiced, and the attempt then counts as
  shown. Without configured voices it still appears on screen.
- After the attempt the sentence becomes visible, before the tutor's reaction. After a wrong attempt
  the corrected sentence is shown.
- A sentence to repeat in the correction loop is always shown.

**Support in doubt.** An interaction while a sentence is cued ("how do I say ...?") may give the answer
away. The sentence stays open and cued on screen, but the next attempt counts as shown. If the answer
brings a new sentence, support is decided afresh. A failed or malformed answer changes nothing: the
sentence stays cued. An answer that does not say attempt or interaction counts as a try and shows the
sentence, so a server without that field cannot keep it hidden for good.

**What the LLM must know.** The history keeps the target sentence, so the model knows what it asked
for. The request says that the learner saw only the mother-tongue side, and the model accepts any
correct wording with the same meaning. This text is added outside the prompt template, so learners with
their own prompt file get it too. The guidance must not contain the next sentence in the target
language.

## Slices

Each slice is usable and green on its own.

1. **Model.** Attempt, ladder, rate, moves and focus as pure functions in `app/learner`, with JSON
   vectors: cold start, up, down, hold, carry-over of short runs, reset, shown attempts ignored,
   unscored attempts ignored, pinned.
2. **Record.** The answer of the LLM says whether the utterance was an attempt or an interaction, and
   names the error category. Interactions stop being recorded as demonstrated words (record 7, OPEN).
   The session records attempts, SQLite stores them (new migration, user and target language on every
   row), and the difficulty comes from the log. Before slice 3 all attempts at a presented sentence were
   shown; only free sentences counted.
3. **Cue first.** As above.
4. **Focus and visibility.** As above.

Not in scope: spaced review of single words in the prompt (the learner took the vocabulary out of the
prompt on purpose), a limit on the correction loop, and any change to the ä/e rule.

## Open

- The error rate of the LLM judge is unknown. In a toy simulation, 20 % wrong verdicts kept a learner
  from moving up. The model then stays where it is; no smoothing repairs that.
- Word caps suit languages with separated words only.
