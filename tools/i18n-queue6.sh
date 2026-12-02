#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 1
mkdir -p artifacts/i18n-queue
locales=(ar bg cs da de el es et fi fr he hi hr hu id it ja ko lt lv ms nb nl pl pt ro ru sk sl sv tr uk zh-Hans)
pass="${1:-6}"
printf '%s\n' "${locales[@]}" | xargs -P 6 -I{} bash -c '
  locale="$1"
  pass="$2"
  timeout 2400 node scripts/i18n-draft.mjs --locale "$locale" --batch 40 --model gemma4:latest --repair --strict-plurals > "artifacts/i18n-queue/${locale}-pass${pass}.log" 2>&1
  code=$?
  printf "%s pass%s exit:%s\n" "$locale" "$pass" "$code" >> artifacts/i18n-queue/status.log
' _ {} "$pass"
echo "queue6 pass $pass complete"
