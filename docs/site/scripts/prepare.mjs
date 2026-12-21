// Fills src/content/docs from the files of the repository. The pages are build output: nothing
// they hold is committed. A fact lives in one file; the site reads it at build time.
//
//   README.md                          -> the start page
//   docs/developers/*.md               -> developers/<name>
//   docs/architecture/decisions/*.md   -> decisions/<name>   (the records that chapter 9 links to)
//
// The architecture itself (arc42) is not converted here: scripts/architecture.mjs adds the output
// of "arc42 build". Links between these files work on GitHub and on the site: this script rewrites
// them for the site. A link to a file that has no page goes to the file on GitHub.
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { architecturePath, base, branch, repository } from "../site-config.mjs";

const siteDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const root = path.resolve(siteDir, "../..");
const contentDir = path.join(siteDir, "src/content/docs");

function fail(message) {
  console.error(`docs: ${message}`);
  process.exit(1);
}

/** The pages of the site: repository path -> path on the site ("" is the start page). */
function collectPages() {
  const pages = new Map([["README.md", ""]]);
  const folders = [
    ["docs/users", "users"],
    ["docs/developers", "developers"],
    ["docs/architecture/decisions", "decisions"],
  ];
  for (const [dir, out] of folders) {
    const abs = path.join(root, dir);
    if (!existsSync(abs)) continue;
    for (const f of readdirSync(abs).sort()) {
      if (f.endsWith(".md")) pages.set(`${dir}/${f}`, `${out}/${f.replace(/\.md$/, "")}`);
    }
  }
  return pages;
}

const pages = collectPages();

/** The address of a repository path on the site or on GitHub. */
function target(rel, anchor) {
  if (pages.has(rel)) {
    const p = pages.get(rel);
    return `${base}/${p ? `${p}/` : ""}${anchor}`;
  }
  if (rel === "docs/architecture" || rel.startsWith("docs/architecture/") && !rel.startsWith("docs/architecture/decisions/")) {
    return `${base}/${architecturePath}/`;
  }
  const abs = path.join(root, rel);
  if (!existsSync(abs)) fail(`a link points to ${rel}, which does not exist`);
  const kind = statSync(abs).isDirectory() ? "tree" : "blob";
  return `${repository}/${kind}/${branch}/${rel}${anchor}`;
}

/** Rewrites the relative links of one Markdown file; code fences stay as they are. */
function rewriteLinks(text, srcRel) {
  let fence = false;
  return text
    .split("\n")
    .map((line) => {
      if (/^\s*(```|~~~)/.test(line)) {
        fence = !fence;
        return line;
      }
      if (fence) return line;
      return line.replace(/\]\(([^)\s]+)\)/g, (whole, href) => {
        if (/^([a-z][a-z0-9+.-]*:|#|\/)/i.test(href)) return whole;
        const [file, anchor = ""] = href.split(/(?=#)/);
        const rel = path.posix.normalize(path.posix.join(path.posix.dirname(srcRel), file)).replace(/\/$/, "");
        if (rel.startsWith("..")) fail(`${srcRel}: the link ${href} leaves the repository`);
        return `](${target(rel, anchor)})`;
      });
    })
    .join("\n");
}

/** The page: front matter with the title (the first heading), then the rest of the file. */
function convert(srcRel) {
  const text = readFileSync(path.join(root, srcRel), "utf8");
  const lines = text.split("\n");
  const i = lines.findIndex((l) => /^#\s+\S/.test(l));
  if (i < 0) fail(`${srcRel} has no first-level heading`);
  const title = lines[i].replace(/^#\s+/, "").trim();
  const body = [...lines.slice(0, i), ...lines.slice(i + 1)].join("\n");
  return `---\ntitle: ${JSON.stringify(title)}\n---\n${rewriteLinks(body, srcRel)}`;
}

rmSync(contentDir, { recursive: true, force: true });
for (const [srcRel, out] of pages) {
  const file = path.join(contentDir, out === "" ? "index.md" : `${out}.md`);
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, convert(srcRel));
}
console.log(`docs: wrote ${pages.size} pages`);
