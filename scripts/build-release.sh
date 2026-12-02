#!/usr/bin/env bash
# Build a self-contained Alt8Mail release tarball.
#
# Usage: scripts/build-release.sh [version] [output-directory]
#
# The release contains Linux binaries, static assets, migrations and the
# installer/deployment templates. It does not contain secrets or runtime data.
set -Eeuo pipefail

# systemd-run transient units (used by the control-plane updater) do not inherit
# a login environment. Give Go stable writable paths even when HOME/GOPATH are
# absent.
if [[ -z "${HOME:-}" ]]; then
  HOME="$(getent passwd "$(id -u)" 2>/dev/null | cut -d: -f6)"
  HOME="${HOME:-/root}"
  export HOME
fi
export PATH="/usr/local/go/bin:/usr/local/bin:${PATH:-/usr/sbin:/usr/bin:/sbin:/bin}"
if [[ -z "${GOPATH:-}" ]]; then export GOPATH="$HOME/go"; fi
if [[ -z "${GOMODCACHE:-}" ]]; then export GOMODCACHE="$GOPATH/pkg/mod"; fi
if [[ -z "${GOCACHE:-}" ]]; then export GOCACHE="$HOME/.cache/go-build"; fi
# A release build runs on the mail host itself. Keep compiler parallelism at one
# package at a time so a 2 GB host does not get OOM-killed by seven binaries.
if [[ -z "${GOMAXPROCS:-}" ]]; then export GOMAXPROCS=1; fi
if [[ " ${GOFLAGS:-} " != *" -p=1 "* ]]; then export GOFLAGS="${GOFLAGS:-} -p=1"; fi
if [[ " ${GOFLAGS:-} " != *" -buildvcs=false "* ]]; then export GOFLAGS="${GOFLAGS} -buildvcs=false"; fi
trap 'status=$?; printf "build failed at line %s: %s (exit %s)\n" "$LINENO" "$BASH_COMMAND" "$status" >&2; exit "$status"' ERR

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${1:-$(tr -d '[:space:]' < "$ROOT/VERSION")}"
OUT_DIR="${2:-$ROOT/dist}"
mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd)"
free_kb="$(df -Pk "$OUT_DIR" 2>/dev/null | awk 'NR==2 {print $4}')"
if [[ -n "$free_kb" ]] && (( free_kb < ${A8M_BUILD_MIN_FREE_MB:-1024} * 1024 )); then
  echo "not enough free disk for a release build: ${free_kb} KB available" >&2
  exit 1
fi
GOOS_TARGET="${GOOS_TARGET:-linux}"
GOARCH_TARGET="${GOARCH_TARGET:-amd64}"
NAME="alt8mail-$VERSION"
STAGE="$OUT_DIR/$NAME"

# Vendor defaults for the community installer. Public trust anchors and the
# portal URL are not secrets; a production build overrides them with the
# release environment. The private signing keys never enter this repository.
: "${A8M_LICENSE_PORTAL_URL:=https://licensing.a8m.altgence.net}"
: "${A8M_LICENSE_PUBLIC_KEY:=5qrP8kj3F2zXCE7ptW4CmnJmSxF9evoDeZN3pKR0AY8}"
: "${A8M_LICENSE_PUBLIC_KEY_ID:=2026-11}"
: "${A8M_ENTERPRISE_RELEASE_PUBLIC_KEY:=MZO5ExWWH_pooM06zfWOfbAIHCCjdchtTugmW7rYqII}"

# The license trust anchor is compiled into every binary that verifies a
# license. The public key is safe to distribute; the private key must stay in
# KMS/HSM or an offline signer. A build without this value still produces a
# working community edition, but paid licenses cannot be activated.
LICENSE_LDFLAGS=""
if [[ -n "${A8M_LICENSE_PUBLIC_KEY:-}" ]]; then
  LICENSE_LDFLAGS="-X github.com/CryptRoute/Alt8Mail/backend/internal/licensing.BuiltinPublicKey=${A8M_LICENSE_PUBLIC_KEY}"
  if [[ -n "${A8M_LICENSE_PUBLIC_KEY_ID:-}" ]]; then
    LICENSE_LDFLAGS="$LICENSE_LDFLAGS -X github.com/CryptRoute/Alt8Mail/backend/internal/licensing.BuiltinPublicKeyID=${A8M_LICENSE_PUBLIC_KEY_ID}"
  fi
fi
if [[ -n "${A8M_LICENSE_PUBLIC_KEYS:-}" ]]; then
  LICENSE_LDFLAGS="$LICENSE_LDFLAGS -X github.com/CryptRoute/Alt8Mail/backend/internal/licensing.BuiltinPublicKeys=${A8M_LICENSE_PUBLIC_KEYS}"
fi
if [[ -z "${A8M_LICENSE_PUBLIC_KEY:-}" && -z "${A8M_LICENSE_PUBLIC_KEYS:-}" ]]; then
  echo "WARNING: A8M_LICENSE_PUBLIC_KEY and A8M_LICENSE_PUBLIC_KEYS are unset; this build cannot verify paid licenses" >&2
fi

if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]]; then
  echo "invalid version: $VERSION" >&2
  exit 2
fi
if [[ ! -d "$ROOT/backend" || ! -d "$ROOT/public" ]]; then
  echo "run from the Alt8Mail repository" >&2
  exit 2
fi

rm -rf "$STAGE" "$OUT_DIR/$NAME.tar.gz" "$OUT_DIR/$NAME.tar.gz.sha256"
mkdir -p "$STAGE/bin" "$STAGE/public" "$STAGE/admin" "$STAGE/migrations" "$STAGE/deploy" "$STAGE/scripts" "$STAGE/installer" "$STAGE/data/geoip"

echo "building Alt8Mail $VERSION for $GOOS_TARGET/$GOARCH_TARGET"
(
  cd "$ROOT/backend"
  export CGO_ENABLED=0 GOOS="$GOOS_TARGET" GOARCH="$GOARCH_TARGET"
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION $LICENSE_LDFLAGS" -o "$STAGE/bin/a8m-server" ./cmd/server
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION $LICENSE_LDFLAGS" -o "$STAGE/bin/a8m-admin-server" ./cmd/adminserver
  go build -trimpath -ldflags "-s -w" -o "$STAGE/bin/a8m-admin" ./cmd/admin
  go build -trimpath -ldflags "-s -w" -o "$STAGE/bin/a8m-inituser" ./cmd/inituser
  go build -trimpath -ldflags "-s -w" -o "$STAGE/bin/a8m-mailprovision" ./cmd/mailprovision
  go build -trimpath -ldflags "-s -w" -o "$STAGE/bin/a8m-storage-runner" ./cmd/storagerunner
  go build -trimpath -ldflags "-s -w" -o "$STAGE/bin/a8m-dkimprovision" ./cmd/dkimprovision
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION $LICENSE_LDFLAGS" -o "$STAGE/bin/alt8mail-control" ./cmd/control
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$STAGE/bin/a8m-flowd" ./cmd/flowd
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$STAGE/bin/a8m-addon-relay" ./cmd/addonrelay
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$STAGE/bin/a8m-office-agent" ./cmd/officeagent
)

chmod 0755 "$STAGE/bin/"*
cp -a "$ROOT/public/." "$STAGE/public/"
if [[ -d "$ROOT/assets/geoip" ]]; then
  cp -a "$ROOT/assets/geoip/." "$STAGE/data/geoip/"
fi
cp -a "$ROOT/admin/." "$STAGE/admin/"
cp -a "$ROOT/backend/migrations/." "$STAGE/migrations/"
cp -a "$ROOT/deploy/." "$STAGE/deploy/"
cp -a "$ROOT/scripts/." "$STAGE/scripts/"
cp -a "$ROOT/installer/." "$STAGE/installer/"
install -m 0755 "$ROOT/install.sh" "$STAGE/install.sh"
install -m 0755 "$ROOT/uninstall.sh" "$STAGE/uninstall.sh"
printf '%s
' "$VERSION" > "$STAGE/VERSION"
chmod 0644 "$STAGE/VERSION"
chmod 0755 "$STAGE/install.sh" "$STAGE/uninstall.sh" "$STAGE/scripts/"*.sh
chmod 0755 "$STAGE/installer/main.sh" "$STAGE/installer/lib/"*.sh "$STAGE/installer/phases/"*.sh

# Keep the control-plane config template with the deployment assets.
install -d "$STAGE/deploy/control"
cat > "$STAGE/deploy/control/control.env.example" <<'EOF'
# Rendered by install.sh at /etc/a8m/control.env.
CONTROL_ENV=production
CONTROL_LISTEN=0.0.0.0:8808
CONTROL_PUBLIC_URL=https://mail.example.com:8808
CONTROL_WEBMAIL_URL=https://mail.example.com
CONTROL_MAIL_HOSTNAME=mail.example.com
CONTROL_DNS_RESOLVER=1.1.1.1:53
CONTROL_MAIL_LOG=/var/log/mail.log
CONTROL_VMAIL_ROOT=/var/vmail
CONTROL_STORAGE_ROOT=/srv/a8m-storage
CONTROL_STORAGE_RUNNER=/opt/a8m/current/bin/a8m-storage-runner
CONTROL_DKIM_DIR=/var/lib/rspamd/dkim
CONTROL_POSTFIX_DIR=/etc/postfix
CONTROL_DOVECOT_DIR=/etc/dovecot
CONTROL_SSL_DIR=/etc/ssl/alt8mail
CONTROL_TLS_CERT=/etc/ssl/alt8mail/control.crt
CONTROL_TLS_KEY=/etc/ssl/alt8mail/control.key
CONTROL_BACKUP_DIR=/var/backups/alt8mail
CONTROL_CRON_FILE=/etc/cron.d/alt8mail
CONTROL_CERTBOT_DIR=/etc/letsencrypt/live
CONTROL_CERTBOT_WEBROOT=/var/www/certbot
CONTROL_SMTP_ADDR=127.0.0.1:25
CONTROL_POLICY_LISTEN=127.0.0.1:10040
CONTROL_FLOWD_LISTEN=127.0.0.1:11331
CONTROL_REDIS_ADDR=127.0.0.1:6379
CONTROL_REDIS_PASSWORD_FILE=/opt/a8m/secrets/redis_password
CONTROL_OFFICE_AGENT_URL=http://127.0.0.1:8098
CONTROL_OFFICE_AGENT_TOKEN_FILE=/etc/a8m/office-agent-token
CONTROL_OFFICE_IMAGE=onlyoffice/documentserver:9.4.0.1
CONTROL_OFFICE_JWT_SECRET_FILE=/etc/a8m/office-jwt-secret
CONTROL_RETENTION_DAYS=365
CONTROL_TRUSTED_PROXY=false
CONTROL_LICENSE_FILE=/etc/a8m/license.token
CONTROL_LICENSE_GROUP=a8m
CONTROL_LICENSE_PUBLIC_KEY=
CONTROL_LICENSE_WARNING_PERCENT=80
CONTROL_LICENSE_PORTAL_URL=
CONTROL_LICENSE_ALLOW_CONFIG_KEY=false
CONTROL_ENTERPRISE_RELEASE_PUBLIC_KEY=
EOF

# Vendor defaults consumed by install.sh. The release is built once with the
# portal URL and public trust anchors, so a customer never edits license
# variables by hand after installing the community release.
cat > "$STAGE/deploy/release-license.env" <<EOF
A8M_RELEASE_LICENSE_PORTAL_URL='${A8M_LICENSE_PORTAL_URL:-}'
A8M_RELEASE_LICENSE_PUBLIC_KEY='${A8M_LICENSE_PUBLIC_KEY:-}'
A8M_RELEASE_LICENSE_PUBLIC_KEY_ID='${A8M_LICENSE_PUBLIC_KEY_ID:-}'
A8M_RELEASE_ENTERPRISE_RELEASE_PUBLIC_KEY='${A8M_ENTERPRISE_RELEASE_PUBLIC_KEY:-}'
EOF
if [[ -z "${A8M_LICENSE_PORTAL_URL:-}" ]]; then
  echo "WARNING: A8M_LICENSE_PORTAL_URL is unset; the installer cannot offer one-click upgrades" >&2
fi

# Normalize line endings for text files. The repository is edited on Windows
# as well as Linux, but the installer, systemd units and mail daemons require LF.
find "$STAGE" -type f \( \
  -name '*.sh' -o -name '*.conf' -o -name '*.service' -o -name '*.timer' \
  -o -name '*.local' -o -name '*.go' -o -name '*.js' -o -name '*.mjs' \
  -o -name '*.css' -o -name '*.html' -o -name '*.json' -o -name '*.md' \
  -o -name '*.sql' -o -name '*.yml' -o -name '*.yaml' -o -name 'VERSION' \
\) -exec sed -i 's/\r$//' {} +

# Reproducible file metadata where the host tar supports it.
(cd "$OUT_DIR" && tar \
  --owner=0 --group=0 --numeric-owner \
  -czf "$NAME.tar.gz" "$NAME")
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$OUT_DIR" && sha256sum "$NAME.tar.gz" > "$NAME.tar.gz.sha256")
else
  (cd "$OUT_DIR" && shasum -a 256 "$NAME.tar.gz" > "$NAME.tar.gz.sha256")
fi
printf 'release=%s\ntarball=%s\n' "$VERSION" "$OUT_DIR/$NAME.tar.gz"
cat "$OUT_DIR/$NAME.tar.gz.sha256"
