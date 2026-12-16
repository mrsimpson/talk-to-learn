// Settings that the Astro configuration and the build scripts share.

// GitHub Pages serves the repository at https://<owner>.github.io/<repo>/.
export const origin = "https://mrsimpson.github.io";
export const base = process.env.DOCSITE_BASE || "/talk-to-learn";
export const repository = "https://github.com/mrsimpson/talk-to-learn";
export const branch = "main";

// The architecture is a section of the site: the output of "arc42 build", placed under this path.
export const architecturePath = "architecture";

// Same version as in the Makefile and in tests/architecture/check.go.
export const arc42 = ["-y", "@doctc/arc42@0.38.0"];
