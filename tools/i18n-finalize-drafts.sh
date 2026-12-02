#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 1
mkdir -p artifacts/i18n-final-run
# Force a fresh translation for the English value that changed after the main run.
node - <<'NODE'
const fs = require('fs');
const path = require('path');
for (const name of fs.readdirSync('locales/drafts')) {
  if (!name.endsWith('.json') || name.endsWith('.meta.json')) continue;
  const file = path.join('locales/drafts', name);
  const data = JSON.parse(fs.readFileSync(file, 'utf8'));
  if ('ui.notes-desk.team-desk' in data) {
    delete data['ui.notes-desk.team-desk'];
    fs.writeFileSync(file, JSON.stringify(data, null, 2) + '\n');
  }
}
NODE
locales=(ar bg cs da de el es et fi fr he hi hr hu id it ja ko lt lv ms nb nl pl pt ro ru sk sl sv tr uk zh-Hans)
group=()
for locale in "${locales[@]}"; do
  group+=("$locale")
  if [ "${#group[@]}" -ge 4 ]; then
    for item in "${group[@]}"; do
      timeout 2400 node scripts/i18n-draft.mjs --locale "$item" --batch 20 --model gemma4:latest --repair --strict-plurals > "artifacts/i18n-final-run/$item.log" 2>&1 &
    done
    wait
    group=()
  fi
done
if [ "${#group[@]}" -gt 0 ]; then
  for item in "${group[@]}"; do
    timeout 2400 node scripts/i18n-draft.mjs --locale "$item" --batch 20 --model gemma4:latest --repair --strict-plurals > "artifacts/i18n-final-run/$item.log" 2>&1 &
  done
  wait
fi
echo "final draft pass complete"
