import assert from "node:assert/strict";
import test from "node:test";
import {
  collectSpellcheckIssues,
  detectSpellcheckLanguage,
  splitSpellcheckBlocks,
  spellcheckSuggestions,
  suggestionCase
} from "../public/src/mail/spellcheck.js";

const ENGLISH = `I am reaching out to introduce our company and explore whether there may be a fit for a potential partnership with your organization. We understand that your team is focused on delivering strong results while managing competing priorities, and we believe our solutions can help support those efforts.`;
const FRENCH = `Je vous contacte afin de vous présenter notre entreprise et d'explorer la possibilité d'un partenariat avec votre organisation. Nous comprenons que votre équipe s'attache à obtenir des résultats solides tout en gérant des priorités concurrentes, et nous sommes convaincus que nos solutions peuvent soutenir ces efforts.`;

const knownWords = new Set(
  `i am reaching out to introduce our company and explore whether there may be a fit for a potential partnership with your organization we understand that your team is focused on delivering strong results while managing competing priorities and we believe our solutions can help support those efforts please the attachment before open or email about`.split(/\s+/)
);
const spell = {
  correct: (word) => knownWords.has(String(word).toLowerCase()),
  suggest: (word) => ({ recieve: ["receive", "relieve"], tomorow: ["tomorrow"] }[word] || [])
};

test("detects full English and French blocks", () => {
  assert.equal(detectSpellcheckLanguage(ENGLISH), "eng");
  assert.equal(detectSpellcheckLanguage(FRENCH), "fra");
});

test("does not mislabel a short English subject as a foreign language", () => {
  assert.equal(detectSpellcheckLanguage("Testing language aware spell check"), "und");
});

test("splits multi-sentence paragraphs for per-language checking", () => {
  const blocks = splitSpellcheckBlocks(`First sentence. Second sentence.\n\nThird paragraph.`);
  assert.deepEqual(blocks, ["First sentence.", "Second sentence.", "Third paragraph."]);
});

test("French paragraphs are skipped instead of being suggested as English typos", () => {
  const result = collectSpellcheckIssues(spell, `${ENGLISH}\n\n${FRENCH}\n\nPlease recieve the attachment before tomorow.`);
  assert.deepEqual(result.languages.sort(), ["eng", "fra"]);
  assert.deepEqual(result.checked, ["eng"]);
  assert.deepEqual(result.issues.map((issue) => issue.word), ["recieve", "tomorow"]);
  assert.ok(!result.issues.some((issue) => issue.word === "équipe" || issue.word === "résultats"));
});

test("URLs, email addresses and file names do not become spelling issues", () => {
  const result = collectSpellcheckIssues(spell, "Please open https://example.test/recieve or email person@example.test about attachment.pdf before tomorow.");
  assert.deepEqual(result.issues.map((issue) => issue.word), ["tomorow"]);
});

test("suggestions are case-preserved, deduplicated and limited", () => {
  const suggestions = spellcheckSuggestions({ suggest: () => ["receive", "Receive", "receive", "relieve"] }, "Recieve");
  assert.deepEqual(suggestions, ["Receive", "Relieve"]);
  assert.equal(suggestionCase("RECIEVE", "receive"), "RECEIVE");
});
