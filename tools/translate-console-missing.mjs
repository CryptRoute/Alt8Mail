#!/usr/bin/env node
/*
 * Translate only new console phrases into the runtime catalogs.
 *
 * The admin/control runtime translates rendered English text by exact phrase,
 * so this tool preserves reviewed existing values and fills only phrases that
 * are genuinely new (or still English) for the selected locales.
 *
 * Usage:
 *   node tools/translate-console-missing.mjs [--only new-keys.json] [--locale ar ...]
 *   node tools/translate-console-missing.mjs --all [--only new-keys.json]
 *
 * The optional --only file is a JSON array of English phrases. Without it the
 * tool uses every key in public/console-locales/en.json. Values already
 * translated are never overwritten. Technical tokens (time zones, URLs, codes)
 * stay in English rather than being mistranslated.
 */
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const sourceFile = path.join(root, "public", "console-locales", "en.json");
const catalogDir = path.join(root, "public", "console-locales");
const source = JSON.parse(fs.readFileSync(sourceFile, "utf8"));

const args = process.argv.slice(2);
const option = (name, fallback) => {
  const index = args.indexOf(`--${name}`);
  return index >= 0 && args[index + 1] ? args[index + 1] : fallback;
};
const onlyFile = option("only", "");
const requested = [];
for (let index = 0; index < args.length; index += 1) {
  if (args[index] === "--locale" && args[index + 1]) requested.push(args[index + 1]);
}
const all = args.includes("--all");
const limit = Number(option("limit", "0")) || 0;
const batchSize = Math.max(10, Math.min(150, Number(option("batch", "100")) || 100));
const delayMs = Math.max(0, Number(process.env.TRANSLATE_DELAY_MS || 150));
const includeEnglish = args.includes("--include-english");

const GOOGLE_LOCALE = {
  ar: "ar", bg: "bg", cs: "cs", da: "da", de: "de", el: "el", es: "es", et: "et",
  fi: "fi", fr: "fr", he: "he", hi: "hi", hr: "hr", hu: "hu", id: "id", it: "it",
  ja: "ja", ko: "ko", lt: "lt", lv: "lv", ms: "ms", nb: "no", nl: "nl", pl: "pl",
  pt: "pt", ro: "ro", ru: "ru", sk: "sk", sl: "sl", sv: "sv", tr: "tr", uk: "uk",
  "zh-Hans": "zh-CN",
};
const catalogs = all
  ? fs.readdirSync(catalogDir).filter((name) => name.endsWith(".json") && name !== "en.json").map((name) => name.slice(0, -5)).sort()
  : requested.filter((name) => name !== "en");
if (!catalogs.length) {
  console.error("usage: node tools/translate-console-missing.mjs --all [--only new-keys.json] [--limit N]");
  process.exit(2);
}
const phraseFilter = onlyFile
  ? new Set(JSON.parse(fs.readFileSync(path.resolve(root, onlyFile), "utf8")))
  : null;

const placeholderPattern = /\{[A-Za-z0-9_]+\}|%(?:\d+\$)?[-+#0 ]*\d*(?:\.\d+)?[vTtbcdoOqxXUeEfFgGspw]/g;
// "Lens" is the Alt8Mail product name, not a camera lens. Keep it out of the
// machine translator so every locale ships the brand verbatim.
const brandPattern = /\bAlt8Mail Lens\b|\bLens\b/g;
function protect(text) {
  const values = [];
  let protectedText = String(text).replace(placeholderPattern, (match) => {
    values.push(match);
    return `XPHX${values.length - 1}X`;
  });
  protectedText = protectedText.replace(brandPattern, (match) => {
    values.push(match);
    return `XPHX${values.length - 1}X`;
  });
  return { protectedText, values };
}
function restore(text, values) {
  return String(text).replace(/XPHX(\d+)X/g, (_match, index) => values[Number(index)] ?? "");
}
function normalize(value) {
  return String(value || "").replace(/’/g, "'").replace(/\s+/g, " ").trim();
}
const KEEP_ENGLISH = new Set([
  "Alt8Mail", "Postfix", "Dovecot", "Rspamd", "ClamAV", "Redis", "PostgreSQL",
  "DKIM", "SPF", "DMARC", "ARC", "SMTP", "TLS", "STARTTLS", "IMAP", "POP3",
  "OAuth", "SAML", "SSO", "MTA", "DNS", "API", "JSON", "CSV", "PDF", "MIME",
  "HTML", "URL", "IP", "ID", "SMTP AUTH", "SMTP AUTH ·", "SMTP AUTH as",
  "Microsoft", "Microsoft 365", "Office 365", "Exchange", "Google", "Contoso",
  "Fabrikam", "Linux", "Windows", "macOS", "Chrome", "Firefox", "Safari",
  "Edge", "nginx", "Docker", "Ubuntu", "Debian", "Cloudflare", "Office",
]);

const FORCE_TRANSLATE = new Set([
  "Auto-accept", "Auto-detect", "Organization-managed",
  "Direction:", "Preset:", "Retention:", "Status:", "Time:", "To:",
  // Lowercase UI labels and count units. Without these the single-token
  // identifier guard would keep them in English even though they render as
  // visible labels ("rules", "reports", "connectors", "warning").
  "save", "cancel", "close", "delete", "remove", "edit", "add", "create", "refresh",
  "retry", "apply", "install", "connect", "configure", "details", "search", "filter",
  "status", "enabled", "disabled", "active", "pending", "failed", "success", "error",
  "warning", "all", "none", "yes", "no", "back", "next", "previous", "done", "copy",
  "export", "import", "upload", "download", "preview", "open", "send", "reply",
  "forward", "archive", "trash", "spam", "inbox", "today", "yesterday", "tomorrow",
  "loading", "working", "overview", "settings", "account", "security",
  "connector", "connectors", "total", "reports", "runs", "rules", "invalid", "unsupported",
  "group", "groups", "member", "members", "resource", "resources", "computed",
  "Redirecting...", "Unavailable", "Granted", "Expires", "Location",
]);

function keepEnglish(phrase) {
  const text = phrase.trim();
  if (!text || !/[A-Za-z]{2,}/.test(text)) return true;
  if (KEEP_ENGLISH.has(text)) return true;
  if (FORCE_TRANSLATE.has(text)) return false;
  if (/^(?:https?:\/\/|www\.|\/|@)/i.test(text)) return true;
  if (/^(?:Africa|America|Antarctica|Asia|Atlantic|Australia|Europe|Indian|Pacific)\/[A-Za-z_]+/.test(text)) return true;
  // A single capitalized word is a UI label (Status, Resources, Connectors),
  // not a technical token. Lowercase identifiers, acronyms and mixed tokens
  // (SMTP, TLSv1.3, Alt8Mail) stay in English.
  if (/^[A-Za-z0-9_./:+-]+$/.test(text)) {
    if (!/[A-Z]/.test(text)) return true;
    if (/[A-Z]{2,}/.test(text) || /[0-9_./:+-]/.test(text)) return true;
    return false;
  }
  if (/^(?:GET|POST|PUT|PATCH|DELETE)$/.test(text)) return true;
  return false;
}

async function requestBatch(targetLocale, batch) {
  const protectedBatch = batch.map((text) => protect(text).protectedText);
  const body = new URLSearchParams({
    client: "gtx", sl: "en", tl: targetLocale, dt: "t", q: protectedBatch.join("\n"),
  });
  for (let attempt = 0; attempt < 6; attempt += 1) {
    let response;
    try {
      response = await fetch("https://translate.google.com/translate_a/single", {
        method: "POST",
        headers: { "content-type": "application/x-www-form-urlencoded" },
        body,
        signal: AbortSignal.timeout(90000),
      });
    } catch (error) {
      if (attempt === 5) throw error;
      await new Promise((resolve) => setTimeout(resolve, 2500 * (attempt + 1)));
      continue;
    }
    if (response.status === 429 || response.status >= 500) {
      await new Promise((resolve) => setTimeout(resolve, 8000 * (attempt + 1)));
      continue;
    }
    if (!response.ok) throw new Error(`Google Translate HTTP ${response.status}`);
    const payload = await response.json();
    const joined = Array.isArray(payload?.[0]) ? payload[0].map((part) => part[0] || "").join("") : "";
    const lines = joined.split("\n");
    if (lines.length !== batch.length) throw new Error(`batch shape mismatch (${lines.length}/${batch.length})`);
    return lines.map((value, index) => restore(value, protect(batch[index]).values));
  }
  throw new Error("Google Translate retries exhausted");
}

async function translateBatchSafe(locale, batch) {
  try {
    return await requestBatch(locale, batch);
  } catch (error) {
    if (batch.length <= 1) return [batch[0]];
    const middle = Math.ceil(batch.length / 2);
    const first = await translateBatchSafe(locale, batch.slice(0, middle));
    const second = await translateBatchSafe(locale, batch.slice(middle));
    return first.concat(second);
  }
}

function chunks(list) {
  const output = [];
  let current = [];
  let chars = 0;
  for (const phrase of list) {
    if (current.length >= batchSize || chars + phrase.length > 5500) {
      output.push(current);
      current = [];
      chars = 0;
    }
    current.push(phrase);
    chars += phrase.length + 8;
  }
  if (current.length) output.push(current);
  return output;
}

const allPhrases = Object.keys(source).filter((phrase) => !phraseFilter || phraseFilter.has(phrase));
for (const catalog of catalogs) {
  const targetLocale = GOOGLE_LOCALE[catalog];
  if (!targetLocale) {
    console.error(`skip ${catalog}: no Google locale mapping`);
    continue;
  }
  const targetFile = path.join(catalogDir, `${catalog}.json`);
  let target = {};
  try { target = JSON.parse(fs.readFileSync(targetFile, "utf8")); } catch { target = {}; }
  const missing = allPhrases.filter((phrase) => {
    const current = target[phrase];
    if (typeof current !== "string" || !current.trim()) return true;
    return includeEnglish && normalize(current) === normalize(source[phrase]);
  });
  const todo = limit ? missing.slice(0, limit) : missing;
  if (!todo.length) {
    console.log(`${catalog}: nothing to translate`);
    continue;
  }
  const englishOnly = todo.filter((phrase) => keepEnglish(phrase));
  englishOnly.forEach((phrase) => { target[phrase] = source[phrase]; });
  const translate = todo.filter((phrase) => !keepEnglish(phrase));
  let done = englishOnly.length;
  for (const batch of chunks(translate)) {
    const values = await translateBatchSafe(targetLocale, batch);
    batch.forEach((phrase, index) => { target[phrase] = values[index] || source[phrase]; });
    done += batch.length;
    fs.writeFileSync(targetFile, JSON.stringify(target, null, 2) + "\n");
    process.stdout.write(`\r${catalog}: ${done}/${todo.length}`);
    await new Promise((resolve) => setTimeout(resolve, delayMs));
  }
  fs.writeFileSync(targetFile, JSON.stringify(target, null, 2) + "\n");
  console.log(`\n${catalog}: translated ${translate.length}, kept ${englishOnly.length} technical`);
}
