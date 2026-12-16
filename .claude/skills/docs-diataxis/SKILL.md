---
name: docs-diataxis
description: Use when you write or change documentation in this repository: the README, docs/developers, the decision records in docs/architecture/decisions, or the docsite in docs/site.
---

# Documentation after Diátaxis

[Diátaxis](https://diataxis.fr) (Daniele Procida) gives every page one purpose. Pick the quadrant
first. If a text needs two, split it.

| Quadrant | The reader asks | Rule |
|---|---|---|
| Tutorial | "Show me." | One guided path with a result. No choices, no theory. |
| How-to | "How do I do X?" | Steps for one task. No reasons: link to the explanation. |
| Reference | "What exactly is X?" | Facts only. Make it from the source where you can; never copy by hand. |
| Explanation | "Why, and how does it fit?" | Ideas, reasons, one example. No steps. No new facts. |

## In this repository

- The site is built from files of the repository (`docs/site/scripts/prepare.mjs`): `README.md` is
  the start page, `docs/developers/*.md` are the pages for developers, and
  `docs/architecture/decisions/*.md` are the decision records. A new page appears in the sidebar by
  itself. One Markdown file is one page; the first heading is its title.
- Link with relative paths: they work on GitHub and on the site. A broken link fails `make docs`.
- The README is the front door: what it is, how it works, where to read on. No steps.
- Steps (build, test, hooks, publishing) go to `docs/developers/` as how-to pages.
- The architecture (`docs/architecture/`, arc42) is outside this scheme: link to it, never restate
  it, and use the skill `arc42-language` to write it. A significant decision is a record in
  `docs/architecture/decisions/` (Nygard format: status, context, decision, consequences, with a
  three-point Pugh matrix where there are real alternatives) that chapter 9 links to.
- Write plain language (ISO 24495-1): short sentences, defined terms, one example.
- Before you commit, run `make docs` and `make arc42`. Details: `docs/developers/maintain-the-docs.md`.
