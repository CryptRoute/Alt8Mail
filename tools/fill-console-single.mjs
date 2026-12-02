import fs from "node:fs";
import path from "node:path";
const root = path.resolve(import.meta.dirname, "..");
const dir = path.join(root, "public", "console-locales");
const en = JSON.parse(fs.readFileSync(path.join(dir, "en.json"), "utf8"));
const map = { ar:"ar", bg:"bg", cs:"cs", da:"da", de:"de", el:"el", et:"et", fi:"fi", fr:"fr", he:"he", hr:"hr", hu:"hu", id:"id", it:"it", ja:"ja", ko:"ko", lt:"lt", lv:"lv", ms:"ms", nb:"no", nl:"nl", pl:"pl", pt:"pt", ro:"ro", ru:"ru", sk:"sk", sl:"sl", sv:"sv", tr:"tr", uk:"uk", "zh-Hans":"zh-CN" };
const protect = (text) => String(text).replace(/\{[A-Za-z0-9_]+\}/g, (m, i) => `XPHX${i}X`);
for (const catalog of Object.keys(map)) {
  const file = path.join(dir, `${catalog}.json`);
  if (!fs.existsSync(file)) continue;
  const target = JSON.parse(fs.readFileSync(file, "utf8"));
  const missing = Object.keys(en).filter((key) => !(key in target));
  if (!missing.length) { console.log(`${catalog}: complete`); continue; }
  if (missing.length > 60) { console.log(`${catalog}: ${missing.length} missing, skipped`); continue; }
  for (const key of missing) {
    const q = en[key].replace(/\{([A-Za-z0-9_]+)\}/g, (_m, name) => `XPHX${name}X`);
    const url = `https://translate.google.com/translate_a/t?${new URLSearchParams({ client: "gtx", sl: "en", tl: map[catalog], q }).toString()}`;
    let translated = en[key];
    for (let attempt = 0; attempt < 4; attempt += 1) {
      try {
        const response = await fetch(url, { signal: AbortSignal.timeout(30000) });
        if (response.status === 429) { await new Promise((r) => setTimeout(r, 5000 * (attempt + 1))); continue; }
        const payload = await response.json();
        if (Array.isArray(payload) && typeof payload[0] === "string") translated = payload[0];
        break;
      } catch { await new Promise((r) => setTimeout(r, 3000)); }
    }
    target[key] = translated.replace(/XPHX([A-Za-z0-9_]+)X/g, (_m, name) => `{${name}}`);
    await new Promise((r) => setTimeout(r, 250));
  }
  fs.writeFileSync(file, JSON.stringify(target, null, 2) + "\n");
  console.log(`${catalog}: filled ${missing.length}`);
}
