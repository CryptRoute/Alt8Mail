#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 1
mkdir -p artifacts/i18n-draft-run
locales=(ar bg cs da de el es et fi fr he hi hr hu id it ja ko lt lv ms nb nl pl pt ro ru sk sl sv tr uk zh-Hans)
group=()
index=0
for locale in "${locales[@]}"; do
  group+=("$locale")
  if [ "${#group[@]}" -ge 4 ]; then
    for item in "${group[@]}"; do
      node scripts/i18n-draft.mjs --locale "$item" --batch 40 --model gemma4:latest --repair --strict-plurals > "artifacts/i18n-draft-run/$item.log" 2>&1 &
    done
    wait
    group=()
  fi
  index=$((index + 1))
  printf '%s/%s %s done\n' "$index" "${#locales[@]}" "$locale"
done
if [ "${#group[@]}" -gt 0 ]; then
  for item in "${group[@]}"; do
    node scripts/i18n-draft.mjs --locale "$item" --batch 40 --model gemma4:latest --repair --strict-plurals > "artifacts/i18n-draft-run/$item.log" 2>&1 &
  done
  wait
fi
echo "translation run complete"
