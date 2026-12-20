import { defineConfig, type HeadConfig } from "vitepress";

// Project Pages serve under /<repo>/; CI passes BASE_PATH from configure-pages.
const BASE = (process.env.BASE_PATH ?? "/quaestor").replace(/\/$/, "") + "/";
const SITE = `https://ivanglazyrin.github.io${BASE}`;

const DESCRIPTION =
  "Quaestor is a Laravel / October CMS-style schema-driven admin panel for Laravel PHP, Laravel Go (reference) and Laravel Rust (coming soon) backends: one YAML resource file produces a full CRUD UI + API with a React + shadcn/ui frontend and an Inertia.js contract.";

const KEYWORDS = [
  "Quaestor",
  "schema-driven admin panel",
  "admin panel",
  "October CMS",
  "October CMS alternative",
  "Laravel admin panel",
  "Laravel PHP",
  "Laravel Go",
  "Laravel Rust",
  "Laravel Go admin",
  "Laravel Rust admin",
  "Laravel PHP admin",
  "Inertia.js",
  "Inertia admin panel",
  "React admin panel",
  "shadcn/ui",
  "CRUD generator",
  "YAML admin",
  "resource builder",
  "Go admin panel",
  "PHP admin panel",
  "Rust admin panel",
  "form builder",
  "relation manager",
].join(", ");

const STRUCTURED_DATA = {
  "@context": "https://schema.org",
  "@type": "SoftwareApplication",
  name: "Quaestor",
  applicationCategory: "DeveloperApplication",
  operatingSystem: "Web",
  description: DESCRIPTION,
  url: SITE,
  image: `${SITE}og.png`,
  softwareVersion: "0.1.0",
  sameAs: ["https://github.com/IvanGlazyrin/quaestor"],
  publisher: { "@type": "Organization", name: "Quaestor" },
  license: "https://opensource.org/licenses/MIT",
  offers: { "@type": "Offer", price: "0", priceCurrency: "USD" },
};

export default defineConfig({
  title: "Quaestor",
  titleTemplate: ":title | Quaestor admin panel",
  description: DESCRIPTION,
  lang: "en",
  base: BASE,
  head: [
    ["meta", { name: "google-site-verification", content: "lucHZTuy3ij7UqYK0JsXB6itVkC43D-Nd7q3vzD5qPs" }],
    ["meta", { name: "author", content: "Quaestor" }],
    ["meta", { property: "og:type", content: "website" }],
    ["meta", { property: "og:site_name", content: "Quaestor" }],
    ["meta", { property: "og:locale", content: "en_US" }],
    ["meta", { property: "og:image", content: `${SITE}og.png` }],
    ["meta", { property: "og:image:width", content: "1200" }],
    ["meta", { property: "og:image:height", content: "630" }],
    ["meta", { property: "og:image:alt", content: "Quaestor - schema-driven admin panel" }],
    ["meta", { name: "twitter:card", content: "summary_large_image" }],
    ["meta", { name: "twitter:image", content: `${SITE}og.png` }],
    ["meta", { name: "twitter:image:alt", content: "Quaestor - schema-driven admin panel" }],
    ["link", { rel: "icon", type: "image/svg+xml", href: `${BASE}logo.svg` }],
  ],
  sitemap: { hostname: SITE },
  transformHead({ pageData, title, description }): HeadConfig[] {
    // .html matches sitemap.xml and the real static files (cleanUrls is off).
    const path = (pageData.relativePath ?? "").replace(/index\.md$/, "").replace(/\.md$/, ".html");
    // The 404 page is noindex: no canonical, no structured data, no social tags.
    if (path === "404.html") return [];
    const url = SITE + path;
    const keywords = pageData.frontmatter?.keywords;
    return [
      ["link", { rel: "canonical", href: url }],
      ["meta", { name: "keywords", content: keywords ? String(keywords) : KEYWORDS }],
      ["meta", { property: "og:title", content: title }],
      ["meta", { property: "og:description", content: description }],
      ["meta", { property: "og:url", content: url }],
      ["meta", { name: "twitter:title", content: title }],
      ["meta", { name: "twitter:description", content: description }],
      ["script", { type: "application/ld+json" }, JSON.stringify(STRUCTURED_DATA)],
    ];
  },
  transformHtml(code, id): string | void {
    // The generated 404 page must not be indexed.
    if (id.endsWith("404.html")) {
      return code.replace("</head>", '<meta name="robots" content="noindex">\n</head>');
    }
  },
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
          { text: "Lists", link: "/list" },
          { text: "Import & export", link: "/list#import-export" },
          { text: "Widgets", link: "/widgets" },
          { text: "Customization", link: "/customization" },
          { text: "Localization", link: "/customization#localization" },
          { text: "Runtime registration", link: "/customization#registering-at-runtime" },
          { text: "Navigation", link: "/customization#navigation-layout-branding" },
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
    footer: {
      message:
        'Released under the MIT License · More from Ivan: <a href="https://ivanglazyrin.github.io/adonis-ai-kit/" target="_blank" rel="noopener noreferrer">Adonis AI Kit</a>',
      copyright: "Quaestor",
    },
  },
});
