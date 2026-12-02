#!/usr/bin/env node
/* Translate missing non-plural draft keys with line-based plain text. */
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const locale = process.argv[2];
const model = process.env.I18N_MODEL || "gemma4:latest";
const endpoint = (process.env.OLLAMA_ENDPOINT || "http://127.0.0.1:11434").replace(/\/+$/, "");
if (!locale) throw new Error("usage: i18n-web-missing-repair.mjs <locale>");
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
const work = Object.entries(en)
  .filter(([key, value]) => typeof value === "string" && !(key in draft))
  .map(([key, text], index) => ({ key, text, index }));
if (!work.length) { console.log(`${locale}: nothing to repair`); process.exit(0); }

const urlPattern = /https?:\/\/[^\s<>"']+/g;
const placeholderPattern = /\{[A-Za-z0-9_]+\}/g;
function normalize(source, candidate) {
  let text = String(candidate);
  text = text.replace(/<strongs>/g, "<strong>").replace(/<\/strongs>/g, "</strong>");
  const urls = String(source).match(urlPattern) || [];
  if (urls.length) {
    let i = 0;
    text = text.replace(urlPattern, (match) => urls[i++] ?? match);
  }
  const allowed = new Set(String(source).match(placeholderPattern) || []);
  if (!allowed.size && placeholderPattern.test(text)) text = text.replace(placeholderPattern, "");
  return text;
}
function parseLines(content) {
  const map = new Map();
  for (const line of String(content || "").split(/\r?\n/)) {
    const match = line.match(/^\s*(\d+)\s*\|\s*(.*?)\s*$/);
    if (match) map.set(Number(match[1]), match[2]);
  }
  return map;
}
async function translateLines(items) {
  const body = items.map((item) => `${item.index}|${item.text}`).join("\n");
  const response = await fetch(`${endpoint}/api/chat`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      model, stream: false, think: false,
      options: { temperature: 0.1, top_p: 0.9 },
      messages: [
        { role: "system", content: `Translate the text after the first | from English into ${labels[locale]} (${locale}). Keep the leading "<number>|" prefix exactly unchanged. Keep {placeholders}, HTML tags and URLs exactly unchanged. Return exactly one line per input, no commentary.` },
        { role: "user", content: body }
      ]
    }),
    signal: AbortSignal.timeout(240000)
  });
  if (!response.ok) throw new Error(`Ollama HTTP ${response.status}`);
  const data = await response.json();
  return parseLines(data?.message?.content);
}

for (let offset = 0; offset < work.length; offset += 20) {
  const batch = work.slice(offset, offset + 20);
  let output = null;
  for (let attempt = 0; attempt < 3 && !output; attempt += 1) {
    try { output = await translateLines(batch); } catch { output = null; }
  }
  if (!output) { console.warn(`${locale}: batch failed at ${offset}`); continue; }
  for (const item of batch) {
    const translated = output.get(item.index);
    if (!translated) continue;
    draft[item.key] = normalize(item.text, translated);
  }
  console.log(`${locale}: ${Math.min(offset + batch.length, work.length)}/${work.length}`);
}
fs.writeFileSync(draftFile, JSON.stringify(draft, null, 2) + "\n");
console.log(`${locale}: repaired ${work.length} missing string(s)`);
