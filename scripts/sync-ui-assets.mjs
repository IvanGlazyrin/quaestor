#!/usr/bin/env node
/**
 * Copy the built UI bundle into the adapters' served asset directories.
 *
 * Usage:
 *   node scripts/sync-ui-assets.mjs [--target=go|php[,go|php]]
 *   node scripts/sync-ui-assets.mjs --check [--target=go|php[,go|php]]
 *
 * Targets (default: all):
 *   go  - adapters/laravel-go/ui/dist (embedded by the Go adapter)
 *   php - adapters/laravel-php/ui/dist (served by the PHP asset route)
 *
 * Use --target=php while another track owns the Go tree; --check is read-only
 * and can always run over every target.
 *
 * Only files the adapters actually serve are copied: the app bundle, the
 * stylesheet and static assets such as fonts. The library build (lib/) and
 * sourcemaps stay in the build output and are not committed (R20).
 *
 * The target directories are committed, so CI must rebuild and compare to
 * catch stale served assets (P0 #5).
 *
 * Minified output is not byte-reproducible across platforms (esbuild assigns
 * different identifier names on Windows vs Linux), so a byte mismatch on the
 * JS bundle falls back to comparing the build sourcemap's `sourcesContent`
 * with the working tree: same sources means the bundle is current, just built
 * elsewhere. The sourcemap comes from the local build, so it cannot prove the
 * committed bundle was built from the current sources - a source manifest
 * written next to the served assets at sync time closes that gap (R26), and
 * its bundle hash also catches a hand-edited JS file.
 */
import { createHash } from "node:crypto";
import { copyFile, mkdir, readFile, readdir, rm, stat, writeFile } from "node:fs/promises";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const source = resolve(root, "packages/ui/dist");
const args = process.argv.slice(2);
const check = args.includes("--check");

/** Committed served-asset directories, one per adapter. */
const TARGETS = [
  {
    name: "go",
    dir: resolve(root, "adapters/laravel-go/ui/dist"),
    manifest: resolve(root, "adapters/laravel-go/ui/.source-manifest.json"),
  },
  {
    name: "php",
    dir: resolve(root, "adapters/laravel-php/ui/dist"),
    manifest: resolve(root, "adapters/laravel-php/ui/.source-manifest.json"),
  },
];

const requested = args
  .filter((arg) => arg.startsWith("--target="))
  .flatMap((arg) => arg.slice("--target=".length).split(","))
  .map((name) => name.trim())
  .filter(Boolean);
const unknown = requested.filter((name) => !TARGETS.some((target) => target.name === name));
if (unknown.length > 0) {
  console.error(`unknown target: ${unknown.join(", ")} (known: ${TARGETS.map((t) => t.name).join(", ")})`);
  process.exit(2);
}
const targets = requested.length > 0 ? TARGETS.filter((target) => requested.includes(target.name)) : TARGETS;

async function walk(dir) {
  const out = [];
  const entries = await readdir(dir, { withFileTypes: true });
  for (const entry of entries) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) out.push(...(await walk(full)));
    else if (entry.isFile()) out.push(full);
  }
  return out;
}

async function exists(dir) {
  try {
    return (await stat(dir)).isDirectory();
  } catch {
    return false;
  }
}

async function digest(file) {
  return createHash("sha256")
    .update(await readFile(file))
    .digest("hex");
}

/** Normalize line endings so CRLF checkouts compare equal to LF content. */
function normalize(text) {
  return text.replace(/\r\n/g, "\n");
}

/**
 * Whether a file from packages/ui/dist is served by the adapters. The shells
 * serve quaestor-ui.js and style.css, and style.css references the fonts -
 * everything else (the library build in lib/, sourcemaps) is never served.
 * Expressed as exclusions so future static assets (images, extra fonts,
 * chunks) are copied automatically instead of silently 404ing.
 */
function isServed(rel) {
  const posix = rel.replace(/\\/g, "/");
  return !posix.startsWith("lib/") && !posix.endsWith(".map");
}

// Text sources whose content is comparable through the sourcemap fallback.
// Inlined binary assets (.svg/.png/.woff) are not covered - if the UI ever
// embeds one, the platform-mismatch fallback could pass on a stale bundle.
const SOURCE_EXTENSIONS = /\.(?:[cm]?[jt]sx?|json|css|md)$/;

/**
 * App sources that feed the served bundle. The sourcemap only lists what the
 * build saw, so a source added since then is invisible in `map.sources` - these
 * roots are walked separately.
 */
const APP_SOURCES = resolve(root, "packages/ui/src");

/**
 * Files under APP_SOURCES that are deliberately not part of the app bundle:
 * tests and helpers, declarations, stylesheets (emitted as style.css), the
 * library/demo entries, and modules that do not end up in the bundle - verified
 * against the bundle source map, so some may be imported yet dropped (pure
 * re-exports) or imported as types only.
 */
const NOT_IN_APP_BUNDLE = [
  /[\\/](?:test|__tests__)[\\/]/,
  /\.(?:test|spec)\.[^\\/]+$/,
  /\.d\.ts$/,
  /\.css$/,
  /[\\/]src[\\/](?:index|main)\.tsx?$/,
  /[\\/]components[\\/]ui[\\/](?:collapsible|drawer|dropdown-menu|separator|skeleton)\.tsx$/,
  /[\\/]layout[\\/]navigation-rendering\.ts$/,
  /[\\/]lib[\\/]utils\.ts$/,
];

/**
 * Case-insensitive posix key for a source file: the map stores paths relative
 * to the build output, and Windows checkouts resolve them with their own case.
 */
function sourceKey(file) {
  return resolve(file).replace(/\\/g, "/").toLowerCase();
}

/**
 * Compare the build sourcemap with the working tree.
 * Paths in the map are relative to packages/ui/dist (where it was generated).
 * Returns human-readable problems; empty means the bundle matches sources.
 */
async function staleSources() {
  // The map is not served (R20): read it from the build output.
  const mapPath = join(source, "quaestor-ui.js.map");
  let map;
  try {
    map = JSON.parse(await readFile(mapPath, "utf8"));
  } catch {
    return [`cannot read ${relative(root, mapPath)} (run: npm run build:ui)`];
  }
  const problems = [];
  const sources = map.sources ?? [];
  const contents = map.sourcesContent ?? [];
  const bundled = new Set();
  for (let i = 0; i < sources.length; i++) {
    const file = resolve(source, sources[i]);
    const rel = relative(root, file);
    if (rel.startsWith("..") || rel.split(/[\\/]/).includes("node_modules")) continue;
    if (!SOURCE_EXTENSIONS.test(file)) continue;
    bundled.add(sourceKey(file));
    const embedded = contents[i];
    if (embedded == null) continue;
    let current;
    try {
      current = await readFile(file, "utf8");
    } catch {
      problems.push(`source no longer exists: ${rel}`);
      continue;
    }
    if (normalize(current) !== normalize(embedded)) problems.push(`source changed: ${rel}`);
  }
  // A new source never made it into the old bundle, so it has no map entry and
  // the loop above cannot see it. Every app source must be listed instead.
  for (const file of await walk(APP_SOURCES)) {
    if (!SOURCE_EXTENSIONS.test(file) || NOT_IN_APP_BUNDLE.some((re) => re.test(file))) continue;
    if (!bundled.has(sourceKey(file))) {
      problems.push(`source not in served bundle: ${relative(root, file)}`);
    }
  }
  return problems;
}

/**
 * Hash of every in-repo source that feeds the bundle: sorted [path, sha256] of
 * the working tree content behind each sourcemap entry. Written at sync time
 * and re-checked later, so a stale served bundle is caught even when a fresh
 * build map would (by construction) agree with the working tree.
 */
async function sourcesDigest() {
  const map = JSON.parse(await readFile(join(source, "quaestor-ui.js.map"), "utf8"));
  const entries = [];
  for (const raw of map.sources ?? []) {
    const file = resolve(source, raw);
    const rel = relative(root, file);
    if (rel.startsWith("..") || rel.split(/[\\/]/).includes("node_modules")) continue;
    if (!SOURCE_EXTENSIONS.test(file)) continue;
    let content = "<missing>";
    try {
      content = normalize(await readFile(file, "utf8"));
    } catch {
      // A removed source still participates: its marker changes the digest.
    }
    entries.push([rel.replace(/\\/g, "/").toLowerCase(), createHash("sha256").update(content).digest("hex")]);
  }
  entries.sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0));
  return createHash("sha256").update(JSON.stringify(entries)).digest("hex");
}

/**
 * Hash of a served app bundle as written by sync. The sourcemap fallback only
 * proves the bundle was built from current sources; this digest also catches a
 * hand-edited or stale copy of the committed JS itself.
 */
async function bundleDigest(target) {
  return createHash("sha256")
    .update(normalize(await readFile(join(target.dir, "quaestor-ui.js"), "utf8")))
    .digest("hex");
}

async function copy(target) {
  await rm(target.dir, { recursive: true, force: true });
  let copied = 0;
  for (const file of await walk(source)) {
    const rel = relative(source, file);
    if (!isServed(rel)) continue;
    const dest = join(target.dir, rel);
    await mkdir(dirname(dest), { recursive: true });
    await copyFile(file, dest);
    copied++;
  }
  console.log(`synced ${copied} served files ${relative(root, source)} -> ${relative(root, target.dir)}`);
  const digest = await sourcesDigest();
  const bundle = await bundleDigest(target);
  await mkdir(dirname(target.manifest), { recursive: true });
  await writeFile(
    target.manifest,
    `${JSON.stringify({ version: 1, sourcesDigest: digest, bundleDigest: bundle }, null, 2)}\n`,
  );
  console.log(`wrote ${relative(root, target.manifest)}`);
}

async function verify(target) {
  if (!(await exists(target.dir))) {
    console.error(`missing served assets: ${relative(root, target.dir)} (run: node scripts/sync-ui-assets.mjs)`);
    process.exit(1);
  }
  const sourceFiles = (await walk(source)).filter((f) => isServed(relative(source, f))).sort();
  const targetFiles = (await walk(target.dir)).sort();
  const sourceRel = new Set(sourceFiles.map((f) => relative(source, f)));
  const targetRel = new Set(targetFiles.map((f) => relative(target.dir, f)));

  const problems = [];
  for (const name of sourceRel) {
    if (!targetRel.has(name)) problems.push(`missing in adapter: ${name}`);
  }
  for (const name of targetRel) {
    if (!sourceRel.has(name)) problems.push(`not served by the adapter (remove): ${name}`);
  }
  const platformDependent = [];
  for (const name of sourceRel) {
    if (!targetRel.has(name)) continue;
    const a = await digest(join(source, name));
    const b = await digest(join(target.dir, name));
    if (a === b) continue;
    // Minified JS output differs across platforms; verify it another way.
    if (/\.m?js$/.test(name)) platformDependent.push(name);
    else problems.push(`content differs: ${name}`);
  }
  if (platformDependent.length) {
    const stale = await staleSources();
    if (stale.length) problems.push(...stale);
    else {
      // The fresh map agrees with the working tree by construction; the
      // manifest recorded at sync time is what proves the committed bundle is
      // not older than the sources.
      let recorded = null;
      try {
        recorded = JSON.parse(await readFile(target.manifest, "utf8"));
      } catch {
        // Reported below as a missing manifest.
      }
      if (!recorded || recorded.version !== 1 || typeof recorded.sourcesDigest !== "string") {
        problems.push(
          `missing source manifest: ${relative(root, target.manifest)} (run: node scripts/sync-ui-assets.mjs)`,
        );
      } else if ((await sourcesDigest()) !== recorded.sourcesDigest) {
        problems.push(`served UI is stale: sources changed since it was synced (run: node scripts/sync-ui-assets.mjs)`);
      } else if (typeof recorded.bundleDigest !== "string" || (await bundleDigest(target)) !== recorded.bundleDigest) {
        problems.push(`served UI bundle was modified after sync (run: node scripts/sync-ui-assets.mjs)`);
      } else {
        console.log(
          `note: ${relative(root, target.dir)}: ${platformDependent.join(", ")} differ only by platform-specific minification; sources and bundle match the synced manifest`,
        );
      }
    }
  }

  if (problems.length) {
    console.error(`${relative(root, target.dir)} is stale:`);
    for (const p of problems) console.error(`  - ${p}`);
    console.error("\nrun: node scripts/sync-ui-assets.mjs && commit the result");
    process.exit(1);
  }
  console.log(`${relative(root, target.dir)} is in sync (${sourceRel.size} files)`);
}

if (!(await exists(source))) {
  console.error(`missing build output: ${relative(root, source)}\nrun: npm run build:ui`);
  process.exit(1);
}

for (const target of targets) {
  await (check ? verify(target) : copy(target));
}
