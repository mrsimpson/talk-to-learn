# Instructions for agents

talk-to-learn is a conversational language tutor for the terminal, written in Go. It is in its
architecture and early code phase. Read `README.md` for what it does and `docs/architecture/` for
how it is built.

## Where things are

- `docs/architecture/`: the architecture in arc42, with decision records in `decisions/`. The
  building blocks of chapter 5 are the package layout under `app/`.
- `.vibe/docs/design.md`: the design constraints for code (very terse; read them before you code).
- `.vibe/development-plan.md`: goal, decisions, features, plan and progress of the workflow.
- `docs/developers/`: how to build, test and maintain the documentation.
- `tests/architecture/`: checks the packages against chapter 5.

## Commands

`make hooks` (once), `make build`, `make check` (lint and tests), `make arc42` (strict validation
of the architecture), `make docs` (the docsite with the architecture), `make pre-commit` (what the
hook runs).

## Rules

- Follow the design constraints. A new package must be a building block or an interface in
  chapter 5 first; the architecture test fails otherwise.
- The architecture describes principles, responsibilities and interactions, not features or
  concrete languages. Features live in the plan and the README.
- Stage new files before you validate: the arc42 path check resolves only tracked files.
- Commit only when asked.

## Skills

`.claude/skills/arc42-language` for the architecture, `.claude/skills/docs-diataxis` for all other
documentation.
