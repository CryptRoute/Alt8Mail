#!/usr/bin/env node
/*
 * Wrap visible text nodes inside template-literal HTML with t() calls.
 *
 * Only templates inside a function are rewritten; top-level constants are
 * reported for manual handling because t() is not ready at module evaluation.
 * Existing catalog values are reused by exact English text to avoid duplicate
 * keys.
 *
 * Usage:
 *   node tools/i18n-html-codemod.mjs public/app.js --report
 *   node tools/i18n-html-codemod.mjs public/app.js --write
 */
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
const technical = new Set(["Alt8Mail", "HTML", "LTR", "RTL", "TLS", "SPF", "DKIM", "DMARC", "SMTP", "IMAP", "OAuth", "SAML", "SSO", "API", "CSV", "JSON", "MIME", "RFC", "VIP", "PDF", "PNG", "JPG"]);
const existingByValue = new Map();
for (const [key, value] of Object.entries(english)) {
  if (typeof value === "string") existingByValue.set(value, key);
}

const sections = [];
for (const match of source.matchAll(/\/\* =+\s*\n\s*(.+?)\s*\n\s*=+ \*\//g)) {
  sections.push({ offset: match.index, name: match[1].trim() });
}
function sectionAt(offset) {
  let found = null;
  for (const section of sections) {
    if (section.offset > offset) break;
    found = section;
  }
  return found ? found.name : "ui";
}
function namespace(ancestors, offset) {
  const section = sectionAt(offset).toLowerCase()
    .replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 40) || "ui";
  return `ui.${section}`;
}
function slugify(text) {
  return text.toLowerCase()
    .replace(/&[a-z#0-9]+;/g, "-")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 48) || "text";
}
const decode = (text) => String(text)
  .replace(/&amp;/g, "&").replace(/&quot;/g, '"').replace(/&#39;/g, "'")
  .replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&nbsp;/g, " ");
const copy = (text) => {
  const value = String(text || "").trim();
  if (value.length < 2 || !/[A-Za-z]{2,}/.test(value)) return false;
  if (technical.has(value)) return false;
  if (/^[A-Z0-9_]+$/.test(value)) return false;
  if (/^(https?:|\/api\/|#[\da-f]{3,8})/i.test(value)) return false;
  if (/^\{\{?[\w.-]+\}?\}$/.test(value)) return false;
  if (/^[\d\s.,:%+–—-]+$/.test(value)) return false;
  return true;
};

const replacements = [];
const newKeys = new Map();
const topLevel = [];
let keyCounter = 0;
walk.ancestor(ast, {
  TemplateElement(node, _state, ancestors) {
    const raw = source.slice(node.start, node.end);
    if (!raw.includes(">")) return;
    const insideFunction = ancestors.some((item) => functionTypes.has(item.type));
    const section = sectionAt(node.start);
    for (const match of raw.matchAll(/>([^<>]+)</g)) {
      const full = match[1];
      const core = decode(full.trim());
      if (!copy(core)) continue;
      if (/[{}$]/.test(core)) continue;
      const before = raw.slice(0, match.index);
      if ((before.match(/<(style|script)\b/gi) || []).length > (before.match(/<\/(style|script)>/gi) || []).length) continue;
      if (!insideFunction) {
        topLevel.push({ file: target, line: source.slice(0, node.start + match.index).split(/\r?\n/).length, section, value: core });
        continue;
      }
      let key = existingByValue.get(core);
      if (!key) {
        const base = `${namespace(ancestors, node.start)}.${slugify(core)}`;
        key = base;
        while (newKeys.has(key) && newKeys.get(key) !== core) key = `${base}-${++keyCounter}`;
        newKeys.set(key, core);
      }
      const leading = full.match(/^\s*/)[0];
      const trailing = full.match(/\s*$/)[0];
      const replacement = `${leading}\${t(${JSON.stringify(key)})}${trailing}`;
      replacements.push({ start: node.start + match.index + 1, end: node.start + match.index + 1 + full.length, replacement, key, core });
    }
  }
});

replacements.sort((a, b) => b.start - a.start);
let output = source;
if (write) {
  for (const item of replacements) output = output.slice(0, item.start) + item.replacement + output.slice(item.end);
  fs.writeFileSync(file, output);
  if (newKeys.size) {
    const keyFile = path.join(root, "artifacts", `i18n-new-keys-${path.basename(target, ".js")}.json`);
    fs.mkdirSync(path.dirname(keyFile), { recursive: true });
    fs.writeFileSync(keyFile, JSON.stringify(Object.fromEntries(newKeys), null, 2) + "\n");
    console.log(`New keys: ${newKeys.size} -> ${path.relative(root, keyFile)}`);
  }
}
console.log(`${target}: ${replacements.length} text nodes rewrapped${write ? " (written)" : " (report)"} · ${topLevel.length} top-level skipped`);
for (const [key, value] of [...newKeys].slice(0, 100)) console.log(`  ${key} = ${value.replace(/\s+/g, " ").slice(0, 100)}`);
if (newKeys.size > 100) console.log(`  … ${newKeys.size - 100} more new keys`);
for (const item of topLevel.slice(0, 80)) console.log(`  TOP ${item.file}:${item.line} [${item.section}] ${item.value.replace(/\s+/g, " ")}`);
if (topLevel.length > 80) console.log(`  … ${topLevel.length - 80} more top-level`);
