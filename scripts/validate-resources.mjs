#!/usr/bin/env node
/**
 * Validate every example resource YAML against spec/resource.schema.json.
 *
 * Same approach as packages/ui/src/schema.test.ts: parse with `yaml`, validate
 * with Ajv 2020 (draft 2020-12 schema). Runs from the repo root, no build step.
 *
 * Usage: npm run validate:resources
 */
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import Ajv2020 from "ajv/dist/2020.js";
import { parse as parseYaml } from "yaml";

const root = resolve(fileURLToPath(new URL("..", import.meta.url)));
const schemaPath = join(root, "spec", "resource.schema.json");

/** Directories holding example resource files; missing ones are skipped. */
const resourceDirs = ["spec/examples", "admin/resources", "adapters/laravel-go/admin/resources"];

function findYamlFiles(dir) {
  const abs = join(root, dir);
  if (!existsSync(abs)) return [];
  return readdirSync(abs, { withFileTypes: true })
    .filter((entry) => entry.isFile() && /\.ya?ml$/i.test(entry.name))
    .map((entry) => join(abs, entry.name))
    .sort();
}

const files = resourceDirs.flatMap(findYamlFiles);
if (files.length === 0) {
  console.error("No resource YAML files found in: " + resourceDirs.join(", "));
  process.exit(1);
}

const schema = JSON.parse(readFileSync(schemaPath, "utf8"));
const ajv = new Ajv2020({ allErrors: true, strict: false });
const validate = ajv.compile(schema);

let failures = 0;
for (const file of files) {
  const rel = relative(root, file).replaceAll("\\", "/");
  let doc;
  try {
    doc = parseYaml(readFileSync(file, "utf8"));
  } catch (error) {
    failures++;
    console.error(`FAIL ${rel}`);
    console.error(`  YAML parse error: ${error.message}`);
    continue;
  }
  if (validate(doc)) {
    console.log(`ok   ${rel}`);
    continue;
  }
  failures++;
  console.error(`FAIL ${rel}`);
  for (const error of validate.errors ?? []) {
    console.error(`  ${error.instancePath || "/"} ${error.message}`);
  }
}

console.log(`\n${files.length - failures}/${files.length} resource file(s) valid`);
process.exit(failures === 0 ? 0 : 1);
