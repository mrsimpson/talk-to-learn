# Build and test

How to build the program, run the checks and keep the repository consistent. For the rules of the
code, read the design constraints in `.vibe/docs/design.md`; for the structure, the
[architecture](../architecture/).

## What you need

- Go (the version in `go.mod`).
- Node.js. It only runs the pinned arc42 command line tool and builds the documentation site.

## Commands

| Command | What it does |
|---|---|
| `make hooks` | Installs the pre-commit hook of this repository. Run it once per clone. |
| `make build` | Builds the program into `bin/`. |
| `make lint` | Checks formatting (`gofmt`), runs `go vet` and, if installed, `golangci-lint`. |
| `make lint-tools` | Installs the version of `golangci-lint` that CI uses. |
| `make test` | Runs all tests, including the architecture test. |
| `make arc42` | Validates `docs/architecture/` strictly: warnings and hints fail. |
| `make arch` | Does `make arc42`, then runs the architecture test alone. |
| `make check` | Does `make lint` and `make test`. |
| `make docs` | Builds the documentation site into `docs/site/dist`, with the architecture. |
| `make docs-serve` | Serves the built site at `http://localhost:4321/talk-to-learn/`. |

## The pre-commit hook

The hook (`.githooks/pre-commit`) runs `make pre-commit`: lint, the strict arc42 validation and all
tests. Skip it once with `git commit --no-verify`.

- The hook checks the working tree, not exactly what is staged.
- The arc42 path check resolves only files that git tracks. Stage new files before you commit.

## The architecture test

`tests/architecture` checks the Go packages against chapter 5 of the architecture. Every building
block and every interface has one path, every package belongs to exactly one of them, and an
import is allowed only through a declared interface. The test fails for:

- a package that belongs to nothing, or an import that is not declared
- a contract package that holds more than interfaces, types and constants
- a block that reaches into the parts of another block, even if chapter 5 declares it
- a helper that is used by a block it does not name in `x-used-by`
- a declared relation that the code does not use; a blank import does not count
- a diagram of chapter 5 with an arrow too many, too few or in the wrong direction

The test needs Node.js, because it reads the model
from the arc42 command line tool.

## Continuous integration

Two workflows run on GitHub. `CI` runs the checks of the pre-commit hook and builds the site on
every pull request and every push to `main`. `Docsite` publishes the site on pushes to `main` that
change what the site shows. How the site works is in [Maintain the documentation](maintain-the-docs.md).
