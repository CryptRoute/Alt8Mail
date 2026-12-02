#!/usr/bin/env node
/* Translate the server-rendered mobile upload page keys for the 12 shipped
 * server catalogs. Uses the same local Ollama endpoint as the web draft tool. */
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const catalogRoot = path.join(root, "backend", "internal", "i18n", "catalogs");
const model = process.env.I18N_MODEL || "gemma4:latest";
const endpoint = (process.env.OLLAMA_ENDPOINT || "http://127.0.0.1:11434").replace(/\/+$/, "");
const english = JSON.parse(fs.readFileSync(path.join(catalogRoot, "en.json"), "utf8"));
const keys = Object.keys(english).filter((key) => key.startsWith("server.upload."));
const languageNames = {
  ar: "Arabic", de: "German", es: "Spanish", fr: "French", it: "Italian", ja: "Japanese",
  ko: "Korean", nl: "Dutch", pt: "Portuguese (Brazil)", ru: "Russian", "zh-Hans": "Simplified Chinese"
};

function stripJson(text) {
  const value = String(text || "").trim().replace(/^```(?:json)?\s*/i, "").replace(/\s*```$/, "");
  try { return JSON.parse(value); } catch {}
  const start = value.indexOf("{");
  const end = value.lastIndexOf("}");
  if (start >= 0 && end > start) { try { return JSON.parse(value.slice(start, end + 1)); } catch {} }
  return null;
}

async function translate(catalog, label, entries) {
  const payload = Object.fromEntries(entries.map((key) => [key, english[key]]));
  const response = await fetch(`${endpoint}/api/chat`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      model, stream: false, think: false, format: "json",
      options: { temperature: 0.1, top_p: 0.9 },
      messages: [
        { role: "system", content: `Translate the values of the JSON object from English into ${label}. Return only a valid JSON object with exactly the same keys. Keep placeholders such as {tenant}, {owner}, {time}, {max} and {expiry} unchanged. Keep product names and URLs unchanged. Use concise interface language.` },
        { role: "user", content: JSON.stringify(payload) }
      ]
    }),
    signal: AbortSignal.timeout(240000)
  });
  if (!response.ok) throw new Error(`Ollama HTTP ${response.status}`);
  const data = await response.json();
  const output = stripJson(data?.message?.content);
  if (!output) throw new Error("non-JSON response");
  for (const key of entries) if (typeof output[key] !== "string" || !output[key].trim()) throw new Error(`missing ${key}`);
  return output;
}

for (const [catalog, label] of Object.entries(languageNames)) {
  const file = path.join(catalogRoot, `${catalog}.json`);
  const data = JSON.parse(fs.readFileSync(file, "utf8"));
  const pending = keys.filter((key) => data[key] === english[key]);
  if (!pending.length) { console.log(`${catalog}: nothing to do`); continue; }
  const output = await translate(catalog, label, pending);
  for (const key of pending) data[key] = output[key];
  fs.writeFileSync(file, JSON.stringify(data, null, 2) + "\n");
  console.log(`${catalog}: ${pending.length} translated`);
}
