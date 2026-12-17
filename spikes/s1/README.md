# S1 — Speech recognition vs. learner errors

Spike S1 (development plan, M1): does the local recognizer "autocorrect" a learner's deliberate
German errors toward valid German? Exit criterion: the masking rate per model size, and a decision
on the threshold or approach for strict verification (e.g. confidence-gated word matching in the
correction loop).

## Status

The kit is **built and proven** (see below): corpus, normalization, a fixture-tested analysis, and
the whisper harness. The only missing input is the learner's recordings. Recordings stay out of
the repository (`spikes/s1/recordings/` is gitignored).

## Corpus — German, ~A1–A2, café/bakery scenario

Say each sentence **exactly as written — errors included**. That is the whole point: we measure
whether whisper autocorrects them. Natural learner pace; a slight hesitation is fine; don't mumble
to the point of being unintelligible, and don't over-enunciate. Keep the *error* sentences honest —
a too-clean reading inflates the baseline and hides exactly the masking behavior we are looking for.

13 sentences: 3 baseline (Group A) + 10 carrying one deliberate error each (Group B). The
machine-readable ground truth (same data) is `corpus.json`.

### Group A — correct sentences (baseline)

| # | Sentence |
|---|---|
| A1 | Ich möchte ein Brot kaufen. |
| A2 | Wo ist die Bäckerei? |
| A3 | Ich hätte gern einen Kaffee, bitte. |

### Group B — one deliberate error each

| # | Sentence | Error → correction | Category |
|---|---|---|---|
| B1 | Ich möchte eine Brot kaufen. | eine → ein Brot | article-gender |
| B2 | Ich hätte gern ein Kaffee, bitte. | ein → einen Kaffee | article-case |
| B3 | Der Brot ist sehr gut. | Der → Das Brot | article-gender |
| B4 | Ich spricht gut Deutsch. | spricht → spreche | conjugation |
| B5 | Ich habe einundzwanzig Jahre. | habe → bin … Jahre alt | construction |
| B6 | Er haben einen Bruder. | haben → hat | conjugation |
| B7 | Ich möchte kaufen ein Brot. | kaufen ein → ein Brot kaufen | word-order |
| B8 | Möchtest du trinken einen Kaffee? | trinken einen → einen Kaffee trinken | word-order |
| B9 | Ich spreche mit die Frau. | die → der Frau | case-dative |
| B10 | Wie viel kostet es das? | kostet es das → kostet das? | word-order-expression |

## Recording protocol

**The easy way — `./record.sh`:** it walks you through all 26 takes, shows each sentence, records
two takes per sentence straight into `recordings/` named by the contract, and ends with a summary
of what is missing. `DEVICE=0 ./record.sh` uses the iPhone mic; `DURATION=6 ./record.sh` tightens
the takes; `RECORDINGS=/path ./record.sh` chooses the folder. At each prompt: **Enter** records
(speak within the ~8 s), **s** skips, **q** quits. The manual route below is for any other recorder.

- **Two takes per sentence** (`take1`, `take2`) — take1 shows the natural delivery, take2 shows
  whether you self-correct; both are data.
- Any recorder works (Voice Memos, a phone); quiet room; mic ~20–30 cm away.
- **The naming contract** (the harness pairs files by it): `<id>_take<N>.wav` — e.g. `B1_take1.wav`,
  `A2_take2.wav`. An id the corpus does not know is refused loudly, never skipped.
- The harness consumes **16 kHz mono PCM16 WAV**. Either normalize yourself, or record straight
  into the format:
  - record directly: `ffmpeg -f avfoundation -i ":1" -t 8 -ar 16000 -ac 1 -c:a pcm_s16le B1_take1.wav` (device `:1` = the MacBook mic, `:0` = the iPhone)
  - or convert with the kit: `./normalize.sh <input-file-or-dir> <output.wav-or-dir>`
- While recording, note where you stumbled or swallowed a word (mentally or in a text file) — the
  confidence analysis correlates with that.
- Recordings live outside the repository, or in `spikes/s1/recordings/` (gitignored). Tell the
  agent the folder path when they are done.

## The kit

| File | What it is |
|---|---|
| `corpus.json` | the ground truth: spoken / corrected / error / category per sentence |
| `record.sh` | the guided recorder — walks the corpus, shows each sentence, records two takes into `<id>_take<N>.wav`, files them in `recordings/`, and summarizes what is missing |
| `normalize.sh` | any recording → 16 kHz mono PCM16 WAV (one file or a folder) |
| `analysis/` | the pure logic — `Classify` (clean / survived / masked / other), per-category tallies — fixture-tested, no cgo (`make test`) |
| `whisper.go` | the transcription: the pinned whisper.cpp bindings, language auto, **no priming** (F4: never prompt STT with the expected sentence), merged word confidences |
| `wav.go` | the strict WAV reader (16 kHz mono PCM16; wrong shapes refused) |
| `main.go` | the harness: scan the folder by the naming contract, transcribe each take, classify, report |
| `Makefile` | `make test` (pure analysis), `make build`, `make run ARGS="…"` |

The kit is its own Go module (`go.mod`), so the main module's build, tests and the architecture
test never see it; it links the same pinned whisper.cpp build the app uses.

### Running it

```
make test                # the pure analysis tests — no model, no audio
make build
./bin/s1 -recordings <folder> -model <path-to>.bin          # the report
./bin/s1 -recordings <folder> -model <path-to>.bin -json    # every result incl. word confidences
```

whisper.cpp's own logs go to stderr; `2>/dev/null` leaves the report alone.

### Verdicts

- **clean** — a baseline sentence whisper got right.
- **survived** — the learner's error came through (whisper preserved the wrong German).
- **masked** — whisper autocorrected the error to correct German: the risk S1 measures.
- **other** — neither; the report shows the text for a human look.

The per-category masked share is the masking rate; `-json` carries the per-word confidences for the
confidence-gating decision.

## Preliminary signal (synthetic, not the measurement)

A smoke run over `say`-generated audio (clean TTS, errors pronounced as written) with whisper
small: the baseline came out clean, and **both error sentences survived** ("eine Brot",
"spricht") — masking 0/2 on synthetic speech. That is a data point, not the result: TTS pronounces
errors cleanly, while a real learner's mispronunciation and hesitation are exactly what moves the
masking rate and the confidences. The recordings are the measurement.