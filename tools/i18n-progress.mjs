#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const en = JSON.parse(fs.readFileSync(path.join(root, "locales", "en.json"), "utf8"));
const total = Object.keys(en).length;
let incomplete = 0;
for (const name of fs.readdirSync(path.join(root, "locales", "drafts")).filter((name) => name.endsWith(".json") && !name.endsWith(".meta.json")).sort()) {
  const catalog = name.slice(0, -5);
  let draft = {};
  try { draft = JSON.parse(fs.readFileSync(path.join(root, "locales", "drafts", name), "utf8")); } catch {}
  const missing = Object.keys(en).filter((key) => !(key in draft)).length;
  if (missing) incomplete += 1;
  console.log(`${catalog}\t${Object.keys(draft).length}/${total}\tmissing ${missing}`);
}
console.log(`incomplete locales: ${incomplete}`);
