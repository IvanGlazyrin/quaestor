import { defineConfig } from "vitepress";

// Project Pages serve under /<repo>/; CI passes BASE_PATH from configure-pages.
const base = (process.env.BASE_PATH ?? "/quaestor").replace(/\/$/, "") + "/";

export default defineConfig({
  title: "Quaestor",
  description: "Universal schema-driven admin panel (October CMS style)",
  base,
  themeConfig: {
    logo: "/logo.svg",
    nav: [
      { text: "Guide", link: "/getting-started" },
      { text: "Widgets", link: "/widgets" },
      { text: "Examples", link: "/examples" },
      { text: "GitHub", link: "https://github.com/IvanGlazyrin/quaestor" },
    ],
    sidebar: [
      {
        text: "Guide",
        items: [
          { text: "Introduction", link: "/" },
          { text: "Getting started", link: "/getting-started" },
          { text: "Configuration", link: "/configuration" },
          { text: "Resource schema", link: "/resource-schema" },
        ],
      },
      {
        text: "Reference",
        items: [
          { text: "Examples", link: "/examples" },
          { text: "Widgets", link: "/widgets" },
          { text: "Relations", link: "/relations" },
          { text: "Validation", link: "/validation" },
          { text: "October compatibility", link: "/october-compatibility" },
          { text: "Builder", link: "/builder" },
          { text: "Permissions & auth", link: "/permissions" },
          { text: "Uploads & security", link: "/uploads" },
        ],
      },
      {
        text: "Adapters",
        items: [
          { text: "Go", link: "/adapters-go" },
          { text: "PHP", link: "/adapters-php" },
          { text: "Rust", link: "/adapters-rust" },
        ],
      },
    ],
    search: { provider: "local" },
    socialLinks: [{ icon: "github", link: "https://github.com/IvanGlazyrin/quaestor" }],
  },
});
