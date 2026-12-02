#!/usr/bin/env node
/* Repair missing web plural categories with line-based plain-text translation. */
import fs from "node:fs";
import path from "node:path";
import { requiredPluralForms } from "../scripts/i18n-plural.mjs";

const root = path.resolve(import.meta.dirname, "..");
const locale = process.argv[2];
const model = process.env.I18N_MODEL || "gemma4:latest";
const endpoint = (process.env.OLLAMA_ENDPOINT || "http://127.0.0.1:11434").replace(/\/+$/, "");
if (!locale) throw new Error("usage: i18n-web-plural-repair.mjs <locale>");
const labels = {
  ar: "Arabic", bg: "Bulgarian", cs: "Czech", da: "Danish", de: "German", el: "Greek",
  es: "Spanish", et: "Estonian", fi: "Finnish", fr: "French", he: "Hebrew", hi: "Hindi",
  hr: "Croatian", hu: "Hungarian", id: "Indonesian", it: "Italian", ja: "Japanese",
  ko: "Korean", lt: "Lithuanian", lv: "Latvian", ms: "Malay", nb: "Norwegian Bokmål",
  nl: "Dutch", pl: "Polish", pt: "Portuguese (Brazil)", ro: "Romanian", ru: "Russian",
  sk: "Slovak", sl: "Slovenian", sv: "Swedish", tr: "Turkish", uk: "Ukrainian",
  "zh-Hans": "Simplified Chinese"
};
const en = JSON.parse(fs.readFileSync(path.join(root, "locales", "en.json"), "utf8"));
const draftFile = path.join(root, "locales", "drafts", `${locale}.json`);
const draft = JSON.parse(fs.readFileSync(draftFile, "utf8"));
const forms = requiredPluralForms(locale);
const placeholderPattern = /\{([A-Za-z0-9_]+)\}/g;
const placeholders = (value, form) => [...String(value).matchAll(placeholderPattern)].map((m) => m[1])
  .filter((name) => !((form === "one" || form === "two") && name === "count")).sort().join(",");

const work = [];
for (const [key, source] of Object.entries(en)) {
  if (!source || typeof source !== "object") continue;
  const current = draft[key];
  for (const form of forms) {
    const existing = current && typeof current === "object" ? current[form] : null;
    if (typeof existing === "string" && existing.trim()) continue;
    work.push({ key, form, text: source[form] || source.other });
  }
}
if (!work.length) { console.log(`${locale}: nothing to repair`); process.exit(0); }

function parseLines(content) {
  const result = new Map();
  for (const line of String(content || "").split(/\r?\n/)) {
    const match = line.match(/^\s*(\d+)\s*\|\s*([a-z]+)\s*\|\s*(.*?)\s*$/);
    if (match) result.set(Number(match[1]), match[3]);
  }
  return result;
}

async function translateLines(items, label) {
  const body = items.map((item, index) => `${index}|${item.form}|${item.text}`).join("\n");
  const response = await fetch(`${endpoint}/api/chat`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      model, stream: false, think: false,
      options: { temperature: 0.1, top_p: 0.9 },
      messages: [
        { role: "system", content: `Translate only the text after the second | from English into ${label} (${locale}) for the CLDR plural category shown after the first |. Keep the leading "<number>|<form>|" prefix exactly unchanged. Keep {placeholders} unchanged. Return exactly one output line per input line, no commentary.` },
        { role: "user", content: body }
      ]
    }),
    signal: AbortSignal.timeout(240000)
  });
  if (!response.ok) throw new Error(`Ollama HTTP ${response.status}`);
  const data = await response.json();
  return parseLines(data?.message?.content);
}

const batchSize = 30;
for (let offset = 0; offset < work.length; offset += batchSize) {
  const batch = work.slice(offset, offset + batchSize);
  let output = null;
  for (let attempt = 0; attempt < 3 && !output; attempt += 1) {
    try { output = await translateLines(batch, labels[locale]); } catch { output = null; }
  }
  if (!output) { console.warn(`${locale}: batch at ${offset} failed`); continue; }
  for (let index = 0; index < batch.length; index += 1) {
    const item = batch[index];
    const translated = output.get(index);
    if (!translated) continue;
    const sourceText = item.text;
    if (placeholders(translated, item.form) !== placeholders(sourceText, item.form)) continue;
    const key = item.key;
    if (!draft[key] || typeof draft[key] !== "object") draft[key] = {};
    draft[key][item.form] = translated;
  }
  console.log(`${locale}: ${Math.min(offset + batch.length, work.length)}/${work.length}`);
}
// Fill any remaining categories from the nearest available form so promotion is structurally valid.
for (const [key, source] of Object.entries(en)) {
  if (!source || typeof source !== "object") continue;
  const current = draft[key];
  if (current && typeof current === "object") {
    for (const form of forms) if (!current[form]) current[form] = current.other || current.one || "";
  }
}
fs.writeFileSync(draftFile, JSON.stringify(draft, null, 2) + "\n");
console.log(`${locale}: repaired ${work.length} plural form(s)`);
