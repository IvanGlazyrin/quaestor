// ESLint flat config. Lint: `npm run lint`; autofix: `npm run lint:fix`.
import js from "@eslint/js";
import { defineConfig, globalIgnores } from "eslint/config";
import prettier from "eslint-config-prettier";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

export default defineConfig([
  // Build outputs, generated code, vendored bundles and local scratch dirs are not linted.
  globalIgnores([
    "**/node_modules/**",
    "**/vendor/**",
    "**/dist/**",
    "docs-site/public/**",
    "docs-site/.vitepress/dist/**",
    "**/*_generated_*",
    // Agent scratch space, gitignored: not part of the project sources.
    ".superpowers/**",
  ]),
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    // Plain JS/MJS tooling (scripts, configs) runs in Node.
    files: ["**/*.{js,mjs,cjs}"],
    languageOptions: {
      globals: { ...globals.node },
    },
  },
  {
    files: ["**/*.{ts,tsx}"],
    rules: {
      // Underscore-prefixed parameters/variables are intentional placeholders
      // (e.g. mocked fetch callbacks in tests).
      "@typescript-eslint/no-unused-vars": [
        "error",
        { argsIgnorePattern: "^_", varsIgnorePattern: "^_", caughtErrorsIgnorePattern: "^_" },
      ],
    },
  },
  {
    // Browser-side TypeScript/React code.
    files: ["packages/ui/**/*.{ts,tsx}", "docs-site/**/*.{ts,tsx}"],
    languageOptions: {
      globals: { ...globals.browser },
    },
  },
  {
    files: ["packages/ui/**/*.{ts,tsx}"],
    plugins: { "react-hooks": reactHooks },
    rules: {
      // Classic hook correctness rules only. react-hooks v7 "recommended" also
      // enables the React Compiler analysis rules (set-state-in-effect, refs,
      // purity, incompatible-library, ...). This project does not use React
      // Compiler and the flagged effects are deliberate prop-sync, debounce and
      // hydration patterns, so enabling those rules would only force risky
      // no-op refactors.
      "react-hooks/rules-of-hooks": "error",
      "react-hooks/exhaustive-deps": "warn",
    },
  },
  prettier,
]);
