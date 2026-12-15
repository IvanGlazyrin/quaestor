import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";

/**
 * Importable library build (`src/index.ts` -> dist/lib/index.js).
 *
 * The standalone browser bundle that backends embed (`quaestor-ui.js`, built
 * from `src/app.tsx` by vite.config.ts) is separate and stays at dist root.
 * Declarations are emitted by `tsc -p tsconfig.lib.json` into the same folder.
 */
export default defineConfig({
  plugins: [react()] as never,
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  build: {
    outDir: "dist/lib",
    emptyOutDir: true,
    sourcemap: true,
    lib: {
      entry: fileURLToPath(new URL("./src/index.ts", import.meta.url)),
      formats: ["es"],
      fileName: "index",
    },
    rollupOptions: {
      // The host app owns these singletons: never bundle a second copy.
      external: [/^react($|\/)/, /^react-dom($|\/)/, "@inertiajs/core", "@inertiajs/react"],
    },
  },
});
