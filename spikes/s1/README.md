# S1 — Speech recognition vs. learner errors

Spike S1 (development plan, M1): does the local recognizer "autocorrect" a learner's deliberate
German errors toward valid German? Exit criterion: the masking rate per model size, and a decision
on the threshold or approach for strict verification (e.g. confidence-gated word matching in the
correction loop).

## Status

The corpus and the recording protocol are defined below — this file is the durable record (they
lived only in a session log before). The kit (corpus JSON, normalization script, analysis harness)
is planned at the bottom and is built when the tree is idle. Recordings stay out of the repository
(`spikes/s1/recordings/` is gitignored).

## Corpus — German, ~A1–A2, café/bakery scenario

Say each sentence **exactly as written — errors included**. That is the whole point: we measure
whether whisper autocorrects them. Natural learner pace; a slight hesitation is fine; don't mumble
to the point of being unintelligible, and don't over-enunciate. Keep the *error* sentences honest —
a too-clean reading inflates the baseline and hides exactly the masking behavior we are looking for.

13 sentences: 3 baseline (Group A) + 10 carrying one deliberate error each (Group B).

### Group A — correct sentences (baseline)

| # | Sentence |
|---|---|
| A1 | Ich möchte ein Brot kaufen. |
| A2 | Wo ist die Bäckerei? |
| A3 | Ich hätte gern einen Kaffee, bitte. |

### Group B — one deliberate error each

| # | Sentence | Error → correction | Category |
|---|---|---|---|
| B1 | Ich möchte eine Brot kaufen. | eine → ein Brot | article (gender) |
| B2 | Ich hätte gern ein Kaffee, bitte. | ein → einen Kaffee | article (case) |
| B3 | Der Brot ist sehr gut. | Der → Das Brot | article (gender) |
| B4 | Ich spricht gut Deutsch. | spricht → spreche | conjugation |
| B5 | Ich habe einundzwanzig Jahre. | habe → bin … Jahre alt | construction |
| B6 | Er haben einen Bruder. | haben → hat | conjugation |
| B7 | Ich möchte kaufen ein Brot. | kaufen ein → ein Brot kaufen | word order |
| B8 | Möchtest du trinken einen Kaffee? | trinken einen → einen Kaffee trinken | word order |
| B9 | Ich spreche mit die Frau. | die → der Frau | case (dative) |
| B10 | Wie viel kostet es das? | kostet es das → kostet das? | word order / expression |

## Recording protocol

- **Two takes per sentence** (`take1`, `take2`) — take1 shows the natural delivery, take2 shows
  whether you self-correct; both are data.
- Any recorder works (Voice Memos, a phone); quiet room; mic ~20–30 cm away.
- Keep the ids in the names: `A1_take1.wav`, `B1_take2.wav`, …
- While recording, note where you stumbled or swallowed a word (mentally or in a text file) — the
  confidence analysis correlates with that.
- The analysis wants **16 kHz mono PCM16 WAV**. Either normalize the recordings yourself, or record
  straight into the format:
  - record directly: `ffmpeg -f avfoundation -i ":0" -t 6 -ar 16000 -ac 1 -c:a pcm_s16le B1_take1.wav`
  - or convert: `ffmpeg -i rec.m4a -ar 16000 -ac 1 -c:a pcm_s16le B1_take1.wav`
- Recordings live outside the repository, or in `spikes/s1/recordings/` (gitignored). Tell the
  agent the folder path when they are done.

## Kit (built when the tree is idle)

1. `corpus.json` — the ground truth, error labels and corrections: the machine-readable form of the
   tables above, canonical for the harness.
2. A recording/normalization script — to 16 kHz mono PCM16 WAV.
3. The analysis harness — with its own `go.mod` if Go is involved, so the architecture test's
   package-ownership rule ignores it. It reuses the pinned whisper.cpp build (the same one
   `app/whisper` links; check `agentic-office` for an already-compiled artifact before building the
   pinned version) to transcribe each take **without priming** — no initial prompt, per F4's "do not
   prompt STT with the expected sentence" — extracts the word confidences, and computes the masking
   rate per model size: how often an error comes out as correct German, per error category.
4. Exit: decide the threshold or approach for strict verification (e.g. confidence-gated word
   matching in the correction loop).