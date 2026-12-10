import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath } from "node:url";

export default defineConfig({
  // cast: two Vite copies in the tree produce structurally-identical but
  // nominally-distinct Plugin types; runtime is fine.
  plugins: [react(), tailwindcss()] as never,
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  base: "./",
  // standalone browser bundle: no Node `process` in browser; replace NODE_ENV.
  // NOT applied in tests (Vitest needs real `process` + React `act`).
  define: process.env.VITEST
    ? {}
    : { "process.env.NODE_ENV": JSON.stringify("production"), "process.env": "{}" },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    sourcemap: true,
    // standalone app bundle for backend embedding (go:embed / vendor / rust-embed):
    // reads `data-page`, boots Inertia, mounts ResourceIndex/ResourceForm/Builder.
    rollupOptions: {
      input: fileURLToPath(new URL("./src/app.tsx", import.meta.url)),
      output: {
        entryFileNames: "quaestor-ui.js",
        // Deterministic, collision-free asset names so the embedded Go copy can
        // be byte-compared in CI. Vite otherwise renames duplicate assets to
        // style2.woff2/style3.woff2 based on build order.
        assetFileNames: (assetInfo) => {
          const info = assetInfo as { name?: string; names?: string[] };
          const source = info.names?.[0] ?? info.name ?? "";
          const ext = source.split(".").pop()?.toLowerCase() ?? "";
          if (ext === "css") return "style.css";
          if (ext === "woff" || ext === "woff2" || ext === "ttf" || ext === "otf") {
            return "fonts/[name][extname]";
          }
          return "assets/[name][extname]";
        },
      },
    },
  },
  test: {
    globals: true,
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    css: true,
  },
});
