#!/usr/bin/env node
/* Normalize machine-translated drafts for the exact structural checks used by
 * i18n-promote: HTML tag spelling, source URLs and source placeholder sets. */
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const en = JSON.parse(fs.readFileSync(path.join(root, "locales", "en.json"), "utf8"));
const urlPattern = /https?:\/\/[^\s<>"']+/g;
const placeholderPattern = /\{[A-Za-z0-9_]+\}/g;

function normalizeText(source, candidate) {
  let text = String(candidate);
  text = text.replace(/<strongs>/g, "<strong>").replace(/<\/strongs>/g, "</strong>");
  text = text.replace(/<\s*strong\s*>/gi, "<strong>").replace(/<\/\s*strong\s*>/gi, "</strong>");
  const sourceUrls = String(source).match(urlPattern) || [];
  if (sourceUrls.length) {
    let index = 0;
    text = text.replace(urlPattern, (match) => {
      const replacement = sourceUrls[index] ?? match;
      index += 1;
      return replacement;
    });
  }
  const sourcePlaceholders = new Set(String(source).match(placeholderPattern) || []);
  if (!sourcePlaceholders.size && placeholderPattern.test(text)) {
    text = text.replace(placeholderPattern, "");
  }
  return text;
}

for (const name of fs.readdirSync(path.join(root, "locales", "drafts"))) {
  if (!name.endsWith(".json") || name.endsWith(".meta.json")) continue;
  const file = path.join(root, "locales", "drafts", name);
  const draft = JSON.parse(fs.readFileSync(file, "utf8"));
  let changed = 0;
  for (const [key, source] of Object.entries(en)) {
    if (!(key in draft)) continue;
    if (typeof source === "string") {
      if (typeof draft[key] !== "string") continue;
      const next = normalizeText(source, draft[key]);
      if (next !== draft[key]) { draft[key] = next; changed += 1; }
    } else if (source && typeof source === "object" && draft[key] && typeof draft[key] === "object") {
      for (const form of Object.keys(draft[key])) {
        const sourceForm = source[form] || source.other;
        if (typeof draft[key][form] !== "string") continue;
        const next = normalizeText(sourceForm, draft[key][form]);
        if (next !== draft[key][form]) { draft[key][form] = next; changed += 1; }
      }
    }
  }
  fs.writeFileSync(file, JSON.stringify(draft, null, 2) + "\n");
  console.log(`${name}: ${changed} value(s) normalized`);
}
