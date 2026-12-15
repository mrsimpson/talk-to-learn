# 2. Use a terminal UI (Bubble Tea) as the first user interface

Date: 2026-12-15

## Status

Accepted

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision `dec-tui`.

## Context

The learner talks to the application, and everything spoken is shown on screen with word-level
highlighting (syllable level later). The author states that the UI does not need to be highly
interactive: a transcript, the current sentence with highlighting, the state of the turn
(listening, thinking, speaking) and a few keys.

Decision drivers:

- **Quick iteration** on the voice pipeline and the conversation logic. The UI must not slow it down.
- **Working code to start from.** `agentic-office` has a TUI that the author likes. It uses
  `charm.land/bubbletea/v2` and `lipgloss/v2` and contains a model/update/view structure, a tick
  loop, styles for light and dark terminals, helpers for fitting and cutting text by cell width,
  a transcript with scrolling, a wide and a narrow layout, and key dialogs.
- **Large text.** Bigger fonts may help the learner. A terminal UI cannot set the font; the
  terminal does (Ghostty: `font-size`). The kitty text sizing protocol would allow scaled text,
  but Ghostty has only merged parsing and the implementation issue (#10333) was open on
  2026-12-15.
- **Client-server later.** The author may split the application into client and server later.
- **Later highlighting at syllable level** and richer layout.

Alternatives considered:

- **Browser page served by the Go binary.** CSS for fonts and layout, exact playback clock for
  highlighting, echo cancellation from the browser, a natural path to client-server. Needs
  JavaScript for audio capture and playback, and the existing TUI work is not reused.
- **Native desktop shell (for example Wails or Fyne).** Same layout freedom as the browser, but
  adds a toolchain and a runtime, and stays local-only.

## Decision matrix (Pugh)

A Pugh matrix on a three-point scale. The datum is the terminal UI: **+1** means better than the
terminal UI, **0** the same, **-1** worse. The weight (1 to 3) is the importance of the criterion;
the author named quick iteration and reuse as decisive, and mentioned client-server and a
low-interaction UI as expectations.

| Criterion | Weight | TUI (datum) | Browser page | Desktop shell |
|---|:-:|:-:|:-:|:-:|
| C1 Speed to a first working version | 3 | 0 | -1 | -1 |
| C2 Reuse of the `agentic-office` UI code and patterns | 3 | 0 | -1 | -1 |
| C3 Fit for a low-interaction UI | 2 | 0 | 0 | 0 |
| C4 Path to client-server later | 2 | 0 | +1 | -1 |
| C5 Font and layout flexibility | 1 | 0 | +1 | +1 |
| C6 Precision of the highlight clock | 1 | 0 | +1 | +1 |
| C7 Syllable-level highlighting later | 1 | 0 | +1 | +1 |
| C8 Audio capture, playback and echo cancellation provided by the platform | 1 | 0 | +1 | 0 |
| C9 No additional toolchain or runtime | 1 | 0 | 0 | -1 |
| **Sum, unweighted** | | **0** | **+3** | **-1** |
| **Sum, weighted** | | **0** | **0** | **-6** |

Reading the matrix:

- Weighted, the TUI and the browser page tie. Unweighted, the browser leads by 3. The browser's
  advantages are real and concentrate in later needs (client-server, syllables, font freedom).
  The TUI's advantages concentrate in the first version (speed, reuse).
- The tie is broken by the author's stated driver, quick iteration, and by the low cost of
  deferring: with the UI as a client of an event stream (see below), a browser client can be
  added later without changing the backend.
- The desktop shell is clearly behind and is not pursued.
- C5 to C8 are judgement. The precision of the highlight clock in the TUI depends on the playback
  path and is unmeasured.

The scores are the architect's judgement, not benchmarks.

## Decision

The first user interface is a **terminal UI built with Bubble Tea v2 and Lip Gloss v2**, adapted
from the TUI of `agentic-office`. The font size is the setting of the terminal.

A **browser client is the planned second client**, not part of the first version.

## Consequences

Positive:

- Fast start: styles, layout helpers, tick loop, scrolling and dialogs exist in `agentic-office`.
- Everything runs in one terminal and one binary; no JavaScript.
- Word highlighting needs only colors and underline on the character grid.

Negative:

- **The backend owns audio I/O.** Capture uses the microphone source of the `ears` code. Playback
  uses a program (such as ffplay) or a Go audio library. Without echo cancellation, the
  microphone is muted while the tutor speaks, as in `agentic-office`. This suits push-to-talk,
  but rules out interrupting the tutor by voice.
- **The highlight clock must be built.** The highlighting follows the playback position reported
  by the audio output, plus the known start latency. Its accuracy (the highlight requirement in the
  design document) must be
  measured early.
- **A terminal has no key release.** Push-to-talk means one key press starts listening; the end
  of the turn comes from voice activity detection, not from releasing a key.
- **Larger text is a terminal setting**, not an application feature. The layout must work at
  large font sizes, that is, with few columns.
- Syllable highlighting is limited to what the character grid can show (color and underline of
  sub-strings). Phonetic annotation above the text is not possible.

Rules that keep a second client cheap:

1. **The UI is a client of an event stream.** The backend publishes events (turn state,
   transcript text, word highlight positions, corrections, level changes) and receives commands
   (start listening, stop, repeat, quit). The TUI is the first consumer, through an in-process
   channel; a browser client would use the same events over WebSocket and JSON (see
   `dec-go`, rule 3).
2. **No domain logic in the UI.** The TUI renders events and sends commands. The turn state
   machine, validation and highlighting positions live in the core.
3. **Layout for large fonts.** The narrow layout (few columns) is the main layout, not an
   exception.

Revisit this decision when syllable highlighting with phonetic annotation is needed, when the
application becomes client-server, or when the highlight clock in the terminal proves too
imprecise.
