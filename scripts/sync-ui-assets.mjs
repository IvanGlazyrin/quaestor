#!/usr/bin/env node
/**
 * Copy the built UI bundle into the Go adapter's embedded assets.
 *
 * Usage:
 *   node scripts/sync-ui-assets.mjs          # build must exist; copies packages/ui/dist -> adapters/laravel-go/ui/dist
 *   node scripts/sync-ui-assets.mjs --check  # exits 1 if the embedded copy differs
 *
 * The target directory is committed, so CI must rebuild and compare to catch
 * stale embedded assets (P0 #5).
 */
import { createHash } from "node:crypto";
import { copyFile, mkdir, readFile, readdir, rm, stat } from "node:fs/promises";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const source = resolve(root, "packages/ui/dist");
const target = resolve(root, "adapters/laravel-go/ui/dist");
const check = process.argv.includes("--check");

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
  return createHash("sha256").update(await readFile(file)).digest("hex");
}

async function copy() {
  if (!(await exists(source))) {
    console.error(`missing build output: ${relative(root, source)}\nrun: npm run build:ui`);
    process.exit(1);
  }
  await rm(target, { recursive: true, force: true });
  for (const file of await walk(source)) {
    const dest = join(target, relative(source, file));
    await mkdir(dirname(dest), { recursive: true });
    await copyFile(file, dest);
  }
  console.log(`synced ${relative(root, source)} -> ${relative(root, target)}`);
}

async function verify() {
  if (!(await exists(source))) {
    console.error(`missing build output: ${relative(root, source)}\nrun: npm run build:ui`);
    process.exit(1);
  }
  if (!(await exists(target))) {
    console.error(`missing embedded assets: ${relative(root, target)}`);
    process.exit(1);
  }
  const sourceFiles = (await walk(source)).sort();
  const targetFiles = (await walk(target)).sort();
  const sourceRel = new Set(sourceFiles.map((f) => relative(source, f)));
  const targetRel = new Set(targetFiles.map((f) => relative(target, f)));

  const problems = [];
  for (const name of sourceRel) {
    if (!targetRel.has(name)) problems.push(`missing in adapter: ${name}`);
  }
  for (const name of targetRel) {
    if (!sourceRel.has(name)) problems.push(`stale in adapter: ${name}`);
  }
  for (const name of sourceRel) {
    if (!targetRel.has(name)) continue;
    const a = await digest(join(source, name));
    const b = await digest(join(target, name));
    if (a !== b) problems.push(`content differs: ${name}`);
  }

  if (problems.length) {
    console.error("embedded UI assets are stale:");
    for (const p of problems) console.error(`  - ${p}`);
    console.error("\nrun: npm run build:go-assets && commit the result");
    process.exit(1);
  }
  console.log(`embedded UI assets are in sync (${sourceRel.size} files)`);
}

await (check ? verify() : copy());
