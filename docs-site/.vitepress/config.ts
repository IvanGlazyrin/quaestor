import { defineConfig } from "vitepress";

// Project Pages serve under /<repo>/; CI passes BASE_PATH from configure-pages.
const base = (process.env.BASE_PATH ?? "/quaestor").replace(/\/$/, "") + "/";

export default defineConfig({
  title: "Quaestor",
  description: "Universal schema-driven admin panel (October CMS style)",
  base,
  themeConfig: {
    nav: [{ text: "GitHub", link: "https://github.com/IvanGlazyrin/quaestor" }],
    sidebar: [{ text: "Guide", items: [{ text: "Introduction", link: "/" }] }],
    socialLinks: [{ icon: "github", link: "https://github.com/IvanGlazyrin/quaestor" }],
  },
});
