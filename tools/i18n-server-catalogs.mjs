#!/usr/bin/env node
/* Fill server-message catalogs for every shipped webmail locale. */
import fs from "node:fs";
import path from "node:path";
import { requiredPluralForms } from "../scripts/i18n-plural.mjs";

const root = path.resolve(import.meta.dirname, "..");
const catalogRoot = path.join(root, "backend", "internal", "i18n", "catalogs");
const model = process.env.I18N_MODEL || "gemma4:latest";
const endpoint = (process.env.OLLAMA_ENDPOINT || "http://127.0.0.1:11434").replace(/\/+$/, "");
const locale = process.argv[2];
if (!locale) throw new Error("usage: i18n-server-catalogs.mjs <locale>");
const labels = {
  ar: "Arabic", bg: "Bulgarian", cs: "Czech", da: "Danish", de: "German", el: "Greek",
  es: "Spanish", et: "Estonian", fi: "Finnish", fr: "French", he: "Hebrew", hi: "Hindi",
  hr: "Croatian", hu: "Hungarian", id: "Indonesian", it: "Italian", ja: "Japanese",
  ko: "Korean", lt: "Lithuanian", lv: "Latvian", ms: "Malay", nb: "Norwegian Bokmål",
  nl: "Dutch", pl: "Polish", pt: "Portuguese (Brazil)", ro: "Romanian", ru: "Russian",
  sk: "Slovak", sl: "Slovenian", sv: "Swedish", tr: "Turkish", uk: "Ukrainian",
  "zh-Hans": "Simplified Chinese"
};
const english = JSON.parse(fs.readFileSync(path.join(catalogRoot, "en.json"), "utf8"));
const target = path.join(catalogRoot, `${locale}.json`);
const current = fs.existsSync(target) ? JSON.parse(fs.readFileSync(target, "utf8")) : {};
const pending = Object.keys(english).filter((key) => !(key in current) || current[key] === english[key]);
if (!pending.length) { console.log(`${locale}: nothing to do`); process.exit(0); }
const forms = requiredPluralForms(locale);

function stripJson(text) {
  const value = String(text || "").trim().replace(/^```(?:json)?\s*/i, "").replace(/\s*```$/, "");
  try { return JSON.parse(value); } catch {}
  const start = value.indexOf("{");
  const end = value.lastIndexOf("}");
  if (start >= 0 && end > start) { try { return JSON.parse(value.slice(start, end + 1)); } catch {} }
  return null;
}
function placeholders(value) {
  return [...String(value).matchAll(/\{([A-Za-z0-9_]+)\}/g)].map((match) => match[1]).sort();
}
async function translate(entries) {
  const response = await fetch(`${endpoint}/api/chat`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      model, stream: false, think: false, format: "json",
      options: { temperature: 0.1, top_p: 0.9 },
      messages: [
        { role: "system", content: `Translate the values of the JSON object from English into ${labels[locale]} (${locale}). Return only valid JSON with the same keys. Keep placeholders such as {account}, {actor} and {count} unchanged. Keep Alt8Mail and product names unchanged. Plural objects must contain these forms: ${forms.join(", ")}.` },
        { role: "user", content: JSON.stringify(Object.fromEntries(entries.map((key) => [key, english[key]]))) }
      ]
    }),
    signal: AbortSignal.timeout(300000)
  });
  if (!response.ok) throw new Error(`Ollama HTTP ${response.status}`);
  const data = await response.json();
  const output = stripJson(data?.message?.content);
  if (!output) throw new Error("non-JSON response");
  return output;
}

const result = { ...current };
for (let offset = 0; offset < pending.length; offset += 20) {
  const batch = pending.slice(offset, offset + 20);
  let output = null;
  for (let attempt = 1; attempt <= 3 && !output; attempt += 1) {
    try { output = await translate(batch); } catch { output = null; }
  }
  if (!output) throw new Error(`${locale}: batch failed`);
  for (const key of batch) {
    const value = output[key];
    const source = english[key];
    if (typeof source === "string") {
      if (typeof value !== "string" || placeholders(value).join() !== placeholders(source).join()) continue;
      result[key] = value;
    } else if (value && typeof value === "object") {
      const shape = forms.every((form) => typeof value[form] === "string" && value[form].trim());
      if (!shape) continue;
      const holds = Object.keys(value).every((form) => placeholders(value[form]).join() === placeholders(source[form] || source.other).join());
      if (holds) result[key] = value;
    }
  }
}
fs.writeFileSync(target, JSON.stringify(result, null, 2) + "\n");
console.log(`${locale}: ${Object.keys(result).length} keys`);
