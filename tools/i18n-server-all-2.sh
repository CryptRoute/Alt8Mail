#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 1
mkdir -p artifacts/i18n-server-run
locales=(ar bg cs da de el es et fi fr he hi hr hu id it ja ko lt lv ms nb nl pl pt ro ru sk sl sv tr uk zh-Hans)
group=()
for locale in "${locales[@]}"; do
  group+=("$locale")
  if [ "${#group[@]}" -ge 2 ]; then
    for item in "${group[@]}"; do
      timeout 900 node tools/i18n-server-catalogs.mjs "$item" > "artifacts/i18n-server-run/$item.log" 2>&1 &
    done
    wait
    group=()
  fi
done
if [ "${#group[@]}" -gt 0 ]; then
  for item in "${group[@]}"; do
    timeout 900 node tools/i18n-server-catalogs.mjs "$item" > "artifacts/i18n-server-run/$item.log" 2>&1 &
  done
  wait
fi
echo "server catalog translation complete"
