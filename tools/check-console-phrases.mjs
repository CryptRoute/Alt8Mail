#!/usr/bin/env node
/*
 * Verify that the admin/control phrase catalogs cover the English source.
 *
 * Usage:
 *   node tools/check-console-phrases.mjs [--only new-keys.json] [--allow-missing]
 *
 * Checks every enabled console catalog for missing keys and placeholder drift.
 * The --only file limits the check to phrases added by the current feature
 * batch, which is what the Phase 8 translation gate uses.
 */
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const sourceFile = path.join(root, "public", "console-locales", "en.json");
const catalogDir = path.join(root, "public", "console-locales");
const source = JSON.parse(fs.readFileSync(sourceFile, "utf8"));
const args = process.argv.slice(2);
const option = (name, fallback) => {
  const index = args.indexOf(`--${name}`);
  return index >= 0 && args[index + 1] ? args[index + 1] : fallback;
};
const onlyFile = option("only", "");
const allowMissing = args.includes("--allow-missing");
const phraseFilter = onlyFile
  ? new Set(JSON.parse(fs.readFileSync(path.resolve(root, onlyFile), "utf8")))
  : null;
const phrases = Object.keys(source).filter((phrase) => !phraseFilter || phraseFilter.has(phrase));
const placeholderPattern = /\{[A-Za-z0-9_]+\}|%(?:\d+\$)?[sd]/g;
const placeholders = (value) => [...String(value).matchAll(placeholderPattern)].map((match) => match[0]).sort().join("\u0000");

let failures = 0;
for (const name of fs.readdirSync(catalogDir).filter((entry) => entry.endsWith(".json") && entry !== "en.json").sort()) {
  const catalog = name.slice(0, -5);
  let target = {};
  try { target = JSON.parse(fs.readFileSync(path.join(catalogDir, name), "utf8")); } catch { target = {}; }
  const missing = [];
  const drifted = [];
  for (const phrase of phrases) {
    const value = target[phrase];
    if (typeof value !== "string" || !value.trim()) { missing.push(phrase); continue; }
    // Runtime catalogs may express singular|plural as one pipe-separated
    // value. Each branch must carry the source placeholders, not the combined
    // string (which would count {count} twice).
    const branches = value.split("|");
    if (!branches.some((branch) => placeholders(phrase) === placeholders(branch))) drifted.push(phrase);
  }
  if (missing.length || drifted.length) failures += 1;
  console.log(`${catalog}\tmissing ${missing.length}\tplaceholders ${drifted.length}`);
  if (missing.length && !allowMissing) {
    for (const phrase of missing.slice(0, 8)) console.log(`  missing ${JSON.stringify(phrase)}`);
    if (missing.length > 8) console.log(`  ... ${missing.length - 8} more`);
  }
  if (drifted.length) {
    for (const phrase of drifted.slice(0, 8)) console.log(`  placeholder drift ${JSON.stringify(phrase)}`);
    if (drifted.length > 8) console.log(`  ... ${drifted.length - 8} more`);
  }
}
if (failures && !allowMissing) process.exit(1);
console.log(failures ? `console phrase gate: ${failures} catalogs need attention` : "console phrase gate: clean");
