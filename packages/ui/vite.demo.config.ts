import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath } from "node:url";

// Standalone widget-preview app embedded in the docs site via iframe.
// Root stays packages/ui so Tailwind scans src/ as well as demo/.
export default defineConfig({
  plugins: [react(), tailwindcss()] as never,
  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  base: "./",
  build: {
    outDir: fileURLToPath(new URL("../../docs-site/public/widget-demo", import.meta.url)),
    emptyOutDir: true,
    rollupOptions: {
      input: [
        fileURLToPath(new URL("./demo/index.html", import.meta.url)),
        fileURLToPath(new URL("./demo/validation.html", import.meta.url)),
        fileURLToPath(new URL("./demo/playground.html", import.meta.url)),
      ],
    },
  },
});
