#!/usr/bin/env node
/* Wrap UI object-property literals with t(). i18n is initialized at module top-level. */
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
const keys = new Set(["label", "hint", "description", "placeholder", "subtitle", "emptyText", "confirmLabel", "title", "message", "unit", "ariaLabel", "eyebrow", "tip", "keyHelp"]);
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
  if (/^(https?:|\/api\/|Alt8Mail$|TLS$|SPF$|DKIM$|DMARC$|LTR$|RTL$)/i.test(value)) return false;
  if (/[@]/.test(value)) return false;
  if (/^[\d\s.,:%+–—-]+$/.test(value)) return false;
  return true;
};
const replacements = [];
const newKeys = new Map();
let counter = 0;
walk.ancestor(ast, {
  Property(node, _state, ancestors) {
    const keyName = node.key?.name || node.key?.value;
    if (!keys.has(keyName) || node.computed) return;
    const valueNode = node.value;
    let text = "";
    if (valueNode.type === "Literal" && typeof valueNode.value === "string") text = valueNode.value;
    else if (valueNode.type === "TemplateLiteral" && valueNode.expressions.length === 0) text = valueNode.quasis[0].value.cooked || "";
    else return;
    if (!copy(text)) return;
    // Skip API payload properties when the surrounding object is clearly request data.
    const owner = ancestors[ancestors.length - 2];
    if (owner?.type === "ObjectExpression") {
      const parent = ancestors[ancestors.length - 3];
      if (parent?.type === "CallExpression") {
        const callee = parent.callee;
        const name = callee?.type === "Identifier" ? callee.name : callee?.type === "MemberExpression" ? callee.property?.name : "";
        if (["api", "fetch", "postJson", "putJson"].includes(name)) return;
      }
    }
    let key = existingByValue.get(text);
    if (!key) {
      const base = `ui.${sectionAt(node.start)}.${slug(text)}`;
      key = base;
      while (newKeys.has(key) && newKeys.get(key) !== text) key = `${base}-${++counter}`;
      newKeys.set(key, text);
    }
    replacements.push({ start: valueNode.start, end: valueNode.end, replacement: `t(${JSON.stringify(key)})` });
  }
});
replacements.sort((a, b) => b.start - a.start);
if (write) {
  let output = source;
  for (const item of replacements) output = output.slice(0, item.start) + item.replacement + output.slice(item.end);
  fs.writeFileSync(file, output);
  if (newKeys.size) {
    const keyFile = path.join(root, "artifacts", `i18n-new-keys-${path.basename(target, ".js")}-objects.json`);
    fs.writeFileSync(keyFile, JSON.stringify(Object.fromEntries(newKeys), null, 2) + "\n");
    console.log(`New keys: ${newKeys.size} -> ${path.relative(root, keyFile)}`);
  }
}
console.log(`${target}: ${replacements.length} object properties rewrapped${write ? " (written)" : " (report)"}`);
for (const [key, value] of [...newKeys].slice(0, 80)) console.log(`  ${key} = ${value.replace(/\s+/g, " ").slice(0, 100)}`);
if (newKeys.size > 80) console.log(`  … ${newKeys.size - 80} more new keys`);
