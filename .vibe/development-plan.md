# Development Plan: talk-to-learn (main branch)

*Generated on 2026-12-15 by Vibe Feature MCP*
*Workflow: [greenfield](https://codemcp.github.io/workflows/workflows/greenfield)*

## Goal
Build a conversational, voice-first language learning application ("talk-to-learn"):

1. Student states in their **mother tongue** (by voice) which situation/scenario they want to be put in.
2. Speech is transcribed (STT) – ideally **locally**, optionally remote Whisper.
3. An **LLM agent** (ideally local, optionally remote) conducts a conversation in the target language, adapted to the student's **learned level**.
4. Agent answers by **voice** (TTS) – local (Kokoro / Piper) preferred, remote optional.
5. Student replies by voice in the target language; transcribed (with potential STT errors/ambiguity).
6. Agent **corrects** the student when necessary and repeats until the student voices it correctly.
7. Everything spoken is **visualized on screen**, ideally with word/syllable-level highlighting synchronized to audio.

## Key Decisions
- **Users/Deployment (2026-12-15):** Single user, locally bundled for step 1; must be able to evolve to client-server later.
- **Languages:** Learn **German**, instructions/mother tongue **English**. Keep design language-agnostic (language pair is config), but only German/English is validated in MVP.
- **Storage (decided 2026-12-15):** **SQLite with `user_id` on every table**, access only through a repository layer that enforces the user scope. Postgres + RLS is deferred until client-server. (Supersedes the earlier "RLS from the start" wish.)
- **MVP scope confirmed** by user (see Ideation).
- **Comment rule (2026-12-16, user):** no comments that patch over non-understandable code; the only comment that survives explains WHY where a block is not self-explaining; every comment's FIRST line starts with "WHY:" or "WHY?" (the user confirmed the colon is fine) — verified at pre-commit by tests/commentstyle/ (the only exemption: `//go:` compiler directives). Recorded in design.md; the cleanup landed in fb66e21 and its judge recovered the two losses (the InputSource.Next contract, the catch-all invariant) together with the enforcement test.
- **Package naming (2026-12-16, user):** semantic distribution — no `api` or `adapters/` packages; concepts own semantically named packages (`app/whisper`, `app/piper`, `app/sqlite`, `app/tui`, ...); an interface is a contract file inside the provider's package; the pure-core interfaces (learner, conversation) are the packages themselves. Ch.5, design.md, the evidence file and the architecture-test rules were reworked accordingly; the layout rename landed with the M2 code.
- **Docs approach:** No requirements doc; design doc freestyle (`.vibe/docs/design.md`); architecture documented as **arc42 via the arc42-language skill / `arc42` CLI** (`.arc42.md` files) — not the generic architecture.md template.
- **Level model:** CEFR (A1–C2) wanted. Persistence + teaching approach TBD in Architecture (proposal: CEFR estimate per skill + error-pattern/vocabulary tracking, LLM-assessed after each session, stored as events + snapshot).
- **Turn-taking:** Push-to-start talking; **end of speech auto-detected** (VAD end-pointing).
- **Correction loop:** Transcribe -> validate transcript against expected/corrected sentence; **low tolerance** for word mismatches (strict word-level comparison). Pronunciation scoring (phoneme level) is out of MVP.
- **Highlighting:** Word-level in MVP (both agent TTS and student transcript); syllable-level later.
- **Hardware:** Provide a **local capability test** (benchmark STT/LLM/TTS on user's machine, recommend model sizes / local vs. remote).
- **Remote providers:** OpenAI API, with **litellm** as bridge for other providers; remote is **strictly opt-in**.
- **whisper.cpp build (2026-12-16, M3.1):** the pinned checkout (727d3e7, copied from agentic-office where it is already built) lives at `third_party/whisper.cpp`, gitignored; the Makefile `whisper` target clones/verifies the pin and builds the static libraries (Metal on macOS, harmless missing dirs on Linux), and every go target depends on it. The Makefile is the single entry point — bare `go` commands outside make fail on the cgo headers — and CI (`make pre-commit`) self-provisions on a fresh clone. The Go bindings module enters go.mod through a replace to the pinned tree. Real-model tests are opt-in (`TALK_TO_LEARN_MODELS`), keeping design.md's "tests never need a real model".
- **Success criterion:** Local round trip (end of speech -> start of agent audio) **< 3 s per turn**.

## Notes
- Project directory was empty at start (only .vibe).
- Local-first with pluggable remote fallbacks for STT, LLM, TTS is a core design driver.
- Dev machine: Apple M5 Max (arm64), 128 GB RAM; has python3.14, uv, node, ffmpeg. Ollama not installed. -> Large local models are feasible on this machine; capability test still needed for other machines.
- Open point: STT of learner speech tends to "autocorrect" mistakes toward valid German (Whisper language-model bias) -> strict validation may need hints/prompting (initial prompt with expected text), word confidences, or forced-language settings. Risk to evaluate in Architecture.
- Open point: RLS vs "locally bundled" -> embedded Postgres tradeoff.

## Ideation
### Tasks
- [ ] Write requirements / user stories into project docs (setup_project_docs: requirements + architecture + design)
- [ ] Confirm MVP scope list with user (see below) and open points (client-server later, RLS storage)
- [ ] Decide how CEFR level is assessed/persisted/used for teaching (proposal in chat; confirm in Architecture)

### MVP scope (proposed)
- In: push-to-talk, VAD end-pointing, local STT, LLM dialog agent (German, CEFR-adapted), local TTS with word timings, live transcript with word highlighting, correction loop with strict transcript validation, scenario selection by voice in English, CEFR level persistence, provider abstraction (local default, OpenAI/litellm opt-in), local capability test, latency < 3 s.
- Out (later): syllable highlighting, pronunciation/phoneme scoring, hands-free VAD start, multi-user/auth, client-server deployment, other language pairs, mobile.

### Features (MVP, moved here from design.md on 2026-12-15; requirements live in this plan)
- F1 Learner-directed conversation (no curriculum, no fixed lessons): the learner states in the mother tongue (English) or simply by speaking which situation or topic to practise and can redirect at any time; the logic, based on the learner's capabilities, together with the LLM makes the experience match (level, vocabulary, grammar, difficulty of the tutor's replies). The situation may be empty (free talk).
- F2 Strict LLM judging of each answer (grammar, word choice, meaning in the scenario): errors with position and category, one corrected target sentence. Acceptance: all errors in a curated test set of faulty sentences are flagged (set to be created).
- F3 Hesitation tolerance: a pause shorter than the silence timeout never ends the turn; timeout depends on CEFR level; fillers and unfinished sentences extend the wait; explicit "done" key.
- F4 Correction loop: student repeats the corrected target; deterministic check of the transcript against the target (normalize case/punctuation, low-confidence words count as misses); the tutor does not end the loop; differing words are shown. Do not prompt STT with the expected sentence (biases toward the right answer). Acceptance: all deliberately deviating repetitions rejected, matching ones accepted.
- F5 Word-level highlighting of everything spoken (tutor and student); syllable level later. Proposed acceptance: offset < 150 ms (to be measured).
- F6 CEFR level (A1–C2), recurring errors and known vocabulary persist between sessions; the tutor adapts slightly above the level; the level moves slowly. Open: assessment method and persisted data.

### Key risks
- STT autocorrects learner errors -> strict validation unreliable
- Latency budget < 3 s with STT + LLM + TTS sequentially (needs streaming / sentence-level pipelining)
- Word-level timing availability per TTS engine (Kokoro / Piper)
- German TTS voice quality locally
- RLS + local bundling complexity

### Completed
- [x] Created development plan file
- [x] Clarified platform/languages/users/level/turn-taking/correction/highlighting/hardware/remote/success criteria with user

## Architecture
*Entrance criteria:*
- Ideation tasks complete: scope, platform, languages, and MVP agreed with the user
- Requirements documented (user stories + quality goals such as latency, offline capability)
- Key risks identified and open questions resolved or consciously deferred

### Tasks
- [x] Align with user on key technology decisions – D7/D9 refined; D1–D6, D8, D10 proposed in chat, **not explicitly confirmed** (user asked to move on 2026-12-15) -> treated as working defaults, revisit during Plan/Code spikes
- [x] Set up arc42 workspace in `docs/architecture/` (user-chosen location)
- [x] Ch.1 Introduction & Goals (`01-introduction-and-goals.arc42.md`)
- [x] Ch.10 quality goals/scenarios (`10-quality-requirements.arc42.md`, 5 goals, 10 scenarios)
- [x] Evidence file `docs/architecture/architecture-evidence.md` (contains OPEN items for human review)
- [x] ADRs 0001–0005 with Pugh matrices (Go, TUI, turn pipeline, engine ports, core seams), linked from ch.9 (0003–0005 status proposed, awaiting user review)
- [x] Ch.2 constraints (4: local first, no runtime, single user first, documentation convention) and Ch.4 solution strategy (one strategy block, goal-to-approach table) written; `arc42 validate` pinned 0.38.0: 0 errors, 0 warnings, 0 hints (H006 ignored for the documentation convention)
- [x] ADR 0006 (conversation as deterministic state machine with LLM content), Ch.3 context (4 actors), Ch.5 building blocks (root + 14 blocks, 17 interfaces, white-box diagram; paths scaffolded as `.gitkeep` directories under `app/` and staged, because the arc42 validator resolves paths only for git-tracked files), Ch.6 runtime view (4 scenarios), Ch.8 concepts (6); `arc42 --root . --dir docs/architecture validate` (pinned 0.38.0): 0 errors, 0 warnings, 0 hints
- [x] README.md written (functional sketch + difference from traditional learning), user request 2026-12-15
- [x] Ch.7 deployment (learner machine, optional local LLM server, remote services), Ch.11 risks (9, mitigations linked to decisions), Ch.12 glossary (15 terms) written at principle level; all 12 chapters exist; validate (pinned 0.38.0, `--root .`): 0 errors, 0 warnings, 0 hints
- [x] User review of ADRs 0003–0006 (2026-12-16: accepted, status set to accepted in ch.9 and the records).
- [ ] **Remaining:** review of ch.5 and the OPEN items in `architecture-evidence.md` (do not block the Code phase). (Old note follows) Ch.3 context + Ch.5 building blocks together (actors must require interfaces that chapter 5 defines), Ch.5 building blocks (fixes package layout for the architecture test; ports as interface elements with paths), Ch.6 runtime view (turn pipeline, correction loop), Ch.7 deployment, Ch.8 concepts, Ch.11 risks, Ch.12 glossary (earlier "deferred" note superseded: user continues architecture work)
- [ ] Spike list for Plan/Code: TTS word timing (Piper/forced alignment), STT strictness vs. autocorrection, end-to-end latency (incl. one vs. two LLM calls), adaptive end-of-speech detection, highlight clock accuracy in a TUI
- [ ] **Deferred:** freestyle design doc `.vibe/docs/design.md`

### Architecture decisions under discussion (2026-12-15)
- **D1 (challenged by user):** User despises Python bundling and dependency management -> Python backend is *not* settled. Alternatives under evaluation: (A) TypeScript/Node end-to-end with prebuilt-binary engines (sherpa-onnx for VAD/STT/TTS, Ollama/OpenAI-compatible server for LLM); (B) Python via uv lockfile, isolated to engine workers; (C) native Rust/Go. To be decided; spike needed to verify German STT/TTS latency on sherpa-onnx (CPU/CoreML) vs mlx-whisper.
- **D1 DECIDED (2026-12-15): Go** (user: "let's go with go. Quick iteration counts"). Recorded as Nygard-style ADR `docs/architecture/decisions/0001-implement-in-go.md`, linked from `docs/architecture/09-decisions.arc42.md` (`dec-go`). Rust is deferred, not rejected; architecture rules to keep the move manageable: ports with data contracts (in-process or process boundary), pure domain core with language-neutral test vectors, language-neutral WebSocket/JSON UI protocol, plain SQL migrations, prompts/rubrics as data, no Go-only features across boundaries. Added scenario `qs-replace-language` in ch.10. Still open: copy vs. shared module for `ears` code; browser vs. terminal UI.
- **Answers 2026-12-15:** `ears` code: "let's check out what we figure out in the architecture phase, we may copy" (decision deferred to architecture; leaning copy). "Quick iteration" does **not** become a quality goal (user: nope). ADR 0001 has a three-point Pugh matrix (datum Go; Rust ties unweighted, Go leads weighted).
- **Level of detail (user, 2026-12-15):** the architecture documentation focuses on principles, responsibilities and interactions, not on features or concrete languages. Chapters 1, 3, 5, 6, 8, 10 and the ADRs were reduced accordingly (no German/English/CEFR names, no key names, no rule mechanics). Features and concrete behavior stay in this plan (F1–F6) and in the README.
- **Embedded LLM required as option (user, 2026-12-15):** Ollama cannot be installed on all devices, so an embedded LLM adapter (llama.cpp in-process) is required alongside the generic OpenAI-compatible HTTP adapter. Architecture impact is small (it is one more adapter behind the LLM port; ADR 0004 updated). Risks to spike: ggml clash with whisper.cpp in one binary; model size/RAM/latency on weaker devices; German quality of small models; per-platform acceleration. Embedding options: (1) cgo static llama.cpp (clash risk), (2) purego loading of llama.cpp shared libs, e.g. `hybridgroup/yzma` (no cgo, active, v1.35.0; libs downloaded on first use with pinned checksums), (3) bundled `llama-server` child process behind the same HTTP adapter. Leaning (2), with (3) as fallback.
- **Building block split under discussion (2026-12-15), revised after user clarified the product (no classical lessons; learner directs, capability-based logic + LLM match the experience):** application logic is not a curriculum. Proposal: `learner` = pure capability model (CEFR per skill, recurring error patterns, known vocabulary, updated from judged evidence; yields constraints for the LLM and a difficulty target); `conversation` = small pure state machine (decider, `Step(state, input) -> (state, effects)`): modes such as listening, replying, correcting (target sentence + attempts; exit decided by the deterministic check, never by the LLM), redirect (learner changes topic or asks for explanation); the LLM supplies content and intent (structured output: verdict, corrected target, intent) but the machine owns the invariants; adaptation loop: capability model -> prompt constraints -> LLM reply -> deterministic difficulty check (e.g. sentence length, vocabulary vs. known/level) -> optional regeneration (costs latency); `voice` = real-time speech I/O (audio-in, VAD, endpointing, STT; sentence splitter, TTS, timing, playback; cancellation, timings); `session` = conductor executing effects through ports (LLM, store, voice, UI events) and feeding results back. Replaces the earlier `tutor` + `pipeline` split. Candidate ADR 0006 (alternatives: fixed lesson state machine [rejected by product], pure state machine with LLM content and deterministic guardrails, fully LLM-agent-driven flow). Open: how the learner redirects (LLM intent vs. explicit commands), how proactively the system steers. Awaiting user confirmation.
- **ADRs 0003–0005 written (2026-12-15, status proposed; user agreed on the topics):** `dec-turn-pipeline` (streaming pipeline of cancellable stages; sentence-level STT during the pause hides STT time; speculative LLM start reserved but not built; open: one or two LLM calls for judge+reply; latency of the sequential alternative is an estimate), `dec-engine-ports` (port per engine type, adapters per engine type and language; in-process whisper.cpp/Piper; one generic OpenAI-compatible HTTP adapter for Ollama/LM Studio/OpenAI/litellm; remote only on explicit opt-in), `dec-core-seams` (event stream + commands between core and UI; repository scoped by user; SQLite first; Pugh matrix does not separate the options). Each has a three-point Pugh matrix.
- **[Design constraint, not an architecture decision, so no ADR — user, 2026-12-15; it lives in `.vibe/docs/design.md`]** Architecture test: agentic-office has a generic test that checks the code against the arc42 model** (`tests/architecture/`: `check.go`, `architecture_test.go`, fixture `testdata/violations`, pinned CLI `npx -y @doctc/arc42@0.38.0`, `.arc42ignore`, `make arch`). It reads `arc42 get --format json` and `go list`. Rules: each building block has exactly one path (children under the parent path); each interface has its own package inside its provider's path; no two elements share a path; every package belongs to the deepest matching element, else error; tests/ are external actors that may use interfaces only; an import is allowed only within the same block, into an interface the block provides/requires/realizes, or by the direct parent block (wiring); every `requires` must be imported; `x-realized-by` names the child that realizes a parent's interface. A self-test with deliberate violations proves each rule fails. Consequence for us: ports = arc42 interface elements with own packages; core provides port contracts, adapters require and implement them, a composition root (parent block) wires them; chapter 5 must exist before code and fixes the package layout. Our workspace validates with the pinned 0.38.0 (installed local `arc42` is v0.0.10; use the pinned one for the test). Needs Node for dev/test only. Plan: copy the test into `tests/architecture/` (adapt module paths, `ActorDir`, build tags).
- **Goals updated by user (2026-12-15):** performance (high), portability (high), **i18n (high, new)**, extensibility (**medium**, was high). Strict feedback, hesitation tolerance and highlighting are features (F1–F6 in Ideation).
- **Design doc scope (user, 2026-12-15):** `.vibe/docs/design.md` holds only very terse constraints on code organization and patterns to use or avoid, mostly those not followed naturally. Rewritten accordingly; features moved to this plan (requirements.md must not be edited).
- **Models (user, 2026-12-15):** for local engines, models are downloaded on first use (agentic-office `ears/models.go` already has a catalogue with pinned SHA-256, size, languages, e.g. whisper small / large-v3-turbo / large-v3-turbo-german; reuse). LLM: embedded model, or, when not embedded, the LLM building block reaches out to Ollama or a similar local OpenAI-compatible server. Model download is the only permitted outbound traffic in the default config (no learner data). OPEN: confirm that a model download from a public host is not a "remote provider".
- **i18n meaning (assumed, confirm):** mother tongue (instruction/UI language) and target language are both configuration; prompts, rubric, normalization, locale texts and model/voice choices are data (language packs, locale files). Scenarios qs-add-target-language and qs-add-mother-tongue added to ch.10.
- **Goals restated by user (2026-12-15): performance (latency), portability (packaged now, client-server later), extensibility (local vs. remote models).** These are the three quality goals (ch.1, ch.10). Strict feedback, hesitation tolerance and highlighting are *features*, moved to `.vibe/docs/design.md` (F1–F6). Rule of thumb: a decision is architectural if it changes structure, ports, deployment or quality-goal trade-offs; engine and model choices behind a port are configuration/implementation. Candidate architecture decisions: (1) streaming turn pipeline with speculative processing and cancellation [performance]; (2) engine ports with local/remote adapters and opt-in config [extensibility]; (3) core publishes event stream, repository storage scoped by user_id, UI as client [portability]. Not ADRs: STT/TTS engine pick, judge rubric, correction loop semantics, CEFR method (features/config).
- **UI note (user, 2026-12-15):** TUI is only the very first step; web UI is deferred (not dropped).
- **UI DECIDED (2026-12-15): Bubble Tea v2 TUI first** (user: "TUI. agentic-office has a nice one too"). ADR `docs/architecture/decisions/0002-terminal-ui-with-bubble-tea.md` (Pugh matrix: TUI and browser tie weighted, browser +3 unweighted; desktop shell far behind), `dec-tui` in ch.9. Browser is planned second client; UI is a client of a language-neutral event stream; backend owns audio I/O (mic muted while tutor speaks); highlight clock must be measured early; font size = terminal setting.
- **UI (open, user asked about bubbletea):** User works in Ghostty (TERM_PROGRAM=ghostty) and asks whether bubbletea can change the font for bigger text. Facts: a TUI cannot set font size (terminal setting); kitty text sizing protocol (OSC 66) would allow scaled text but Ghostty only has parsing merged and the implementation issue (#10333) is open, so not usable now. Options: TUI + larger terminal font (Ghostty `font-size`), or browser UI (CSS font size, syllable highlighting later, echo cancellation, exact playback clock). Design rule: UI is a client of a language-neutral event stream, so TUI and web can both exist; with a TUI the Go backend must do audio I/O itself (mic capture as in `ears/audio`, playback via ffplay or a Go audio lib; mute mic while speaking).
- **D1 (leaning, earlier note, now decided above): Go, reusing `~/projects/privat/agentic-office`** (user's working Go implementation; module `github.com/mrsimpson/agentic-office`, go 1.27). Findings from reading it:
  - `client/ears`: whisper.cpp linked statically via cgo (Metal + Accelerate on macOS, built by `make whisper` at a pinned commit), Silero VAD via whisper.cpp streaming API (32 ms windows, EndSilence default 500 ms, TurnSilence 1.8 s), Whisper initial prompt from vocabulary, model catalogue + download (`models.go`), audio source abstraction with 20 ms 16 kHz mono frames (mic via external recorder, or WAV file), `fakewhisper` build tag for tests, `Report` with timing measurements (end of speech -> final text).
  - `client/voice` + `scripts/voice-out`: TTS is an **external program per sentence** (text on stdin): Piper via `uvx --from piper-tts==1.9.0` (the only Python in the project; default voice de_DE-thorsten-medium), Kokoro via python script, system speech as fallback. No streaming, no word timings, process start per sentence -> not suitable for <3 s turns and word highlighting.
  - No in-process LLM client (agents run via ACP); no SQLite.
  - Tests: contract tests, e2e tests driven by WAV files, architecture tests, arc42 docs with evidence file.
  - Reuse candidates: ears (VAD, whisper, models, audio source), config/report patterns, test approach. Gaps to build: in-process TTS with word timings, LLM client (OpenAI-compatible: Ollama/LM Studio/OpenAI), tutor/judge/validator, SQLite store (pure-Go `modernc.org/sqlite`, no cgo), web UI.
  - `github.com/k2-fsa/sherpa-onnx-go` and `-go-macos` exist (v1.13.8) -> Piper TTS (German voices) in-process without Python; word timings unverified (idea: run local Whisper on synthesized audio for word timestamps).
  - UI: user says no highly interactive UI needed. Options: small web page served by the Go binary (audio I/O in browser: AEC + exact playback clock for highlighting) or bubbletea TUI (already used in agentic-office).
- **D7 (revised, user input):** LLM-as-judge is acceptable and wanted for *semantic precision* (grammar, case/article, word choice, meaning), as long as it is strict, not forgiving: structured verdict (errors with span + category + corrected sentence), temperature 0, explicit rubric. Deterministic word-level diff + STT confidences remain for the *repeat-the-corrected-sentence* step, because the judge only sees the STT transcript (which may already be autocorrected). => Hybrid: LLM judges content, deterministic check verifies the repetition against the LLM-provided target.
- **D9 (revised, user input):** Learners pause long while speaking -> end-of-speech detection must be tolerant: longer, adaptive silence timeout (level-dependent), optional semantic end-pointing (utterance completeness), speculative STT/LLM during pauses that is cancelled if the student resumes, explicit "done" fallback. Latency budget <3 s measured from *confirmed end of turn* to start of agent audio (to be confirmed with user); the silence wait is reported separately.

### Findings (verified 2026-12-15)
- **Kokoro-82M does NOT support German** (langs: en-US, en-GB, es, fr, hi, it, ja, pt-BR, zh). Not usable for German tutor voice; could only voice English fallback/explanations.
- **Piper has German voices** (rhasspy/piper-voices de_DE: thorsten, thorsten_emotional, eva_k, karlsson, kerstin, mls, pavoque, ramona).
- **NVIDIA Parakeet-TDT-0.6b-v3** supports German + English (25 EU languages, auto language detection) – candidate STT next to Whisper (MLX ports exist; to verify in spike).
- System python is 3.14 -> ML wheels may be missing; use `uv` with pinned Python 3.12/3.13.

### Completed
*None yet*

## Plan
*Entrance criteria:*
- Architecture documented (components, STT/LLM/TTS provider abstractions, data flow, tech stack)
- Key technology decisions recorded in Key Decisions
- User confirmed architecture

### Strategy
Walking skeleton first, with fakes for every port, then replace the fakes by real engines one at a time. Risky assumptions are checked early in timeboxed spikes; each spike ends with a recorded result (evidence file, ADR update if a decision changes). The design constraints in `.vibe/docs/design.md` apply from the first line of code; the architecture test guards the package layout of chapter 5.

### Tasks
**M0 Scaffolding** (no spike dependency)
- [x] Go module, `Makefile` (build, test, arch), pinned whisper.cpp build copied and adapted from agentic-office. Acceptance: `make build` and `make test` pass on an empty skeleton. (Done in the Code phase; the whisper.cpp build moves to M3 where it is first needed.)
- [x] One doc file per package under `app/` so that every path of chapter 5 is a Go package; architecture test copied and adapted from `agentic-office/tests/architecture` (with its violation fixture), run by `make arch`. Acceptance: `make arch` passes; a deliberate violation fails it.

**M1 Spikes** (timeboxed; results into the evidence file; may update ADRs and risks)
- [ ] S1 Speech recognition vs. learner errors (`risk-stt-masks-errors`): recorded sentences with deliberate errors through the local recognizer, with word confidences and without priming. Exit: rate of masked errors per model; decide threshold or approach for strict verification.
- [ ] S2 End-to-end latency (`risk-latency`, `dec-turn-pipeline`): sentence-level STT during a pause, first-sentence latency of an Ollama-style LLM, first audio of TTS. Exit: measured time from confirmed end to first audio on the dev machine; one vs. two LLM calls for judge and reply compared.
- [ ] S3 Word timings and playback clock (`risk-word-timing`): timings from the TTS engine, from alignment by the local recognizer, and by estimate; accuracy of the playback position on macOS. Exit: measured highlight offset per source; choose the default.
- [ ] S4 Embedded LLM (`risk-engine-clash`, `risk-embedded-model`): llama.cpp loaded through purego next to the static whisper.cpp, versus a child process; candidate small models on speed and judging quality with a test set. Exit: working loading technique and a recommended model per device class.
- [ ] S5 Structured LLM answer (`risk-structured-llm`): verdict, expected result, intent and reply in one answer, streamed; malformed-answer fallback. Exit: format and call structure for ADR 0006 consequences.

**M2 Walking skeleton with fakes**
- [x] Learner model (`app/learner`): pure, with test vectors as plain files. Acceptance: evidence updates proficiency, error patterns and vocabulary reproducibly; constraints and difficulty target derived. *(Cycles 1–2, judged. Deviation: level-from-evidence / proficiency is deferred to M4 — the CEFR assessment method is an open product decision; vocabulary, error patterns, constraints and difficulty target are done.)*
- [x] Conversation state machine (`app/conversation`): pure `Step`, modes, deterministic verification, intent handling, fallback for malformed LLM answers. Acceptance: scripted input sequences produce the expected effects; the verification loop cannot end through the LLM. *(Cycles 3–9, 12, judged: modes listening/awaiting-llm/correcting, deterministic repeat check, malformed fallback, verdict-correct, repeat-target command, no-empty-speak. Deviation: intent handling / redirecting is deferred to M4 with the adaptation loop — no replying mode by user decision, recorded in the evidence file.)*
- [x] Session (`app/session`) with fake voice, LLM and store; event stream and commands (`app/session/ui.go`). Acceptance: a headless scripted session runs end to end and emits the events in order, with timing events per stage. *(Cycles 10–13, judged: conductor with merged InputSource, fake voice/LLM/store, injected clock, event stream with timing events, command routing incl. repeat-target and listen-again. The UI-side command sink arrives with the TUI cycle.)*
- [x] Minimal terminal UI (`app/tui`): transcript, turn state, key commands. Acceptance: renders the events of a scripted session at a large font width. *(Code phase increments C1–C3, judged: pump/shell/Model, composition root with single-consumer shutdown; wrapping and command routing in the D cycles.)*

**M3 Voice input**
- [ ] Microphone and WAV audio sources, voice activity adapter and speech-to-text adapter adapted from agentic-office `ears`; model manager for these models. Acceptance: WAV-driven tests produce sentence events; endpointing rules (sentence end, turn end, adaptive timeout) tested with synthetic probability sequences, including a long pause that must not end the turn.

**M4 LLM and adaptation**
- [x] HTTP LLM adapter for OpenAI-compatible endpoints (local server first; remote only by explicit configuration); structured answer per S5. Acceptance: contract tests pass against a fake server and a real local server. *(Code phase increment A + D1–D6 cycles, judged: strict-first extraction with lenient fallback, bounded/redacted error excerpts, history, scenario prompt, reasoning_effort knob; verified against omlx/Qwen live runs and endpoint probes.)*
- [ ] Adaptation loop: difficulty check and bounded regeneration. Acceptance: a reply above the target is regenerated at most once; latency cost measured.

**M5 Voice output**
- [ ] TTS adapter, word timing adapter and playback adapter per S3; sentence splitter and streaming from LLM to playback. Acceptance: words highlighted in step with audio within the measured offset; playback starts with the first sentence; cancellation stops all stages.

**M6 Persistence**
- [ ] Store port and SQLite adapter with a user on every row, plain SQL migrations, learner profile and evidence. Acceptance: shared contract tests for the port; profile survives restart.

**M7 First start and capability test**
- [ ] Model manager with catalogue, pinned checksums, progress events; capability test command reporting per-stage latency and the 3 s verdict. Acceptance: clean first start downloads and verifies models; the test reports a verdict (`qs-capability-test`).

**M8 Embedded LLM**
- [ ] Embedded LLM adapter per S4. Acceptance: a session runs without any LLM server (`qs-packaged-install`).

**M9 Language packs and hardening**
- [ ] Language pack and locale format; first pack for the first language pair, with no user-visible string or language branch in code. Acceptance: adding a second pack needs data only (`qs-add-target-language`).
- [ ] Offline and opt-in checks: zero outbound requests in default configuration after models are present; remote adapter inactive unless named (`qs-offline-session`, `qs-remote-opt-in`).
- [ ] Acceptance run of the feature criteria F1–F6 with test sets (faulty sentences, deviating repetitions).

### Dependencies and order
M0 -> M1 (S1, S2, S3, S5 can start with the dev machine tools; S4 independent) -> M2 -> M3, M4, M6 in parallel after M2 -> M5 (needs S3, M4) -> M7 -> M8 (needs S4) -> M9. M2 can start while spikes run; spike results may change port contracts, so contracts are frozen only after M3 to M5 have used them.

### Risks of the plan
- Spike results may invalidate a decision (for example the latency or the embedded loading technique); ADRs are updated and the affected milestone re-planned.
- Port contracts for streaming data may need rework; mitigated by building them against two adapters (fake and real) before freezing.
- Native build time and the pinned tool chain may slow iteration; keep fakes as the default in tests.

### Completed
*None yet*

## Code
*Entrance criteria:*
- Implementation plan with ordered, testable tasks exists
- Design documentation is in place
- User confirmed the plan

### Tasks
Code tasks follow the milestones M0 to M9 of the Plan section; each milestone becomes a block of tasks when it starts.

**M0 Scaffolding**
- [x] Go module `github.com/mrsimpson/talk-to-learn` (go 1.27; module path is an assumption, change it if the repository lives elsewhere), `Makefile` (`build`, `vet`, `test`, `arch`, `check`), `.gitignore` (anchored patterns: an unanchored `models/` also ignored `app/models`, which made the arc42 path check fail), `.arc42ignore`.
- [x] One `doc.go` per package of chapter 5 (28 packages) and `app/main.go`; `scaffold.go` with blank imports in the 12 consumers so that the declared `requires` are imported until real code uses them (delete each import when it is used).
- [x] Architecture test copied from agentic-office to `tests/architecture` (parallel-test rule dropped, build tags removed, doc comment adapted), with its violation fixture; `make arch` runs `arc42 validate --strict` (pinned 0.38.0) and the test. Verified: `make arch` and `make test` pass; a deliberate import of an adapter from the conversation fails `TestArchitecture`.

**M2 Walking skeleton with fakes — progress (Code phase)**
- Increment A (openai adapter, judged PASS): OpenAI-compatible LLM client behind `session.LLM` — structured-verdict extraction, bounded response and error excerpts, temperature 0.
- Increment B (pump+shell, judged PASS): `tui.Pump` as the merged, goroutine-safe input source; `tui.Shell` as the goroutine-free line/event core.
- Increment C1 (model+wiring, judged PASS): `tui.Model` as the key/event adapter (Enter submits, q/ctrl+c cancel, r/l commands); includes the judge-verified test typo fix.
- Increment C2 (composition root + smoke): `app/main.go` wires pump → pumpSink → Shell → Model → `tea.NewProgram` (no signal handler; WindowSizeMsg resizes) with a real `session.Session` conductor in a goroutine, the openai client behind a `context.WithTimeout` wrapper, silent-voice and no-op-store stubs and the real clock; the listener marshals events via `program.Send` behind a done guard, and shutdown is ordered (cancel → await conductor → pump.Close → Quit). Flags `-llm-base`, `-llm-model`, `-llm-timeout`; the key comes from `OMLX_KEY` only. `make run` added; the headless smoke suite exercises the same wiring. Judge verdict FAIL: the shutdown had two receivers for one `runDone` value — the binary never exited after q/Ctrl-C (judge's live pty repro).
- Increment C3 (composition root extracted, judged PASS): the wiring moved to `app/run` (owned by bb-app's path — no chapter-5 change; package main is a thin wrapper) with the single-consumer shutdown (conductor: Run → Quit → send on a buffered channel; main is the sole receiver; pump.Close only after the conductor is proven gone). Four headless shutdown tests pin it; the re-judge's discrimination proof reconstructed the old choreography and the tests failed with the deadlock message. Live pty re-verification: q and Ctrl-C exit 0 in ~3 ms.
- Live run 1 (user, 2026-12-16, text modality against omlx/Qwen4-35B-A3B): the correction loop, the deterministic repeat-exit (no LLM call on a matching repetition), the visible failure + malformed fallback and the clean exit all worked; findings: replies truncated at ~78 chars (no wrapping), unparseable JSON on simple sentences, and a stateless per-turn model that could not lead a scenario.
- Cycles D1 + D1.5 (openai parser, both judged PASS): strict-first extraction with a lenient fallback for the fixed 3-key schema (recorded live failure: unescaped ASCII quotes inside German replies); the decline rule narrowed to genuine reply continuations (escape-parity, no `{`, no second object); whitespace-tolerant bounds; a truncated reply is a visible error. Residual probes A/C/D/M documented below.
- Cycle D2 (history + scenario, judged PASS): `LLMRequest.History` with module-owned `Message` types; the conductor logs every stepped transcript as `user` and every spoken batch as ONE joined `assistant` message; the pre-append history snapshot keeps request #1 history-free and the log `[user, assistant]`; the adapter maps history between system and transcript; the systemPrompt was rewritten as a scenario-conducting tutor (pins: lowercase "scenario", the `\"` escape rule, "German"/"in German", one compact single-line object, keys in order with reply last, no examples, typographic quotes forbidden, single quotes allowed); the unpinned `"verdict"` early-return clause was dropped (probe B pinned).
- Cycle D2.5 (prompt, judged PASS): a wrong verdict's reply must not ask a new question — the live probe showed a question competing with the target; the rule is now in the prompt.
- Cycle D3 (view wrapping, judged PASS): the Model wraps at the window width (rune-count greedy, hard-break oversized words, markers counted) — live run 1's ~78-char truncation is fixed; Shell.View and Render stay verbatim (the wrap lives at the tea boundary). D3b queues the judge's boundary pin (a space at exactly the width).
- Cycle D4 (repeat-match continuation, judged PASS): a correct repetition ends the correcting loop deterministically AND continues the conversation (awaiting-llm + request-llm with the repeat) — live run 2's silent dead end is fixed; the reconstruction discipline was verified (no weakened pins, invariant vectors byte-identical).
- Cycle D5 + D5b + D6 (adapter hardening + knobs, all judged PASS): D5 (8c32e6e/39acc7a/58bb10b) redact-before-cut, short-key cap, DEL/C1/invalid-byte filter; D5b (271829e/3fa7c82) the double-echo window-edge fragment strip; D6 (a65edca/ed0c579) the reasoning_effort knob (flag default "low" per the S2-lite matrix) and the ellipsis-survives-the-strip fix. Judge residuals recorded: the exactly-readCap ellipsis edge (cosmetic, safe side — WHY note added) and the flag help's empty-value escape (documented). Process rule adopted in design.md: tree-wide gates green before any --no-verify RED commit.
- Endpoint probes (2026-12-16, omlx/Qwen): consecutive same-role messages (user,user / assistant,assistant — which the pinned log rules produce after match batches, LLM failures and repeat-target) are TOLERATED (HTTP 200, valid JSON); plain-text assistant history did NOT induce prose (the JSON schema held). The D2 judge's two P2 risks are verified non-issues on this deployment; the strict-template-server debt stays below.
- ~~Debt (hardening cycle 2): extraction-window/candidate bound for the quadratic scan; API-key redaction in error excerpts; rune-safe excerpt + control-byte filter~~ — PAID (fa43a76/b953a4b: window+candidates, redaction, rune-safe cut; D5: 8c32e6e/39acc7a/58bb10b straddle+short-key+DEL/C1/invalid-bytes; D5b: 271829e/3fa7c82 window-edge fragment). Remaining P3s: the strip can drop the truncation ellipsis (judge's two-line fix folds into D6); the 3fa7c82 commit text overclaims "key-material-only" loss (bounded by len(key)-1, coincidental suffixes possible — reword on any squash). Surface sink errors from key commands. `PasteMsg` ignored. ~~Viewport/tail + AltScreen~~ — wrapping LANDED (D3+D3b); the viewport/tail/AltScreen decision for long transcripts remains open. Prompt language → M9 language packs. LLM timeout sizing: S2-lite data recorded above; D6 adds the reasoning_effort knob (default "low").

### Known debt (from TDD judges, to be driven by RED cycles)
- ~~Conversation: a wrong verdict with an EMPTY target enters correcting~~ — PAID in cycle 7 (49fd50f): malformed now includes targets that normalize to "", fallback per ADR 0006.
- ~~Conversation: the wrong-verdict path with an EMPTY reply emits `speak("")`~~ — PAID in cycle 9 (2d5f39d): the machine never emits a speak effect with empty text ("empty" means exactly ""; whitespace is spoken verbatim, text cleanup belongs to the speech adapter).
- Conversation: the correcting branch assumes `normalize(Expected) != ""`, and the "never speaks empty text" guarantee holds only for states produced by `New()` and `Step`. If states are ever rehydrated from storage (event stream, ADR 0005), the rehydration must guard the assumption; the conductor only ever holds machine-produced state and pins it with an assertion that the fake voice never receives empty text (no filter — a filter would hide a machine regression).
- ~~Conversation: an llm-answer with verdict "correct" is not yet handled (the machine stays in awaiting-llm)~~ — PAID in cycle 8 (056671c): correct ends the request cycle (reply spoken verbatim, target ignored, empty reply ends it silently); the fallback shares the endRequestCycle helper. When an evidence effect is added, include a correct-vs-malformed contrast case (today both are observably identical).
- MVP command set (user decision 2026-12-16): **repeat-target** (machine-level: in correcting mode the machine re-emits speak(Expected); no-op in other modes and for unknown commands — `Input` gains a named `Command` field so commands stay distinguishable and vectors can pin them) and **listen-again** (session-level: replay the tutor's last spoken text verbatim; the conductor keeps the last spoken text — the "session holds no state" doc comment is relaxed in that cycle, the machine state stays untouched so existing vectors keep passing). The **done** key (F3) is deferred to M3, where end-of-turn is real voice endpointing. Command input path (cycle-11 judge guidance, to pin in the command cycle's RED): prefer ONE merged input-source port returning tagged plain-data inputs (voice turn-end or UI command), with the merge of goroutines happening inside adapters — channels stay out of the contract (ADR 0001 §6), the headless script stays deterministic.
- Command-cycle decisions (cycle-12 judge, agreed 2026-12-16): the session owns its command vocabulary and maps repeat-target to conversation.CommandRepeatTarget — listen-again must NOT become a conversation.Command constant (ownership inversion). Every machine step publishes a state event, no-ops included (suppressing would make the conductor diff states — duplicating machine knowledge; an unchanged state event is idempotent for the TUI); session-level commands do not step and publish no state event. The session rejects unknown commands itself with a visible drop event — never rely on the machine's silent no-op. listen-again pins: no machine step, no state event, tutor-text and speak verbatim, and a defined behavior when nothing has been spoken yet. The barge-in mechanism is re-expressed through the merged input source in the command cycle (the sanctioned retirement of the provisional Voice.Pending), preserving the existing coverage.
- Session conductor decisions to pin in its first RED cycles (from the cycle-8 judge, agreed 2026-12-16):
  - An LLM failure or timeout is fed to the machine as a malformed llm-answer (empty verdict), so the fallback ends the request cycle; no new Input kind for the MVP.
  - Barge-in (a transcript while awaiting-llm): the M2 conductor drops it and emits an event so it stays visible; full interruption semantics come with the real voice (M3+, ADR 0003 cancellation).
  - The effect executor switches exhaustively on Effect.Kind with a defined reaction to unknown kinds; effect order is the order Step returned them.
  - Event delivery between session and UI must respect design.md ("no engine types, channels or callbacks in a port contract"): decide the mechanism in the session cycle (an if-ui interface with plain-data methods is the established port pattern; a func field or channel in the contract is not).
  - The event stream serializes Inputs: the Input.Answer omitempty/omitzero decision (debt above) must be made in the same cycle.
- Conversation: `Input.Answer` has no `omitempty`/`omitzero`; decide before any encoder (event stream, conductor) serializes inputs.
- Conversation: decide whether an attempt counter belongs in `State` (bounded retries) in its own RED; the byte-equal defaults vectors would need the update in that commit.
- Conversation: after the repeat-check passes, an effect to record judged evidence (adaptation loop) is not yet specified; the pinned `[speak(reply), speak(target)]` vector must then change in its own RED.
- Learner: `Derive`'s collection copying is untested (aliasing in either direction); wrong evidence without an error pattern is silently dropped; known words stay known after errors; re-applied evidence accumulates (by design); the A1/6-word default has no product record yet (evidence file or design note when the level table arrives).
- Session: the drain-keeps-commands guarantee lives in the fake, not the conductor (the conductor drains whatever `DrainTurnEnds` returns) — the M3 pump implementation needs its own test that the drain keeps commands queued.
- Session: an input of an unknown kind is ignored silently (no default branch); consider `dropped{unknown-input}` when the M3 pump arrives.
- Session: `lastSpoken` is set only after a successful speak — unpinned today (a speak error ends Run). Observable from M3 on, where cancelled or barged-in speech returns without ending the session: pin it then (cut-off speech + listen-again) and decide what a partly spoken text means.
- OpenAI parser residual risks (D1.5 judge's probes, documented not pinned): A — a trailing text containing `{` keeps a false object end (truncated reply, no error); C — the lenient reply bound swallows trailing prose containing `"}`; D — truncation after a stray quote-brace reads as success; M — a malformed first object before a valid second one can flip the verdict. Pin one when a live run hits one.
- `brot.wav` provenance (M3.1b judge, P3): generated with the macOS system voice `say -v Anna`; its redistribution terms were not verified and the README records them — regenerate with a permissively licensed TTS (e.g. Piper de_DE) before the first push if the terms matter. The repo has no push remote yet.
- Whisper merge across segment boundaries unexercised (M3.1b re-judge, residual): the fixture has one segment; a multi-segment utterance and a punctuation-only token with a leading space are unverified — pin when a longer fixture or a live run hits one.
- History: unbounded — cap once S2 measures token costs (trajectory estimate: ~60–80 tokens/turn, ~1k prompt tokens after 10 turns; a server context ≤2048 or small parallel slots are the tighter limit). Record `usage.prompt_tokens` per turn in the next live run.
- History roles: the pinned log rules produce consecutive same-role messages (user,user after match batches and LLM failures; assistant,assistant after repeat-target). Verified TOLERATED by omlx/Qwen's template (probe 2026-12-16); strict-template servers (llama-server with Gemma/Mistral Jinja) may reject them — if such a server is ever configured, merge adjacent same-role messages in the adapter's wire mapping (the conductor log stays as pinned).
- History imitation: assistant messages are plain spoken text, not the model's JSON. Verified NON-ISSUE on Qwen + the current prompt (probe: plain-text history still yielded schema JSON); if a future model imitates the prose, add one prompt sentence (previous assistant messages are what the learner heard; every answer is still the JSON object).
- Session: a speak failure mid-batch loses the batch's already-successful speaks from history (latent — Run exits on step errors today; matters only if error recovery is added).
- TUI (D3b judge, cosmetic): a line of exactly width+1 runes whose last rune is a space wraps to an empty trailing line (before D3b: a whitespace-only line — not a regression; trim the empty remainder if it ever shows on screen).
- Prompt watch item (probe 3, live): on a wrong verdict the reply opened with "Korrekt:" while quoting the correction — ambiguous phrasing; D2.5's no-new-question rule addresses the competition, the phrasing is a model-quality watch item for the next live run.
- ~~Conversation (live run 2, 2026-12-16): the repeat check's MATCH ends the loop in SILENCE~~ — PAID in cycle D4 (dfb8088): a match returns awaiting-llm + request-llm(repeat) — the exit stays deterministic, the conversation continues. Watch in the next live run: the reaction costs one more LLM round trip (~9 s — the wait MOVED after the correct repeat, it did not vanish), and at temperature 0 the LLM could still judge the verified repeat wrong (an "unfair" re-loop; accepted risk, pinned in the test header).
- S2 (live run 2 data): the LLM stage took ~9 s on the scenario prompt (8951 ms, 9621 ms) versus 1.3–1.6 s for the earlier judge-only prompt in the endpoint probes — the scenario instructions make the reasoning model think longer. The 3 s target is at risk with this prompt; S2 must measure with the scenario prompt and weigh model choice, reasoning effort, prompt size and streaming (ADR 0003 shows first tokens earlier).
- Model quality (live run 2, note only): one reply mixed du/Sie ("deine Reiseberaterin: Wohin möchten Sie reisen"); the prompt does not fix the register — an S5/prompt-tuning watch item, not a code defect.
- Spikes: the omlx endpoint is verified (key from `OMLX_KEY`, 1.4 s single-turn with the structured prompt — a promising S2 data point against the 3 s target); S2's whisper/piper side and S1's recordings (the 13-sentence corpus in the session log, 2 takes each) remain open.

- [x] Pre-commit (user request 2026-12-16): versioned `.githooks/pre-commit` runs `make pre-commit` = `lint` (gofmt check, `go vet`, golangci-lint if installed) + `arc42` (arc42 validate --strict, pinned 0.38.0) + `test` (includes the architecture test); `make hooks` sets `core.hooksPath` to `.githooks` (done in this clone; each clone runs it once). Verified: an unformatted file and an unresolved arc42 reference both block the commit. Note: the hook checks the working tree; the arc42 path check resolves only git-tracked files, so new files must be staged; `.githooks` is listed in `.arc42ignore`.

- [x] Docsite (user request 2026-12-16), modeled on agentic-office but minimal: Starlight site in `docs/site` (`make docs`, `make docs-serve`); pages come from `README.md` (start), `docs/developers/*.md` and `docs/architecture/decisions/*.md`; the architecture is the output of `arc42 build` (pinned 0.38.0) added to `dist/architecture/`, with a link back and with chapter 9's links to the decision records rewritten to the site pages; link validation fails the build. `make docs` was renamed: the strict arc42 validation is now `make arc42` (used by `make arch` and `make pre-commit`). GitHub Actions: `.github/workflows/ci.yml` (job check = `make pre-commit`, job docsite = `make docs`), `.github/workflows/docs.yml` (publishes `docs/site/dist` to branch `gh-pages` through `scripts/publish-docs.sh`; GitHub Pages must be set to serve `gh-pages`, root). Skills for maintaining the docs: `.claude/skills/docs-diataxis` and `.claude/skills/arc42-language` (+ `skills-lock.json`), `AGENTS.md`, `docs/developers/{build-and-test,maintain-the-docs}.md`. Not done (agentic-office has them): PR preview sites, architecture review workflow, agent files (`llms.txt`), theme and logo.

**M3 Voice input — progress (Code phase)**
- Cycle M3.1 (whisper.cpp STT adapter): RED 688dac1 + GREEN 2fa8ac8. The `if-stt` port (`app/voice/stt.go`: plain-data `Word{Text,Start,End,Confidence}`, `Transcript{Text,Words}`, `STT.Transcribe(ctx, samples)`), pinned by a contract suite against a fake; the `app/whisper` adapter loads the model (language `auto` per F1, whisper's own VAD OFF — endpointing is the voice block's job), runs the Process + NextSegment loop. Real-model test gated by `TALK_TO_LEARN_MODELS` (verified: the generated fixture "Ich möchte ein Brot kaufen." transcribed; skips cleanly without the variable, so tests never need a real model per design.md). Build wiring: whisper.cpp pinned at 727d3e7 (copied from agentic-office, gitignored), Makefile `whisper` target (clone-at-pin, cmake Release, native marker), CGO flags exported, `build`/`lint`/`test` depend on it — a fresh clone or CI runner provisions itself on first make; the Makefile is the single entry point (bare `go test` outside make fails on whisper.h, as in agentic-office).
- M3.1 judge verdict **FAIL** (no test semantics changed; gates and wiring sound — but the port's central promise, words WITH timestamps, was not delivered): P1 — token timestamps never enabled (`SetTokenTimestamps` missing → every word at −10 ms, which satisfied the original `End >= Start` pin vacuously), special tokens (`[_BEG_]`, `[_TT_86]`) leaked into Words, sub-word pieces ("Br"+"ot") unmerged; P2 — `Transcribe(nil)` panics inside the binding (`&data[0]`); P3 — single-caller property undocumented, `make vet`/`make arch` missing the whisper dependency, `brot.wav` provenance unrecorded.
- Cycle M3.1b (judge fixes; re-judge **PASS**): RED e30f1bb + GREEN 4be0f2a. New pins: exactly five merged words ("Ich", "möchte", "ein", "Brot", "kaufen."), `Start >= 0` floor, `End > Start`, no bracket characters, non-decreasing timestamps; empty audio rejected visibly (contract rule added to `if-stt` — the fake implements it, the adapter pins enforce it); sub-second audio answered visibly and well-formed. GREEN: `SetTokenTimestamps(true)`; `IsText` filter; the merge rule (a token with a leading space starts a word, a piece without one extends it, punctuation rides with its word, confidence = minimum of the pieces); the empty guard; the single-caller WHY on `Client`; `vet`/`arch` gain the whisper dependency (`run` is covered through `build`); `testdata/README.md` records the fixture provenance.
  - Re-judge verdict **PASS**: no test semantics changed (GREEN touched only production files, the Makefile and the README); discrimination proven against six reconstructed mutants — A (no `SetTokenTimestamps`), B (no `IsText` filter), C (no merge), D (no empty guard) all fail the strengthened pins; the two M3.1b survivors (E: dropped end update, F: confidence from the last piece) are paid by the test-only cycle 3ed62e5: "Brot" pinned to `End >= 1.1 s` (the end mutant measures 1.01 s — the re-judge's suggested 1 s floor would have missed it) and `Confidence < 0.99` (the confidence mutant measures 0.993); both verified dead against scratch reconstructions. Measured words: Ich 0–220 ms (0.813), möchte 220–670 (0.989), ein 670–880 (0.930), Brot 880 ms–1.18 s (0.979 = min of the pieces), kaufen. 1.18–1.72 s (0.792). P3s paid: single-caller WHY, vet/arch deps, fixture provenance (+ trailing newline). M3.1 + M3.1b + carry are JUDGED and closed.
- Cycle M3.2 (Silero VAD) next: the `if-vad` port at `app/voice/vad.go` ("the speech probability of one window of audio", chapter 5), `app/silero` implementing it via whisper.cpp's streaming VAD API (32 ms windows = 512 samples, threshold + negative threshold, `reset_state` at load and between utterances — without it the first sentences get random probabilities, seen in agentic-office tests). The endpointing rules (sentence end, turn end) live in the voice block per chapter 5 and are tested with synthetic probability sequences in their own cycle (M3.4, with F3's hesitation tolerance).

**M1 Spikes** (next; order and prerequisites agreed 2026-12-15 as proposal: S2 first, because the 3 s latency target is the biggest risk)

### S2-lite probes (2026-12-16, omlx/Qwen4-35B-A3B-oQ6e-mtp, temperature 0 — full scenario prompt)
| probe | result |
|---|---|
| P1 baseline non-stream | 5.8–9.6 s wall, 242 reasoning tokens, JSON ok |
| P2 streaming | TTFT reasoning **0.46 s**, TTFT content 4.8 s (reply is the LAST schema key by design) |
| P3 `/no_think` in user message | ignored (193 reasoning tokens) |
| P4 `max_tokens: 150` | 3.0 s but **empty content** — reasoning ate the budget; the cap must never be low |
| P5 short judge-only prompt | 2.7 s, 60 reasoning tokens — prompt size matters, but it drops scenario leadership |
| P6 mid-conversation (4 history msgs, thinking ON) | 3.0 s, 87 reasoning tokens — **history is not the cost; reasoning volume is** |
| P8 `/no_think` in system | ignored |
| **P9 `chat_template_kwargs: {"enable_thinking": false}`** | **1.6 s, 0 reasoning tokens — but quality collapsed** (Q-matrix: 2/5 prose instead of JSON, 1 false "wrong" on correct German) → unusable |
| P10 `reasoning_effort: "low"` | 3.7 s control; **L-matrix 5/5 valid JSON, 5/5 correct verdicts, scenarios kept; 2.3–4.5 s, mid-conversation 2.3–2.5 s — under the 3 s target** |

**Conclusion**: `reasoning_effort: "low"` is the latency/quality sweet spot (D6 will make it a config knob, default "low"); first-turn scene construction still edges over 3 s (3.4–4.5 s) — acceptable, and the formal S2 (end-of-turn → first AUDIO) waits for M3/M5 real voice. Streaming gives a perceived-latency lever (reasoning progress from 0.46 s) for the M4/M5 UI. Data recorded for ADR 0003 and the S2 exit criteria.
Environment check 2026-12-15: no Ollama or LM Studio found on the dev machine (`which ollama` empty; nothing answers on ports 11434 and 1234). `uv`, `node`, `ffmpeg`, Go 1.27 are present; whisper.cpp is not built in this repository yet.
- [ ] S2 End-to-end latency (`risk-latency`, `dec-turn-pipeline`) — **first**. Prerequisites: an OpenAI-compatible LLM server on the dev machine (Ollama or LM Studio; to be installed or pointed to by the user), whisper.cpp build (pinned, copied from agentic-office), a Piper German voice. Output: measured time from confirmed end of turn to first audio; one vs. two LLM calls for judge and reply compared. Result goes into the evidence file and ADR 0003.
- [ ] S1 Speech recognition vs. learner errors (`risk-stt-masks-errors`). Prerequisites: whisper.cpp build and models (small, large-v3-turbo, large-v3-turbo-german from the agentic-office catalogue); recordings of sentences with deliberate errors (to be recorded by the learner, or synthesized as a first approximation). Output: rate of masked errors per model; decision on thresholds or approach for strict verification.
- [ ] S5 Structured LLM answer (`risk-structured-llm`). Prerequisite: the LLM server of S2. Output: answer format (verdict, expected result, intent, reply), streaming approach, malformed-answer fallback; updates ADR 0006 consequences.
- [ ] S3 Word timings and playback clock (`risk-word-timing`). Prerequisites: Piper voice, whisper.cpp, macOS audio playback. Output: measured highlight offset per timing source; default source chosen.
- [ ] S4 Embedded LLM (`risk-engine-clash`, `risk-embedded-model`). Prerequisites: llama.cpp libraries, candidate small GGUF models, whisper.cpp build in the same program. Output: loading technique (purego, child process or static) and recommended model per device class; updates ADR 0004.
- Open question to the user: which LLM server and model should be used for S2 and S5 (install Ollama, or an existing LM Studio)?

### Completed
*None yet*

## Finalize
*Entrance criteria:*
- All planned code tasks complete and tests passing
- MVP works end to end (voice in → transcript → LLM → TTS → highlighted display → correction loop)

### Tasks
- [ ] *To be added when this phase becomes active*

### Completed
*None yet*



---
*This plan is maintained by the LLM. Tool responses provide guidance on which section to focus on and what tasks to work on.*
