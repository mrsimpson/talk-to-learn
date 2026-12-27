<!--
DESIGN DOCUMENT TEMPLATE - FREESTYLE APPROACH

PURPOSE: Document design principles and standards in your preferred format.
NOTE: Technology stack decisions belong in the Architecture Document, not here.

DESIGN FOCUS AREAS:
✅ Design principles and patterns that guide implementation
✅ Naming conventions and coding standards
✅ Component design approaches and boundaries
✅ Data modeling and design principles
✅ Quality attribute design strategies (performance, security, etc.)
❌ NO Technology stack choices (goes in Architecture doc)
❌ NO Concrete class names or implementations
❌ NO Code snippets or method signatures

TIERED APPROACH SUGGESTION:
Start with core design principles, add complexity as project grows.
Consider organizing by: Essential → Core → Advanced → Specialized sections.

EXAMPLES:
✅ GOOD: "Repository pattern abstracts data access with clean interfaces"
✅ GOOD: "Components follow single responsibility principle with clear boundaries"
✅ GOOD: "Error handling uses custom exception hierarchy for different failure types"
❌ BAD: "PaymentController.processPayment() validates and processes transactions"
❌ BAD: "UserService extends BaseService and implements AuthService interface"

IMPORTANT: DO NOT REMOVE THIS COMMENT HOW TO USE THE TEMPLATE!
-->

# Design Document

## Architecture Reference

See [Architecture Document](../../docs/architecture/) (arc42) for context, goals and decisions.

## Code Organization Constraints

Terse rules for what is not followed naturally. Features are in the development plan.

**Structure**
- Chapter 5 is the map of the code: every building block has a `path` and every interface has a
  `path` (its contract package, or the package itself for the pure core), every Go package belongs to
  exactly one building block, and imports follow the declared `requires`. The architecture test
  (from agentic-office) fails otherwise, also for an arrow in a diagram that is not true. Write chapter 5 before the package.
- Packages are named semantically, by what they are: no `api`, `adapter` or `common` names, no
  `util`, `common` or `helpers` packages. A concept owns one package.
- A contract has its own package. It holds interfaces, types and constants, no functions and no
  variables. Whoever implements or calls it imports that package and nothing else of the block
  behind it. One package per port.
- The consumer owns the contract. A service with several consumers owns its own.
- The pure core (learner, conversation) needs no contract package: its exported API is the
  interface. Contracts may use its data types.
- A parent encapsulates its children. It alone constructs them, and the composition root constructs
  only blocks of the first level. A contract that only the children implement is
  `x-visibility: internal`.
- A helper for blocks of different parents is a block of pure functions without a contract. It
  depends on nothing and lists its users in `x-used-by`; nobody else may use it.
- In chapter 5 `requires` names every contract a block depends on, `x-realizes` those it implements,
  and `x-status: planned` a block without code. A blank import does not fulfil a `requires`.
- No engine types, channels or callbacks in a port contract.
- The architecture test enforces the purity of the core with a stdlib allowlist: the pure blocks
  (learner, conversation) import no engine, I/O, cgo or third-party package. Extending the
  allowlist is a deliberate architecture change.
- No global state, singletons or side effects in `init`. Pass configuration and dependencies explicitly.

**Ports and engines**
- Every port has a fake implementation in the tree and one contract test suite that all
  implementations must pass.
- Engines are chosen by configuration only. Selecting a remote adapter is explicit, per engine type, never default.
- Models are loaded only through the model manager: download on first use, pinned checksum, no other network access for models.
- A network call outside an adapter marked remote is a bug.

**Time and flow**
- Every blocking call takes a context and stops when it is cancelled.
- Time comes from an injected clock. No direct `time.Now` or `time.Sleep` in the core.
- Every pipeline stage emits a timing event. No stage without measurement.

**UI and events**
- The core talks to the UI only through events and commands. The UI holds no domain logic.
- Events and commands are plain data with a documented, language-neutral encoding.

**Language and text**
- No user-visible string in code. Texts come from locale files.
- Language-specific behavior (prompts, rubric, text normalization) comes from language packs as data, never from `if language == …`.

**Comments**
- No comment paraphrases code. Naming and structure carry the meaning: if a block is not
  self-explaining, make it self-explaining (naming, types, splitting) instead of patching over it.
- The only comment that exists explains WHY where the code cannot say it: a decision, an
  invariant, a constraint, a trade-off, a surprising behavior. Every comment starts with "WHY:"
  or "WHY?" on its FIRST line — continuation lines carry the reason; a pre-commit test
  (tests/commentstyle/) verifies this, the only exception is the `//go:` compiler directives.
- No doc comments on packages or exported identifiers: arc42 chapters 5 and 12 and the test
  vectors carry the "what". Information about contracts, invariants and decisions that the code
  cannot express survives as a WHY comment; everything else goes.

**Storage**
- All queries go through the repository and carry the user. No SQL outside the storage package.
- Schema and migrations are plain SQL files.

**Tests**
- Test vectors (JSON, WAV) are language-neutral files in `testdata`, shared by all implementations of a port.
- Tests never need a network, a microphone or a real model. A fake covers each.
- A RED commit may fail only its own package's tests: the tree-wide gates (lint, arc42
  validation, commentstyle, architecture) must be verified green BEFORE a `--no-verify`
  commit. The D5 RED (8c32e6e) shipped a non-compliant comment past --no-verify and blocked
  the next GREEN's hook; the rule exists to prevent that.
