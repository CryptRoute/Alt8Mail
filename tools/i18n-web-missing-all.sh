#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 1
mkdir -p artifacts/i18n-missing-run
locales=(cs de el es et fi hr hu ja ko lt lv ms nb nl pl ro ru sk sl sv uk zh-Hans)
group=()
for locale in "${locales[@]}"; do
  group+=("$locale")
  if [ "${#group[@]}" -ge 4 ]; then
    for item in "${group[@]}"; do
      timeout 1200 node tools/i18n-web-missing-repair.mjs "$item" > "artifacts/i18n-missing-run/$item.log" 2>&1 &
    done
    wait
    group=()
  fi
done
if [ "${#group[@]}" -gt 0 ]; then
  for item in "${group[@]}"; do
    timeout 1200 node tools/i18n-web-missing-repair.mjs "$item" > "artifacts/i18n-missing-run/$item.log" 2>&1 &
  done
  wait
fi
echo "web missing-string repair complete"
