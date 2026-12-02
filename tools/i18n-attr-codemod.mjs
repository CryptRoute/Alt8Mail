#!/usr/bin/env node
/* Wrap static translatable attributes inside template-literal HTML. */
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
const ast = parse(source, { ecmaVersion: "latest", sourceType: "module" });
const functionTypes = new Set(["FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression"]);
const existingByValue = new Map();
for (const [key, value] of Object.entries(english)) if (typeof value === "string") existingByValue.set(value, key);
const attributes = new Set(["placeholder", "title", "aria-label", "aria-description", "alt"]);
const sections = [];
for (const match of source.matchAll(/\/\* =+\s*\n\s*(.+?)\s*\n\s*=+ \*\//g)) sections.push({ offset: match.index, name: match[1].trim() });
const sectionAt = (offset) => {
  let value = "ui";
  for (const section of sections) { if (section.offset > offset) break; value = section.name; }
  return value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 40) || "ui";
};
const slug = (text) => text.toLowerCase().replace(/&[a-z#0-9]+;/g, "-").replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 48) || "text";
const decode = (text) => String(text).replace(/&amp;/g, "&").replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&nbsp;/g, " ");
const copy = (text) => {
  const value = String(text || "").trim();
  if (value.length < 2 || !/[A-Za-z]{2,}/.test(value)) return false;
  if (/^[A-Z0-9_]+$/.test(value)) return false;
  if (/^[a-z][a-z0-9_.-]*$/.test(value)) return false;
  if (/[@]/.test(value) || /&#10;/.test(value)) return false;
  if (/^(https?:|\/api\/|Alt8Mail$|TLS$|SPF$|DKIM$|DMARC$)/i.test(value)) return false;
  if (/^[\d\s.,:%+–—-]+$/.test(value)) return false;
  return true;
};
const replacements = [];
const newKeys = new Map();
let counter = 0;
walk.ancestor(ast, {
  TemplateElement(node, _state, ancestors) {
    if (!ancestors.some((item) => functionTypes.has(item.type))) return;
    const raw = source.slice(node.start, node.end);
    for (const match of raw.matchAll(/\b(placeholder|title|aria-label|aria-description|alt)=(["'])([^"']+)\2/g)) {
      const attribute = match[1];
      const value = decode(match[3]).trim();
      if (!attributes.has(attribute) || !copy(value) || /[${}]/.test(value)) continue;
      let key = existingByValue.get(value);
      if (!key) {
        const base = `ui.${sectionAt(node.start)}.${slug(value)}`;
        key = base;
        while (newKeys.has(key) && newKeys.get(key) !== value) key = `${base}-${++counter}`;
        newKeys.set(key, value);
      }
      const start = node.start + match.index + match[0].indexOf(match[2]) + 1;
      const end = start + match[3].length;
      replacements.push({ start, end, replacement: `\${esc(t(${JSON.stringify(key)}))}`, key, value });
    }
  }
});
replacements.sort((a, b) => b.start - a.start);
if (write) {
  let output = source;
  for (const item of replacements) output = output.slice(0, item.start) + item.replacement + output.slice(item.end);
  fs.writeFileSync(file, output);
  if (newKeys.size) {
    const keyFile = path.join(root, "artifacts", `i18n-new-keys-${path.basename(target, ".js")}-attrs.json`);
    fs.writeFileSync(keyFile, JSON.stringify(Object.fromEntries(newKeys), null, 2) + "\n");
    console.log(`New keys: ${newKeys.size} -> ${path.relative(root, keyFile)}`);
  }
}
console.log(`${target}: ${replacements.length} attributes rewrapped${write ? " (written)" : " (report)"}`);
for (const [key, value] of [...newKeys].slice(0, 80)) console.log(`  ${key} = ${value.slice(0, 100)}`);
if (newKeys.size > 80) console.log(`  … ${newKeys.size - 80} more new keys`);
