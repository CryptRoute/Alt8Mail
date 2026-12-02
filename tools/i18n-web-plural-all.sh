#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 1
mkdir -p artifacts/i18n-plural-run
locales=(ar cs de el es et fi he hr hu ja ko lt lv ms nb nl pl ro ru sk sl sv tr uk zh-Hans)
group=()
for locale in "${locales[@]}"; do
  group+=("$locale")
  if [ "${#group[@]}" -ge 4 ]; then
    for item in "${group[@]}"; do
      timeout 1800 node tools/i18n-web-plural-repair.mjs "$item" > "artifacts/i18n-plural-run/$item.log" 2>&1 &
    done
    wait
    group=()
  fi
done
if [ "${#group[@]}" -gt 0 ]; then
  for item in "${group[@]}"; do
    timeout 1800 node tools/i18n-web-plural-repair.mjs "$item" > "artifacts/i18n-plural-run/$item.log" 2>&1 &
  done
  wait
fi
echo "web plural repair complete"
