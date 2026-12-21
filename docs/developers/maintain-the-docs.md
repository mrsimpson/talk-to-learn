# Maintain the documentation

The documentation site is built with [Starlight](https://starlight.astro.build) and published on
GitHub Pages at <https://mrsimpson.github.io/talk-to-learn/>. It has one more part that is not a
Starlight page: the architecture.

## Where the pages come from

A fact lives in one file. The site reads these files at build time and writes no generated page
into the repository.

| On the site | Comes from |
|---|---|
| Start here | `README.md` |
| For users | `docs/users/*.md` |
| For developers | `docs/developers/*.md` |
| Decisions | `docs/architecture/decisions/*.md` |
| Architecture | the output of `arc42 build` for `docs/architecture/` |

- One Markdown file is one page. Its first heading is its title.
- Links between files are relative, so they work on GitHub. `docs/site/scripts/prepare.mjs` rewrites
  them for the site. A link to a file without a page goes to the file on GitHub.
- A page is listed in the sidebar automatically. The sidebar is in `docs/site/astro.config.mjs`.
- A broken link fails the build.

## Architecture

The architecture is written in arc42 in `docs/architecture/`, with the arc42 command line tool in
the pinned version (`ARC42` in the Makefile, `site-config.mjs` and `tests/architecture/check.go`
must stay equal). Each significant decision is a record in `docs/architecture/decisions/` that
chapter 9 links to. The site shows the architecture as its own section, and the records as pages
of the site; the build rewrites the links from chapter 9 to them.

## Where to write what

- Steps for one task go to a how-to page. Do not explain why there; link to the explanation.
- Ideas and reasons go to an explanation page or to a decision record. Do not repeat the
  architecture; link to it.
- Facts about the structure go to the architecture, nowhere else.
- The README is the front door for a visitor: what it is, how it works, where to read on. It holds
  no instructions.

## Rules for agents

The skills in `.claude/skills/` say how to write these pages: `docs-diataxis` for the
documentation pages and `arc42-language` for the architecture. Run `make docs` and `make arc42`
before you commit.

## Publishing

The workflow `Docsite` builds the site and pushes it to the branch `gh-pages` with
`scripts/publish-docs.sh`. GitHub Pages must serve that branch (repository settings, Pages, branch
`gh-pages`, folder root). Pull requests only build the site, in the job `Docsite` of the workflow
`CI`.
