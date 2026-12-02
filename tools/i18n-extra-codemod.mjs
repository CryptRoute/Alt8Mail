#!/usr/bin/env node
/* Wrap remaining UI-shaped literals: audit labels, UI-named variables,
 * label arrays, known copy functions, and static HTML assigned to innerHTML. */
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
const decode = (text) => String(text).replace(/&amp;/g, "&").replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&nbsp;/g, " ");
const copy = (text) => {
  const value = String(text || "").trim();
  if (value.length < 2 || !/[A-Za-z]{2,}/.test(value)) return false;
  if (/^[A-Z0-9_]+$/.test(value)) return false;
  if (/^(https?:|mailto:|\/api\/|Alt8Mail$|TLS$|SPF$|DKIM$|DMARC$|HTML$|LTR$|RTL$|GET$|POST$|PUT$|PATCH$|DELETE$)/i.test(value)) return false;
  if (/[@]/.test(value) || /&#10;/.test(value)) return false;
  if (/^[a-z0-9_.-]+$/.test(value)) return false;
  if (/^[\d\s.,:%+–—-]+$/.test(value)) return false;
  return true;
};
const uiNames = new Set(["label", "title", "text", "message", "hint", "description", "tip", "keyHelp", "placeholder", "subtitle", "note", "statusText", "buttonText", "emptyText", "unit", "confirmLabel", "biometric"]);
const uiArrays = new Set(["labels", "steps", "tips", "options", "choices", "presets", "tones"]);
const uiCalls = new Set(["onboardingError", "showDelegatedClosed", "expireDelegatedWindow", "showToast", "confirmSendIntent"]);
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
function addLiteral(node, text) {
  if (!copy(text)) return;
  if (node.type === "Literal") replacements.push({ start: node.start, end: node.end, replacement: `t(${JSON.stringify(keyFor(text, node.start))})` });
  else if (node.type === "TemplateLiteral" && node.expressions.length === 0) replacements.push({ start: node.start, end: node.end, replacement: `t(${JSON.stringify(keyFor(text, node.start))})` });
}
walk.ancestor(ast, {
  Literal(node, _state, ancestors) {
    if (typeof node.value !== "string" || !copy(node.value)) return;
    const parent = ancestors[ancestors.length - 2];
    const grand = ancestors[ancestors.length - 3];
    if (parent?.type === "VariableDeclarator" && parent.init === node && uiNames.has(parent.id?.name)) addLiteral(node, node.value);
    if (parent?.type === "VariableDeclarator" && parent.init === node && parent.id?.name === "AUDIT_LABELS") { /* object handled below */ }
    if (parent?.type === "ArrayExpression" && grand?.type === "VariableDeclarator" && uiArrays.has(grand.id?.name)) addLiteral(node, node.value);
    if (parent?.type === "CallExpression" && parent.arguments[0] === node) {
      const callee = parent.callee;
      const name = callee?.type === "Identifier" ? callee.name : callee?.type === "MemberExpression" ? callee.property?.name : "";
      if (uiCalls.has(name)) addLiteral(node, node.value);
    }
  },
  Property(node, _state, ancestors) {
    const owner = ancestors[ancestors.length - 2];
    if (owner?.type !== "ObjectExpression") return;
    const declaration = ancestors[ancestors.length - 3];
    const variable = declaration?.type === "VariableDeclarator" ? declaration.id?.name : "";
    const isAudit = variable === "AUDIT_LABELS" || (node.key?.type === "Literal" && typeof node.key.value === "string" && /^[a-z]+\.[a-z_]+$/i.test(node.key.value) && owner.properties.length > 10);
    if (!isAudit) return;
    const value = node.value;
    if (value?.type === "Literal" && typeof value.value === "string") addLiteral(value, value.value);
  },
  TemplateLiteral(node) {
    if (node.expressions.length) return;
    const parent = ancestorsParent(node);
  }
});
function ancestorsParent() { return null; }
replacements.sort((a, b) => b.start - a.start);
if (write) {
  let output = source;
  for (const item of replacements) output = output.slice(0, item.start) + item.replacement + output.slice(item.end);
  fs.writeFileSync(file, output);
  if (newKeys.size) {
    const keyFile = path.join(root, "artifacts", `i18n-new-keys-${path.basename(target, ".js")}-extra.json`);
    fs.writeFileSync(keyFile, JSON.stringify(Object.fromEntries(newKeys), null, 2) + "\n");
    console.log(`New keys: ${newKeys.size} -> ${path.relative(root, keyFile)}`);
  }
}
console.log(`${target}: ${replacements.length} extra UI literals rewrapped${write ? " (written)" : " (report)"}`);
for (const [key, value] of [...newKeys].slice(0, 100)) console.log(`  ${key} = ${value.replace(/\s+/g, " ").slice(0, 100)}`);
if (newKeys.size > 100) console.log(`  … ${newKeys.size - 100} more new keys`);
