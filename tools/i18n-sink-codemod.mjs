#!/usr/bin/env node
/* Wrap literal strings passed to known UI sinks with t(). */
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
const translatableAttributes = new Set(["aria-label", "title", "placeholder", "alt", "aria-description"]);
const translatableProps = new Set(["label", "placeholder", "description", "hint", "emptyText", "subtitle", "ariaLabel", "title", "message", "confirmLabel", "eyebrow"]);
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
  if (/^(https?:|\/api\/|Alt8Mail$|TLS$|SPF$|DKIM$|DMARC$)/i.test(value)) return false;
  if (/^[\d\s.,:%+–—-]+$/.test(value)) return false;
  return true;
};
const replacements = [];
const newKeys = new Map();
const skipped = [];
let counter = 0;

function add(node, ancestors, text) {
  if (!copy(text)) return;
  if (!ancestors.some((item) => functionTypes.has(item.type))) { skipped.push({ line: source.slice(0, node.start).split(/\r?\n/).length, text }); return; }
  let key = existingByValue.get(text);
  if (!key) {
    const base = `ui.${sectionAt(node.start)}.${slug(text)}`;
    key = base;
    while (newKeys.has(key) && newKeys.get(key) !== text) key = `${base}-${++counter}`;
    newKeys.set(key, text);
  }
  replacements.push({ start: node.start, end: node.end, replacement: `t(${JSON.stringify(key)})` });
}

walk.ancestor(ast, {
  Literal(node, _state, ancestors) {
    if (typeof node.value !== "string" || !copy(node.value)) return;
    const parent = ancestors[ancestors.length - 2];
    const grand = ancestors[ancestors.length - 3];
    if (parent?.type === "CallExpression" && parent.arguments[0] === node) {
      const callee = parent.callee;
      const name = callee?.type === "Identifier" ? callee.name : callee?.type === "MemberExpression" && callee.property?.name;
      if (name === "showToast") add(node, ancestors, node.value);
      return;
    }
    if (parent?.type === "NewExpression" && parent.callee?.name === "Error" && parent.arguments[0] === node) add(node, ancestors, node.value);
    if (parent?.type === "AssignmentExpression" && parent.right === node) {
      const left = parent.left;
      if (left?.type === "MemberExpression" && ["textContent", "innerText", "placeholder", "title"].includes(left.property?.name)) add(node, ancestors, node.value);
    }
    if (parent?.type === "CallExpression" && parent.arguments[1] === node) {
      const callee = parent.callee;
      const name = callee?.type === "MemberExpression" ? callee.property?.name : "";
      if (name === "setAttribute") {
        const attribute = parent.arguments[0];
        if (attribute?.type === "Literal" && translatableAttributes.has(String(attribute.value))) add(node, ancestors, node.value);
      }
    }
    if (parent?.type === "Property" && parent.value === node && inheritedObject(parent, ancestors)) {
      const keyName = parent.key?.name || parent.key?.value;
      if (translatableProps.has(keyName)) add(node, ancestors, node.value);
    }
    if ((parent?.type === "ConditionalExpression" || parent?.type === "LogicalExpression") &&
        (parent.consequent === node || parent.alternate === node || parent.right === node)) {
      const holder = ancestors[ancestors.length - 3];
      if (sinkAccepts(holder, ancestors)) add(node, ancestors, node.value);
    }
  }
});

function inheritedObject(parent, ancestors) {
  const holder = ancestors[ancestors.length - 3];
  if (holder?.type !== "ObjectExpression") return false;
  const call = ancestors[ancestors.length - 4];
  return call?.type === "CallExpression" && ["appConfirm", "appPrompt", "openDomainBlockedDialog", "settleConfirm"].includes(call.callee?.name);
}

function sinkAccepts(holder, ancestors) {
  if (!holder) return false;
  if (holder.type === "AssignmentExpression") {
    const left = holder.left;
    return left?.type === "MemberExpression" && ["textContent", "innerText", "placeholder", "title"].includes(left.property?.name);
  }
  if (holder.type === "CallExpression") {
    const name = holder.callee?.type === "Identifier" ? holder.callee.name : holder.callee?.type === "MemberExpression" ? holder.callee.property?.name : "";
    if (name === "showToast") return true;
    if (name !== "setAttribute") return false;
    const attribute = holder.arguments[0];
    return attribute?.type === "Literal" && translatableAttributes.has(String(attribute.value));
  }
  if (holder.type === "Property") {
    const keyName = holder.key?.name || holder.key?.value;
    return translatableProps.has(keyName) && inheritedObject(holder, ancestors);
  }
  return false;
}

replacements.sort((a, b) => b.start - a.start);
if (write) {
  let output = source;
  for (const item of replacements) output = output.slice(0, item.start) + item.replacement + output.slice(item.end);
  fs.writeFileSync(file, output);
  if (newKeys.size) {
    const keyFile = path.join(root, "artifacts", `i18n-new-keys-${path.basename(target, ".js")}-sinks.json`);
    fs.writeFileSync(keyFile, JSON.stringify(Object.fromEntries(newKeys), null, 2) + "\n");
    console.log(`New keys: ${newKeys.size} -> ${path.relative(root, keyFile)}`);
  }
}
console.log(`${target}: ${replacements.length} sink strings rewrapped${write ? " (written)" : " (report)"} · ${skipped.length} top-level skipped`);
for (const [key, value] of [...newKeys].slice(0, 80)) console.log(`  ${key} = ${value.replace(/\s+/g, " ").slice(0, 100)}`);
if (newKeys.size > 80) console.log(`  … ${newKeys.size - 80} more new keys`);
