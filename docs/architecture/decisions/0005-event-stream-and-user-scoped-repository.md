# 5. Separate the core by an event stream and a user-scoped repository

Date: 2026-12-15

## Status

Accepted (2026-12-16, user review)

Part of chapter 9: [09-decisions.arc42.md](../09-decisions.arc42.md), decision `dec-core-seams`.

## Context

The application is packaged and runs on one machine now (a terminal UI, `dec-tui`), and may be
split into client and server later, with a web UI as another client (`qg-portability`). The first
version is for one user, but the storage should be ready for several (SQLite with a user on every
row now; a server database with row-level security later).

Two seams decide how much has to change at that point: the boundary between the core and the user
interface, and the boundary between the core and the storage.

Alternatives for the UI boundary:

- **A. The core is a library that the UI calls directly.** Function calls and shared structures.
- **B. The core publishes an event stream and accepts commands.** In-process now (typed messages
  over a channel); the same messages as JSON over a network later.
- **C. The core is a server from the start.** The TUI is a separate process that talks to it over
  a local socket.

Alternatives for the storage boundary: SQL spread through the code (rejected: no seam, no place
to enforce the user), a repository with every operation scoped to a user (chosen), or a server
database with row-level security from the start (rejected for now by the author: SQLite first).

## Decision matrix (Pugh) for the UI boundary

Three-point scale against the datum B: **+1** better, **0** same, **-1** worse. Weights 1 to 3.

| Criterion | Weight | A Library | B Event stream (datum) | C Server from start |
|---|:-:|:-:|:-:|:-:|
| C1 Path to client-server (`qs-client-server-split`) | 3 | -1 | 0 | +1 |
| C2 Speed to a first version and quick iteration | 3 | +1 | 0 | -1 |
| C3 Single packaged program (`qs-packaged-install`) | 2 | +1 | 0 | -1 |
| C4 Several UI clients (TUI now, web later) behave the same | 2 | -1 | 0 | +1 |
| C5 Testing the core without a UI | 2 | 0 | 0 | 0 |
| **Sum, unweighted** | | **0** | **0** | **0** |
| **Sum, weighted** | | **0** | **0** | **0** |

Reading the matrix:

- The matrix does not separate the options: A and C each trade speed for the path to
  client-server in opposite directions, and B sits between them.
- B is chosen because it gives the seam of C at the cost of A: the messages are defined now,
  the transport stays in-process. A server process can be added later without a change in the
  core.
- The scores are the architect's judgement, not benchmarks.

## Decision

1. **The core talks to a UI only through events and commands** (alternative B). Events carry the
   turn state, transcripts, word highlight positions, corrections and level changes. Commands
   start and stop listening, repeat, quit and so on. Both are plain data with a documented,
   language-neutral encoding. The terminal UI consumes them in-process; a later client uses the
   same messages over a network.
2. **All persistence goes through a repository whose every operation takes the user.** SQLite is
   the first adapter, with a user column on every table. A server database with row-level
   security is a later adapter of the same repository.

## Consequences

Positive:

- Client-server later means a new transport and a new storage adapter; the core stays unchanged
  (`qs-client-server-split`, `qs-replace-storage`).
- The TUI and a later web UI show the same session from the same events.
- The core is testable by feeding commands and asserting events.

Negative:

- Events and commands are an API that must be kept stable and versioned from the start, even
  while only one client exists.
- Audio does not travel on this stream. In the first version the backend owns audio capture and
  playback (`dec-tui`). A web client would need its own audio path; that is a separate decision
  when it comes.
- A user on every row and every call is overhead for a single user.

Revisit this decision if the event stream becomes a bottleneck, or when the client-server split
is planned.
