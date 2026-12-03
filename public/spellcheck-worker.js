/*
 * Pre-send spell checker worker.
 *
 * Typo.js suggested corrections by scanning the whole dictionary on the main
 * thread. A message with fifty non-English words blocked the UI for minutes.
 * nspell keeps the same Hunspell dictionary but is fast, and this worker keeps
 * even a pathological message away from the composer thread.
 */
import nspell from "./vendor/nspell.mjs";
import { collectSpellcheckIssues, spellcheckSuggestions } from "./src/mail/spellcheck.js";

const SUGGESTION_BUDGET_MS = 6000;
let spellPromise = null;
const canceled = new Set();
const suggestionCache = new Map();

async function loadSpell() {
  if (spellPromise) return spellPromise;
  spellPromise = (async () => {
    const [aff, dic] = await Promise.all([
      fetch("/vendor/en_US.aff", { credentials: "same-origin", cache: "force-cache" }).then((response) => {
        if (!response.ok) throw new Error("dictionary-unavailable");
        return response.text();
      }),
      fetch("/vendor/en_US.dic", { credentials: "same-origin", cache: "force-cache" }).then((response) => {
        if (!response.ok) throw new Error("dictionary-unavailable");
        return response.text();
      })
    ]);
    return nspell({ aff, dic });
  })();
  try {
    return await spellPromise;
  } catch (error) {
    spellPromise = null;
    throw error;
  }
}

function post(message) {
  self.postMessage(message);
}

function isCanceled(id) {
  return canceled.has(id);
}

async function check(id, data) {
  try {
    const spell = await loadSpell();
    if (isCanceled(id)) return;
    const result = collectSpellcheckIssues(spell, data.text, { ignored: data.ignored || [] });
    if (isCanceled(id)) return;
    post({ type: "issues", id, ...result });
  } catch {
    post({ type: "error", id, code: "dictionary" });
  }
}

async function suggest(id, data) {
  const words = Array.isArray(data.words) ? data.words : [];
  try {
    const spell = await loadSpell();
    const deadline = Date.now() + SUGGESTION_BUDGET_MS;
    for (const word of words) {
      if (isCanceled(id)) return;
      if (Date.now() > deadline) {
        post({ type: "done", id, timedOut: true });
        return;
      }
      const key = String(word || "").toLowerCase();
      let suggestions = suggestionCache.get(key);
      if (!suggestions) {
        suggestions = spellcheckSuggestions(spell, word);
        suggestionCache.set(key, suggestions);
      }
      post({ type: "suggestions", id, word, suggestions });
      // Let a cancel message overtake the loop between two dictionary scans.
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    if (!isCanceled(id)) post({ type: "done", id });
  } catch {
    post({ type: "error", id, code: "dictionary" });
  }
}

self.onmessage = (event) => {
  const data = event.data || {};
  if (data.type === "cancel" && data.id) {
    canceled.add(data.id);
    return;
  }
  if (data.type === "check" && data.id) {
    check(data.id, data);
    return;
  }
  if (data.type === "suggest" && data.id) {
    suggest(data.id, data);
  }
};
