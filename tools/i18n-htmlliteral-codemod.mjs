#!/usr/bin/env node
/* Localize text nodes in single/double-quoted HTML strings assigned to innerHTML. */
import fs from "node:fs";
import path from "node:path";
import { parse } from "../.i18n-tools/node_modules/acorn/dist/acorn.mjs";
import * as walk from "../.i18n-tools/node_modules/acorn-walk/dist/walk.mjs";

const root = path.resolve(import.meta.dirname, "..");
const target = process.argv[2] || "public/app.js";
const write = process.argv.includes("--write");
const file = path.join(root, target);
const source = fs.readFileSync(file, "utf8");
const english = JSON.parse(fs.readFileSync(path.join(root, "locales", "en.json"), "utf8"));
const ast = parse(source, { ecmaVersion: "latest", sourceType: "module", allowAwaitOutsideFunction: true });
const existingByValue = new Map();
for (const [key, value] of Object.entries(english)) if (typeof value === "string") existingByValue.set(value, key);
const sections = [];
for (const match of source.matchAll(/\/\* =+\s*\n\s*(.+?)\s*\n\s*=+ \*\//g)) sections.push({ offset: match.index, name: match[1].trim() });
const sectionAt = (offset) => {
  let value = "ui";
  for (const section of sections) { if (section.offset > offset) break; value = section.name; }
  return value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 40) || "ui";
};
const slug = (text) => text.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 48) || "text";
const copy = (text) => {
  const value = String(text || "").trim();
  if (value.length < 2 || !/[A-Za-z]{2,}/.test(value)) return false;
  if (/^[A-Z0-9_]+$/.test(value)) return false;
  if (/^[\d\s.,:%+–—-]+$/.test(value)) return false;
  return true;
};
const replacements = [];
const newKeys = new Map();
let counter = 0;
function keyFor(text, offset) {
  let key = existingByValue.get(text);
  if (!key) {
    const base = `ui.${sectionAt(offset)}.${slug(text)}`;
    key = base;
    while (newKeys.has(key) && newKeys.get(key) !== text) key = `${base}-${++counter}`;
    newKeys.set(key, text);
  }
  return key;
}
walk.ancestor(ast, {
  Literal(node, _state, ancestors) {
    if (typeof node.value !== "string" || !node.value.includes("<") || !node.value.includes(">")) return;
    // Any string that contains HTML is markup, so its text nodes are safe to wrap.
    const matches = [...node.value.matchAll(/>([^<>]+)</g)];
    const firstTag = node.value.indexOf("<");
    const lastTag = node.value.lastIndexOf(">");
    if (firstTag > 0 && copy(node.value.slice(0, firstTag))) {
      matches.unshift({ index: -1, 1: node.value.slice(0, firstTag), boundary: true });
    }
    if (lastTag >= 0 && lastTag + 1 < node.value.length && copy(node.value.slice(lastTag + 1))) {
      matches.push({ index: lastTag, 1: node.value.slice(lastTag + 1), boundary: true, tail: true });
    }
    const parts = [];
    let last = 0;
    for (const match of matches) {
      if (!copy(match[1])) continue;
      const start = match.tail ? lastTag + 1 : match.boundary ? 0 : match.index + 1;
      const end = start + match[1].length;
      if (start > last) parts.push(JSON.stringify(node.value.slice(last, start)));
      parts.push(`t(${JSON.stringify(keyFor(match[1], node.start))})`);
      last = end;
    }
    if (!parts.length) return;
    if (last < node.value.length) parts.push(JSON.stringify(node.value.slice(last)));
    replacements.push({ start: node.start, end: node.end, replacement: parts.join(" + ") });
  }
});
replacements.sort((a, b) => b.start - a.start);
if (write) {
  let output = source;
  for (const item of replacements) output = output.slice(0, item.start) + item.replacement + output.slice(item.end);
  fs.writeFileSync(file, output);
  if (newKeys.size) {
    const keyFile = path.join(root, "artifacts", `i18n-new-keys-${path.basename(target, ".js")}-htmlstrings.json`);
    fs.writeFileSync(keyFile, JSON.stringify(Object.fromEntries(newKeys), null, 2) + "\n");
    console.log(`New keys: ${newKeys.size} -> ${path.relative(root, keyFile)}`);
  }
}
console.log(`${target}: ${replacements.length} innerHTML literals rewrapped${write ? " (written)" : " (report)"}`);
for (const [key, value] of [...newKeys].slice(0, 60)) console.log(`  ${key} = ${value.replace(/\s+/g, " ").slice(0, 100)}`);
