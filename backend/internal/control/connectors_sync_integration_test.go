package control

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/connectorcrypto"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestConnectorSyncRendersPostfixState(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("A8M_CONNECTOR_SYNC_TEST_DSN"))
	if dsn == "" {
		t.Skip("set A8M_CONNECTOR_SYNC_TEST_DSN to run the connector render integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantID := fmt.Sprintf("00000000-0000-4931-8000-%012d", time.Now().UnixNano()%1000000000000)
	userID := fmt.Sprintf("00000000-0000-4932-8000-%012d", (time.Now().UnixNano()+1)%1000000000000)
	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM control.mail_connector_state WHERE tenant_id=$1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM public.mail_connectors WHERE tenant_id=$1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM public.tenants WHERE id=$1`, tenantID)
	}
	cleanup()
	defer cleanup()
	if _, err := pool.Exec(ctx, `INSERT INTO public.tenants (id, slug, name) VALUES ($1,$2,$3)`, tenantID, "connector-sync-"+suffix, "Connector Sync"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO public.users (id, tenant_id, email, name, role) VALUES ($1,$2,$3,'Sync Owner','owner')`, userID, tenantID, "sync-"+suffix+"@example.test"); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	masterPath := filepath.Join(dir, "master.cf")
	if err := os.WriteFile(masterPath, []byte("smtp      inet  n       -       y       -       -       smtpd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeBin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	postconfState := filepath.Join(dir, "postconf.state")
	scripts := map[string]string{
		"postconf": `#!/bin/sh
state="${FAKE_POSTCONF_STATE:?}"
if [ "$1" = "-h" ]; then
  key="$2"
  grep -F "$key=" "$state" 2>/dev/null | tail -n1 | cut -d= -f2-
  exit 0
fi
if [ "$1" = "-e" ]; then
  printf '%s\n' "$2" >>"$state"
  exit 0
fi
exit 1
`,
		"postmap":   "#!/bin/sh\n: >\"$1.db\"\nexit 0\n",
		"postfix":   "#!/bin/sh\nexit 0\n",
		"systemctl": "#!/bin/sh\nexit 0\n",
	}
	for name, body := range scripts {
		path := filepath.Join(fakeBin, name)
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FAKE_POSTCONF_STATE", postconfState)
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	key := strings.Repeat("s", 32)
	sealed, err := connectorcrypto.Seal(key, "smtp-password")
	if err != nil {
		t.Fatal(err)
	}
	certPEM := testConnectorCertificate(t)
	insert := func(id, direction, name string, domains []string, smartHost string, port int, tlsMode, authType, username, secret, cert string, allowedIPs []string) {
		t.Helper()
		if allowedIPs == nil {
			allowedIPs = []string{}
		}
		_, err := pool.Exec(ctx, `
			INSERT INTO public.mail_connectors
			  (id, tenant_id, direction, name, enabled, priority, source_type, target_type,
			   domains, allowed_ips, smart_host, port, tls_mode, auth_type, username,
			   secret_sealed, certificate_pem, validation_state, created_by)
			VALUES ($1,$2,$3,$4,true,100,$5,$6,$7::text[],$8::inet[],$9,$10,$11,$12,$13,$14,$15,'valid',$16)
		`, id, tenantID, direction, name,
			map[string]string{"inbound": "partner", "outbound": "alt8mail"}[direction],
			map[string]string{"inbound": "alt8mail", "outbound": "partner"}[direction],
			domains, allowedIPs, smartHost, port, tlsMode, authType, username, secret, cert, userID)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert("conn_sync_plain", "outbound", "Plain relay", []string{"plain.example"}, "127.0.0.1", 2525, "opportunistic", "none", "", "", "", nil)
	insert("conn_sync_auth", "outbound", "Authenticated relay", []string{"auth.example"}, "smtp.auth.example", 587, "required_with_cert", "basic", "relay-user", sealed, certPEM, nil)
	insert("conn_sync_in", "inbound", "Partner inbound", []string{"partner.example"}, "", 587, "required", "none", "", "", "", []string{"203.0.113.0/24"})

	server := &Server{
		db: pool, cfg: Config{PostfixDir: dir, ConnectorSecret: key},
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	changed, err := server.syncConnectorConfig(ctx)
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if !changed {
		t.Fatal("first sync did not report a change")
	}
	transportMap, err := os.ReadFile(filepath.Join(dir, "connector_transport"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"plain.example smtp-c-connsyn",
		"auth.example smtp-c-connsyn",
		"smtp-c-connsyncplain:[127.0.0.1]:2525",
		"smtp-c-connsyncauth:[smtp.auth.example]:587",
	} {
		if !strings.Contains(string(transportMap), want) {
			t.Fatalf("transport map missing %q:\n%s", want, transportMap)
		}
	}
	master, _ := os.ReadFile(masterPath)
	for _, want := range []string{
		connectorMasterBegin, "smtp-c-connsyncplain unix", "smtp_tls_security_level=may",
		"smtp-c-connsyncauth unix", "smtp_tls_security_level=verify",
		"smtp_tls_CAfile=" + filepath.Join(dir, "connector-connsyncauth.crt"),
		"smtp_sasl_auth_enable=yes", "smtp_sasl_password_maps=hash:" + filepath.Join(dir, "connector-connsyncauth.sasl"),
	} {
		if !strings.Contains(string(master), want) {
			t.Fatalf("master.cf missing %q:\n%s", want, master)
		}
	}
	sasl, err := os.ReadFile(filepath.Join(dir, "connector-connsyncauth.sasl"))
	if err != nil || !strings.Contains(string(sasl), "relay-user:smtp-password") {
		t.Fatalf("SASL map = %q err=%v", sasl, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "connector-connsyncplain.sasl")); !os.IsNotExist(err) {
		t.Fatal("plain connector unexpectedly has a SASL map")
	}
	postconfData, _ := os.ReadFile(postconfState)
	if !strings.Contains(string(postconfData), "transport_maps=hash:"+filepath.Join(dir, "connector_transport")) {
		t.Fatalf("transport_maps was not activated: %s", postconfData)
	}
	var stateCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM control.mail_connector_state WHERE tenant_id=$1 AND status IN ('applied','warning')`, tenantID).Scan(&stateCount); err != nil || stateCount != 3 {
		t.Fatalf("state count = %d err=%v", stateCount, err)
	}

	// Disabling removes the outbound route and its generated files, while the
	// inbound connector remains represented by the policy service.
	if _, err := pool.Exec(ctx, `UPDATE public.mail_connectors SET enabled=false WHERE id='conn_sync_plain'`); err != nil {
		t.Fatal(err)
	}
	if _, err := server.syncConnectorConfig(ctx); err != nil {
		t.Fatal(err)
	}
	transportMap, _ = os.ReadFile(filepath.Join(dir, "connector_transport"))
	if strings.Contains(string(transportMap), "plain.example") {
		t.Fatalf("disabled connector still routed:\n%s", transportMap)
	}
	master, _ = os.ReadFile(masterPath)
	if strings.Contains(string(master), "smtp-c-connsyncplain") {
		t.Fatalf("disabled connector still in master.cf:\n%s", master)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM control.mail_connector_state WHERE connector_id='conn_sync_plain'`).Scan(&stateCount); err != nil || stateCount != 0 {
		t.Fatalf("disabled connector state count = %d err=%v", stateCount, err)
	}
}

func testConnectorCertificate(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "smtp.auth.example"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"smtp.auth.example"},
		IsCA:         true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}
