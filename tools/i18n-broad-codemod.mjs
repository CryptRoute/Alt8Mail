#!/usr/bin/env node
/* Broad pass over remaining UI-shaped string literals with technical-context guards. */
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
  if (value.startsWith("<") || /^(use strict|noopener noreferrer)$/i.test(value)) return false;
  if (/^[a-z0-9-]+(?:\s+[a-z0-9-]+)+$/.test(value)) return false;
  if (/;/.test(value) || /^[a-z-]+\s*:/.test(value)) return false;
  if (/^[A-Z0-9_]+$/.test(value)) return false;
  if (/^(https?:|mailto:|\/api\/|#[\da-f]{3,8}$|Alt8Mail$|TLS$|SPF$|DKIM$|DMARC$|HTML$|LTR$|RTL$|GET$|POST$|PUT$|PATCH$|DELETE$)/i.test(value)) return false;
  if (/^[#.\[]/.test(value) || /^(a8m\.|[a-z0-9_-]+\/[a-z0-9_./-]+$)/i.test(value)) return false;
  if (value.includes("@") || value.includes("prefers-color-scheme")) return false;
  if (/^[a-z0-9_.:-]+$/.test(value)) return false;
  if (/^[\d\s.,:%+–—-]+$/.test(value)) return false;
  if (value.split(/\s+/).length === 1 && value[0] === value[0].toLowerCase()) return false;
  return true;
};
const technicalCalls = new Set([
  "api", "fetch", "querySelector", "querySelectorAll", "getElementById", "closest", "matches",
  "setAttribute", "removeAttribute", "getAttribute", "hasAttribute", "addEventListener", "removeEventListener",
  "dispatchEvent", "createElement", "createTextNode", "execCommand", "formatBlock", "matchMedia",
  "includes", "startsWith", "endsWith", "indexOf", "lastIndexOf", "split", "replace", "replaceAll",
  "match", "test", "parse", "stringify", "is", "getItem", "setItem", "removeItem",
  "setLocale", "initI18n", "t", "tn", "formatBlock", "insertHTML", "queryCommandState"
]);
const technicalProps = new Set(["className", "classList", "id", "href", "src", "style", "type", "dataset", "code", "status", "kind", "value", "name", "key"]);
const replacements = [];
const newKeys = new Map();
const skipped = [];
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
function insideTechnicalCall(ancestors) {
  for (let index = ancestors.length - 1; index >= 0; index -= 1) {
    const node = ancestors[index];
    if (node.type === "CallExpression") {
      const callee = node.callee;
      const name = callee?.type === "Identifier" ? callee.name : callee?.type === "MemberExpression" ? callee.property?.name : "";
      if (technicalCalls.has(name)) return true;
    }
    if (node.type === "ImportDeclaration" || node.type === "ExportNamedDeclaration") return true;
    if (node.type === "BinaryExpression" && ["==", "===", "!=", "!==", "in", "instanceof"].includes(node.operator)) return true;
    if (node.type === "SwitchCase" && node.test) return true;
    if (node.type === "IfStatement" || node.type === "WhileStatement" || node.type === "ForStatement") {
      const test = node.test;
      if (test && test.start <= ancestors[0].start && test.end >= ancestors[0].end) return true;
    }
  }
  return false;
}
walk.ancestor(ast, {
  Literal(node, _state, ancestors) {
    if (typeof node.value !== "string" || !copy(node.value)) return;
    const parent = ancestors[ancestors.length - 2];
    if (parent?.type === "Property" && parent.key === node) return;
    if (parent?.type === "MemberExpression" && parent.property === node) return;
    if (parent?.type === "Property" && parent.value === node) {
      const keyName = parent.key?.name || parent.key?.value;
      if (technicalProps.has(keyName)) return;
      // Only object values that are clearly UI materials.
      if (!["label", "title", "text", "message", "hint", "description", "tip", "keyHelp", "placeholder", "subtitle", "note", "emptyText", "unit", "confirmLabel", "name"].includes(keyName)) return;
    }
    if (insideTechnicalCall(ancestors)) return;
    if (!ancestors.some((item) => ["FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression"].includes(item.type))) {
      // top-level is safe because i18n is initialized with top-level await.
    }
    replacements.push({ start: node.start, end: node.end, replacement: `t(${JSON.stringify(keyFor(node.value, node.start))})` });
  }
});
replacements.sort((a, b) => b.start - a.start);
if (write) {
  let output = source;
  for (const item of replacements) output = output.slice(0, item.start) + item.replacement + output.slice(item.end);
  fs.writeFileSync(file, output);
  if (newKeys.size) {
    const keyFile = path.join(root, "artifacts", `i18n-new-keys-${path.basename(target, ".js")}-broad.json`);
    fs.writeFileSync(keyFile, JSON.stringify(Object.fromEntries(newKeys), null, 2) + "\n");
    console.log(`New keys: ${newKeys.size} -> ${path.relative(root, keyFile)}`);
  }
}
console.log(`${target}: ${replacements.length} broad literals rewrapped${write ? " (written)" : " (report)"}`);
for (const [key, value] of [...newKeys].slice(0, 100)) console.log(`  ${key} = ${value.replace(/\s+/g, " ").slice(0, 110)}`);
if (newKeys.size > 100) console.log(`  … ${newKeys.size - 100} more new keys`);
