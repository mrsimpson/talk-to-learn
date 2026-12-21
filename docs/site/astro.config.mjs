import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";
import starlightLinksValidator from "starlight-links-validator";
import { architecturePath, base, origin, repository } from "./site-config.mjs";

export default defineConfig({
  site: origin,
  base,
  integrations: [
    starlight({
      title: "talk-to-learn",
      description:
        "A conversational language tutor for the terminal: you talk, the tutor talks back. Documentation and architecture.",
      social: [{ icon: "github", label: "GitHub", href: repository }],
      sidebar: [
        { label: "Start here", slug: "index" },
        { label: "For users", items: [{ autogenerate: { directory: "users" } }] },
        { label: "For developers", items: [{ autogenerate: { directory: "developers" } }] },
        { label: "Decisions", items: [{ autogenerate: { directory: "decisions" } }] },
        // Not a Starlight page: the output of "arc42 build", added after the site build.
        { label: "Architecture", link: `/${architecturePath}/`, attrs: { target: "_blank", rel: "noopener" } },
      ],
      plugins: [
        // A broken link or anchor fails the build. The architecture is not part of the Astro site.
        starlightLinksValidator({
          errorOnRelativeLinks: false,
          exclude: [`${base}/${architecturePath}/`, `${base}/${architecturePath}/**`],
        }),
      ],
    }),
  ],
});
