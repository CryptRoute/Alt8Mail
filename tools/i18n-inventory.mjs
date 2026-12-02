#!/usr/bin/env node
/* AST inventory of user-visible English strings. Temporary Phase 3 helper. */
import fs from "node:fs";
import path from "node:path";
import { parse } from "../.i18n-tools/node_modules/acorn/dist/acorn.mjs";
import * as walk from "../.i18n-tools/node_modules/acorn-walk/dist/walk.mjs";

const root = path.resolve(import.meta.dirname, "..");
const files = process.argv.slice(2).filter((arg) => !arg.startsWith("--"));
if (!files.length) files.push("public/app.js");
const technical = [
  /^https?:/i, /^\/api\//, /^\.[./]/, /^[a-z0-9_-]+\/[a-z0-9_./-]+$/i,
  /^[a-z0-9]+(?:[-_.][a-zA-Z0-9]+)+$/, /^[A-Z0-9_]+$/, /^#[0-9a-f]{3,8}$/i,
  /^[\d\s.,:%+–—-]+$/, /^(GET|POST|PUT|PATCH|DELETE)$/,
  /^(text|application|image|audio|video)\//i, /^Alt8Mail$/, /^(aria|data|role|type|class|id|name|value|href|src|dir|lang)=/i
];
const copy = (value) => {
  const text = String(value || "").trim();
  if (text.length < 3 || !/[A-Za-z]{2,}/.test(text)) return false;
  if (technical.some((pattern) => pattern.test(text))) return false;
  if (/^[a-z-]+$/.test(text)) return false;
  return true;
};
const lineOf = (source, offset) => source.slice(0, offset).split(/\r?\n/).length;
const rows = [];
for (const relative of files) {
  const file = path.join(root, relative);
  if (!fs.existsSync(file)) continue;
  const source = fs.readFileSync(file, "utf8");
  let ast;
  try { ast = parse(source, { ecmaVersion: "latest", sourceType: "module", locations: false }); }
  catch (error) { console.error(`parse ${relative}: ${error.message}`); continue; }
  walk.simple(ast, {
    Literal(node) {
      if (typeof node.value !== "string" || !copy(node.value)) return;
      rows.push({ file: relative, line: lineOf(source, node.start), kind: "literal", value: node.value });
    },
    TemplateElement(node) {
      const text = node.value.cooked || "";
      const visible = [...text.matchAll(/>([^<>]+)</g)].map((match) => match[1].trim()).filter((part) => copy(part));
      if (visible.length) rows.push({ file: relative, line: lineOf(source, node.start), kind: "html-text", value: visible.join(" · ").slice(0, 300) });
      else if (copy(text)) rows.push({ file: relative, line: lineOf(source, node.start), kind: "template", value: text.trim().slice(0, 300) });
    }
  });
}
const unique = [...new Map(rows.map((row) => [`${row.file}:${row.line}:${row.kind}:${row.value}`, row])).values()];
const byKind = {};
for (const row of unique) byKind[row.kind] = (byKind[row.kind] || 0) + 1;
console.log(`Inventory: ${unique.length} candidates`, byKind);
for (const row of unique) console.log(`${row.file}:${row.line}\t${row.kind}\t${row.value.replace(/\s+/g, " ")}`);
