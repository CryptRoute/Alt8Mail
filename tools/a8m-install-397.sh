#!/bin/bash
set -Eeuo pipefail
TOKEN="$(cat /etc/a8m/license.token)"
DEP="$(cat /etc/a8m/deployment.id)"
META="$(python3 - "$TOKEN" "$DEP" <<'PY'
import json, sys, urllib.request
token, dep = sys.argv[1], sys.argv[2]
body = json.dumps({"licenseToken": token, "deploymentId": dep}).encode()
req = urllib.request.Request(
    "https://licensing.a8m.altgence.net/api/v1/enterprise/install",
    data=body, method="POST",
    headers={"Content-Type": "application/json", "User-Agent": "a8m-update"},
)
with urllib.request.urlopen(req, timeout=60) as response:
    payload = json.load(response)
bundle = payload["bundle"]
print(bundle["url"])
print(bundle["sha256"])
print(bundle["version"])
PY
)"
URL="$(printf '%s\n' "$META" | sed -n '1p')"
SHA="$(printf '%s\n' "$META" | sed -n '2p')"
VER="$(printf '%s\n' "$META" | sed -n '3p')"
curl -fsSL --max-time 600 "$URL" -o /tmp/a8m-enterprise.tar.gz
printf '%s  /tmp/a8m-enterprise.tar.gz\n' "$SHA" | sha256sum -c -
rm -rf /tmp/a8m-enterprise-extract
mkdir -p /tmp/a8m-enterprise-extract
tar -xzf /tmp/a8m-enterprise.tar.gz -C /tmp/a8m-enterprise-extract
ROOT="/tmp/a8m-enterprise-extract/alt8mail-enterprise-${VER}-linux-amd64"
test -x "$ROOT/bin/a8m-server"
NEW="/opt/a8m/releases/${VER}-enterprise-$(date -u +%Y%m%d%H%M%S)"
mkdir -p "$NEW"
cp -a /opt/a8m/current/. "$NEW/"
cp -a "$ROOT/." "$NEW/"
chmod 0755 "$NEW"/bin/*
printf '{\n  "version": "%s",\n  "installedAt": "%s",\n  "kind": "enterprise"\n}\n' "$VER" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$NEW/enterprise.json"
ln -sfn "$NEW" /opt/a8m/.current-enterprise
mv -Tf /opt/a8m/.current-enterprise /opt/a8m/current
ln -sfn /opt/a8m/current/bin/alt8mail-control /opt/alt8mail/bin/alt8mail-control
systemctl restart a8m-server a8m-admin alt8mail-control
sleep 2
systemctl is-active a8m-server a8m-admin alt8mail-control
cat /opt/a8m/current/VERSION
rm -f /tmp/a8m-enterprise.tar.gz
rm -rf /tmp/a8m-enterprise-extract
