#!/usr/bin/env node
/* Repair missing server keys with one short plain-text translation per form. */
import fs from "node:fs";
import path from "node:path";
import { requiredPluralForms } from "../scripts/i18n-plural.mjs";

const root = path.resolve(import.meta.dirname, "..");
const catalogRoot = path.join(root, "backend", "internal", "i18n", "catalogs");
const model = process.env.I18N_MODEL || "gemma4:latest";
const endpoint = (process.env.OLLAMA_ENDPOINT || "http://127.0.0.1:11434").replace(/\/+$/, "");
const locale = process.argv[2];
if (!locale) throw new Error("usage: i18n-server-plural-repair.mjs <locale>");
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
const catalog = JSON.parse(fs.readFileSync(target, "utf8"));
const missing = Object.keys(english).filter((key) => !(key in catalog));
const forms = requiredPluralForms(locale);

async function translateText(text, form) {
  const response = await fetch(`${endpoint}/api/chat`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      model, stream: false, think: false,
      options: { temperature: 0.1, top_p: 0.9 },
      messages: [
        { role: "system", content: `Translate one software interface string from English to ${labels[locale]} (${locale})${form ? ` for the CLDR plural category "${form}"` : ""}. Keep {placeholders} exactly. Return only the translated text, no quotes, no explanation.` },
        { role: "user", content: text }
      ]
    }),
    signal: AbortSignal.timeout(120000)
  });
  if (!response.ok) throw new Error(`Ollama HTTP ${response.status}`);
  const data = await response.json();
  const output = String(data?.message?.content || "").trim().replace(/^["'`]|["'`]$/g, "").trim();
  if (!output) throw new Error("empty translation");
  return output;
}

for (const key of missing) {
  const source = english[key];
  if (typeof source === "string") {
    catalog[key] = await translateText(source, "");
  } else {
    const value = {};
    for (const form of forms) value[form] = await translateText(source[form] || source.other, form);
    catalog[key] = value;
  }
  console.log(locale, key, "ok");
}
fs.writeFileSync(target, JSON.stringify(catalog, null, 2) + "\n");
console.log(`${locale}: ${missing.length} repaired`);
