#!/usr/bin/env node
/*
 * Fill new console phrase keys using Bing's web translator.
 *
 * This is the fallback when the public Google endpoint rate-limits or requires
 * a captcha. It uses the same reviewed/missing-key rules as
 * translate-console-missing.mjs and never overwrites an existing translation.
 *
 * Usage:
 *   node tools/translate-console-bing.mjs --all --only new-keys.json [--limit N]
 *   node tools/translate-console-bing.mjs --locale ar --only new-keys.json
 *
 * Set STRICT_TRANSLATION=1 to abort instead of writing the English source when
 * a single phrase cannot be translated. Bulk runs use this so a provider
 * outage cannot silently produce an English "translation".
 */
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const source = JSON.parse(fs.readFileSync(path.join(root, "public", "console-locales", "en.json"), "utf8"));
const catalogDir = path.join(root, "public", "console-locales");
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
const batchSize = Math.max(5, Math.min(100, Number(option("batch", "50")) || 50));
const delayMs = Math.max(0, Number(process.env.TRANSLATE_DELAY_MS || 180));
const includeEnglish = args.includes("--include-english");
const concurrency = Math.max(1, Math.min(8, Number(option("concurrency", "5")) || 5));
const phraseFilter = onlyFile
  ? new Set(JSON.parse(fs.readFileSync(path.resolve(root, onlyFile), "utf8")))
  : null;
const catalogs = all
  ? fs.readdirSync(catalogDir).filter((name) => name.endsWith(".json") && name !== "en.json").map((name) => name.slice(0, -5)).sort()
  : requested.filter((name) => name !== "en");

const BING_LOCALE = {
  ar: "ar", bg: "bg", cs: "cs", da: "da", de: "de", el: "el", es: "es", et: "et",
  fi: "fi", fr: "fr", he: "he", hi: "hi", hr: "hr", hu: "hu", id: "id", it: "it",
  ja: "ja", ko: "ko", lt: "lt", lv: "lv", ms: "ms", nb: "nb", nl: "nl", pl: "pl",
  pt: "pt", ro: "ro", ru: "ru", sk: "sk", sl: "sl", sv: "sv", tr: "tr", uk: "uk",
  "zh-Hans": "zh-Hans",
};
const USER_AGENT = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36";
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
  "accounts", "administrators", "users", "plan", "Saved", "mailboxes", "of", "healthy", "enrolled",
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
function chunks(list) {
  const output = [];
  let current = [];
  let chars = 0;
  for (const phrase of list) {
    if (current.length >= batchSize || chars + phrase.length > 800) {
      output.push(current);
      current = [];
      chars = 0;
    }
    current.push(phrase);
    chars += phrase.length + 1;
  }
  if (current.length) output.push(current);
  return output;
}

class BingSession {
  constructor() {
    this.cookie = "";
    this.ig = "";
    this.iid = "";
    this.key = "";
    this.token = "";
    this.queries = 0;
    this.refreshing = null;
  }
  async refresh() {
    const response = await fetch("https://www.bing.com/Translator", {
      headers: { "user-agent": USER_AGENT, "accept-language": "en-US,en;q=0.9" },
      signal: AbortSignal.timeout(30000),
    });
    if (!response.ok) throw new Error(`Bing translator page HTTP ${response.status}`);
    const html = await response.text();
    const setCookies = typeof response.headers.getSetCookie === "function" ? response.headers.getSetCookie() : [];
    if (setCookies.length) this.cookie = setCookies.map((value) => value.split(";")[0]).join("; ");
    const ig = html.match(/IG:"(.*?)"/);
    const iid = html.match(/data-iid="(.*?)"/);
    const params = html.match(/var params_AbusePreventionHelper = (.*?);/);
    if (!ig || !iid || !params) throw new Error("Bing translator tokens were not found");
    const parsed = JSON.parse(params[1]);
    this.ig = ig[1];
    this.iid = iid[1];
    this.key = String(parsed[0]);
    this.token = String(parsed[1]);
    this.queries = 0;
  }
  async ensureFresh() {
    if (this.ig && this.queries < 80) return;
    if (!this.refreshing) {
      this.refreshing = this.refresh().finally(() => { this.refreshing = null; });
    }
    await this.refreshing;
  }
  async translateText(text, target) {
    await this.ensureFresh();
    const url = `https://www.bing.com/ttranslatev3?isVertical=1&&IG=${encodeURIComponent(this.ig)}&IID=${encodeURIComponent(this.iid)}`;
    const body = new URLSearchParams({
      text, fromLang: "en", to: target,
      tryFetchingGenderDebiasedTranslations: "true", key: this.key, token: this.token,
    });
    const response = await fetch(url, {
      method: "POST",
      headers: {
        "user-agent": USER_AGENT,
        "content-type": "application/x-www-form-urlencoded",
        "accept-language": "en-US,en;q=0.9",
        referer: "https://www.bing.com/Translator",
        ...(this.cookie ? { cookie: this.cookie } : {}),
      },
      body,
      signal: AbortSignal.timeout(40000),
    });
    this.queries += 1;
    if (!response.ok) throw new Error(`Bing translate HTTP ${response.status}`);
    const raw = await response.text();
    let payload;
    try { payload = JSON.parse(raw); } catch { throw new Error("Bing returned a non-JSON response"); }
    const value = payload?.[0]?.translations?.[0]?.text;
    if (typeof value !== "string") throw new Error("Bing response did not contain a translation");
    return value;
  }
}

const session = new BingSession();
const strictTranslation = process.env.STRICT_TRANSLATION === "1";
async function translateBatch(target, batch) {
  const protectedBatch = batch.map((phrase) => protect(phrase).protectedText);
  const text = protectedBatch.join("\n");
  let lines;
  try {
    lines = (await session.translateText(text, target)).split("\n");
  } catch (error) {
    if (batch.length <= 1) {
      if (strictTranslation) throw error;
      return [batch[0]];
    }
    const middle = Math.ceil(batch.length / 2);
    return [...await translateBatch(target, batch.slice(0, middle)), ...await translateBatch(target, batch.slice(middle))];
  }
  if (lines.length !== batch.length) {
    if (batch.length <= 1) {
      if (strictTranslation) throw new Error(`Bing batch shape mismatch for a single phrase`);
      return [batch[0]];
    }
    const middle = Math.ceil(batch.length / 2);
    return [...await translateBatch(target, batch.slice(0, middle)), ...await translateBatch(target, batch.slice(middle))];
  }
  return lines.map((value, index) => restore(value, protect(batch[index]).values));
}

const phrases = Object.keys(source).filter((phrase) => !phraseFilter || phraseFilter.has(phrase));
for (const catalog of catalogs) {
  const target = BING_LOCALE[catalog];
  if (!target) {
    console.error(`skip ${catalog}: no Bing locale mapping`);
    continue;
  }
  const targetFile = path.join(catalogDir, `${catalog}.json`);
  let values = {};
  try { values = JSON.parse(fs.readFileSync(targetFile, "utf8")); } catch { values = {}; }
  const missing = phrases.filter((phrase) => {
    const current = values[phrase];
    if (typeof current !== "string" || !current.trim()) return true;
    return includeEnglish && normalize(current) === normalize(source[phrase]);
  });
  const todo = limit ? missing.slice(0, limit) : missing;
  if (!todo.length) {
    console.log(`${catalog}: nothing to translate`);
    continue;
  }
  const englishOnly = todo.filter((phrase) => keepEnglish(phrase));
  englishOnly.forEach((phrase) => { values[phrase] = source[phrase]; });
  const translate = todo.filter((phrase) => !keepEnglish(phrase));
  let done = englishOnly.length;
  const batches = chunks(translate);
  let nextBatch = 0;
  let completedBatches = 0;
  const save = () => fs.writeFileSync(targetFile, JSON.stringify(values, null, 2) + "\n");
  const worker = async () => {
    while (true) {
      const index = nextBatch++;
      if (index >= batches.length) return;
      const batch = batches[index];
      const translated = await translateBatch(target, batch);
      batch.forEach((phrase, position) => { values[phrase] = translated[position] || source[phrase]; });
      done += batch.length;
      completedBatches += 1;
      if (completedBatches % 5 === 0) save();
      process.stdout.write(`\r${catalog}: ${done}/${todo.length}`);
      await new Promise((resolve) => setTimeout(resolve, delayMs));
    }
  };
  await Promise.all(Array.from({ length: Math.min(concurrency, batches.length) }, worker));
  save();
  console.log(`\n${catalog}: translated ${translate.length}, kept ${englishOnly.length} technical`);
}
