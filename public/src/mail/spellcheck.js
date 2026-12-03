/*
 * Language-aware text preparation for the pre-send spell checker.
 *
 * The checker itself (nspell) lives in the worker. This module stays free of
 * DOM access so the same logic can run in the worker and in Node tests.
 */
import { franc } from "../../vendor/franc-min.mjs";

export const SPELLCHECK_MAX_ISSUES = 50;

const PRODUCT_WORDS = new Set([
  "alt8mail", "a8m", "lynxkeep", "webmail", "dovecot", "postfix", "rspamd", "clamav"
]);

// Short blocks are below franc's useful detection threshold. These function
// words keep the fallback on the right language without treating every short
// French phrase as English.
const ENGLISH_HINTS = new Set([
  "a", "an", "and", "are", "as", "at", "be", "but", "by", "can", "do", "for",
  "from", "have", "he", "her", "his", "i", "if", "in", "is", "it", "me", "my",
  "no", "not", "of", "on", "or", "our", "she", "so", "that", "the", "their",
  "there", "they", "this", "to", "us", "was", "we", "were", "will", "with",
  "you", "your"
]);
const FRENCH_HINTS = new Set([
  "au", "aux", "avec", "ce", "ces", "cette", "comme", "dans", "de", "des",
  "du", "elle", "en", "est", "et", "ils", "je", "la", "le", "les", "leur",
  "leurs", "mais", "merci", "mes", "moi", "mon", "ne", "nos", "notre", "nous",
  "on", "ou", "par", "pas", "plus", "pour", "que", "qui", "sa", "se", "ses",
  "son", "sont", "sur", "ta", "tes", "toi", "ton", "tu", "un", "une", "vos",
  "votre", "vous", "y"
]);

const URL_OR_ADDRESS = /https?:\/\/\S+|www\.\S+|[\w.+-]+@[\w.-]+\.[a-z]{2,}|\b[\w-]+\.(?:png|jpe?g|gif|pdf|docx?|xlsx?|pptx?|zip|txt)\b/gi;
const WORD_PATTERN = /[A-Za-z][A-Za-z'’-]*/g;
const FRENCH_ACCENTS = /[àâäçéèêëîïôöùûüÿœæ]/i;

function sentenceParts(paragraph) {
  if (typeof Intl !== "undefined" && Intl.Segmenter) {
    try {
      const segmenter = new Intl.Segmenter(undefined, { granularity: "sentence" });
      return Array.from(segmenter.segment(paragraph), (part) => part.segment.trim()).filter(Boolean);
    } catch {
      // Fall through to the conservative split below.
    }
  }
  return paragraph.split(/(?<=[.!?])\s+/).map((part) => part.trim()).filter(Boolean);
}

export function splitSpellcheckBlocks(text) {
  const normalized = String(text || "").replace(/\r\n?/g, "\n");
  const blocks = [];
  for (const rawParagraph of normalized.split(/\n{2,}/)) {
    const paragraph = rawParagraph.trim();
    if (!paragraph) continue;
    const sentences = sentenceParts(paragraph);
    if (sentences.length > 1) blocks.push(...sentences);
    else blocks.push(paragraph);
  }
  return blocks;
}

function hintCounts(text) {
  let english = 0;
  let french = 0;
  const words = String(text || "").toLowerCase().match(/[a-zàâäçéèêëîïôöùûüÿœæ]+/gi) || [];
  for (const word of words) {
    if (ENGLISH_HINTS.has(word)) english += 1;
    if (FRENCH_HINTS.has(word)) french += 1;
  }
  return { english, french };
}

export function detectSpellcheckLanguage(block) {
  const text = String(block || "").trim();
  if (!text) return "und";
  // franc assigns a top score to very short marketing-style subjects even when
  // they are English. Below this length, use the hint vocabulary instead.
  if (text.length >= 40) {
    const detected = franc(text, { minLength: 10 });
    if (detected && detected !== "und") return detected;
  }
  const hints = hintCounts(text);
  if (hints.french > hints.english) return "fra";
  if (hints.english > hints.french) return "eng";
  // A short accented phrase is almost certainly not English. Leave it
  // undetected so the caller skips it rather than flagging foreign words.
  if (FRENCH_ACCENTS.test(text)) return "und";
  return "und";
}

function wordsIn(block) {
  if (typeof Intl !== "undefined" && Intl.Segmenter) {
    try {
      const segmenter = new Intl.Segmenter("en", { granularity: "word" });
      return Array.from(segmenter.segment(block))
        .filter((part) => part.isWordLike)
        .map((part) => part.segment);
    } catch {
      // Fall through.
    }
  }
  return block.match(WORD_PATTERN) || [];
}

function cleanForWords(block) {
  return String(block || "").replace(URL_OR_ADDRESS, " ");
}

export function suggestionCase(source, suggestion) {
  if (!suggestion) return suggestion;
  if (source && source === source.toUpperCase()) return suggestion.toUpperCase();
  if (source && /^[A-Z]/.test(source)) return suggestion.charAt(0).toUpperCase() + suggestion.slice(1);
  return suggestion;
}

export function spellcheckSuggestions(spell, word, limit = 4) {
  const key = String(word || "").toLowerCase();
  if (!key) return [];
  const raw = spell.suggest(key) || [];
  const seen = new Set([key]);
  const suggestions = [];
  for (const suggestion of raw) {
    const value = String(suggestion || "").trim();
    const lower = value.toLowerCase();
    if (!value || seen.has(lower)) continue;
    seen.add(lower);
    suggestions.push(suggestionCase(word, value));
    if (suggestions.length >= limit) break;
  }
  return suggestions;
}

export function collectSpellcheckIssues(spell, text, { ignored = [] } = {}) {
  const ignoredWords = ignored instanceof Set ? ignored : new Set(ignored);
  const languages = new Set();
  const checked = new Set();
  const issues = new Map();

  for (const block of splitSpellcheckBlocks(text)) {
    const cleanBlock = cleanForWords(block);
    const language = detectSpellcheckLanguage(cleanBlock);
    if (language !== "und") languages.add(language);
    if (language !== "eng") continue;
    checked.add("eng");
    for (const raw of wordsIn(cleanBlock)) {
      const word = String(raw || "").replace(/^['’-]+|['’-]+$/g, "");
      if (word.length < 3 || /\d/.test(word)) continue;
      if (/^[A-Z]{2,6}$/.test(word)) continue;
      const key = word.toLowerCase();
      if (ignoredWords.has(key) || PRODUCT_WORDS.has(key)) continue;
      if (spell.correct(word) || spell.correct(key)) continue;
      let issue = issues.get(key);
      if (!issue) {
        issue = { word, count: 0, suggestions: [] };
        issues.set(key, issue);
      }
      issue.count += 1;
      if (issues.size >= SPELLCHECK_MAX_ISSUES) break;
    }
    if (issues.size >= SPELLCHECK_MAX_ISSUES) break;
  }

  return {
    issues: Array.from(issues.values()),
    languages: Array.from(languages),
    checked: Array.from(checked)
  };
}
