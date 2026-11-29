package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/connectorcrypto"
	"github.com/CryptRoute/Alt8Mail/backend/internal/mailconnector"
)

const connectorMasterBegin = "# BEGIN ALT8MAIL CONTROL CONNECTORS"
const connectorMasterEnd = "# END ALT8MAIL CONTROL CONNECTORS"

type connectorRow struct {
	ID             string
	TenantID       string
	Direction      string
	Name           string
	Priority       int
	Domains        []string
	SmartHost      string
	Port           int
	TLSMode        string
	AuthType       string
	Username       string
	SealedSecret   string
	CertificatePEM string
}

type connectorRenderResult struct {
	ID            string
	TenantID      string
	Direction     string
	TransportName string
	Status        string
	Detail        string
	Checksum      string
}

// runConnectorReconciler rebuilds connector Postfix state every few seconds.
// The admin API and System Control are separate processes, so polling is the
// hand-off: a saved connector is applied within one short refresh cycle and a
// disabled connector disappears from routing just as quickly.
func (s *Server) runConnectorReconciler(ctx context.Context) {
	if changed, err := s.syncConnectorConfig(ctx); err != nil {
		s.logger.Warn("connector configuration failed", "err", err)
	} else if changed {
		s.logger.Info("connector configuration applied")
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			changed, err := s.syncConnectorConfig(ctx)
			if err != nil {
				s.logger.Warn("connector configuration failed", "err", err)
			} else if changed {
				s.logger.Info("connector configuration applied")
			}
		}
	}
}

func (s *Server) syncConnectorConfig(ctx context.Context) (changed bool, err error) {
	s.connectorMu.Lock()
	defer s.connectorMu.Unlock()

	rows, err := s.loadActiveConnectors(ctx)
	if err != nil {
		return false, err
	}
	results := make([]connectorRenderResult, 0, len(rows))
	defer func() {
		if err == nil {
			return
		}
		for i := range results {
			if results[i].Status != "error" {
				results[i].Status = "error"
				results[i].Detail = truncateText("Connector reconciliation failed: "+err.Error(), 1500)
			}
		}
		if len(results) > 0 {
			_ = s.persistConnectorState(ctx, results)
		}
	}()
	transportLines := []string{}
	blocks := []string{}
	desiredSASL := map[string]bool{}
	changedSASL := map[string]bool{}
	desiredCerts := map[string]bool{}

	for _, row := range rows {
		transportName := mailconnector.TransportName(row.ID)
		checksum := connectorChecksum(row)
		result := connectorRenderResult{
			ID: row.ID, TenantID: row.TenantID, Direction: row.Direction,
			TransportName: transportName, Status: "applied", Checksum: checksum,
		}
		if row.Direction == mailconnector.DirectionInbound {
			result.Detail = "Inbound allowlist enforced by the SMTP policy service"
			if row.TLSMode == mailconnector.TLSModeOpportunistic {
				result.Status = "warning"
				result.Detail += "; opportunistic TLS may accept cleartext"
			}
			results = append(results, result)
			continue
		}
		if transportName == "" {
			result.Status, result.Detail = "error", "Connector id cannot produce a Postfix transport name"
			results = append(results, result)
			continue
		}
		suffix := strings.TrimPrefix(transportName, "smtp-c-")
		if !mailconnector.ValidSmartHost(row.SmartHost) && net.ParseIP(strings.Trim(row.SmartHost, "[]")) == nil {
			result.Status, result.Detail = "error", "Stored smart host is not valid"
			results = append(results, result)
			continue
		}
		invalidDomain := false
		for _, domain := range row.Domains {
			if !mailconnector.ValidDomain(domain) {
				invalidDomain = true
				break
			}
		}
		if invalidDomain {
			result.Status, result.Detail = "error", "Stored connector domains contain an invalid entry"
			results = append(results, result)
			continue
		}
		if row.AuthType == mailconnector.AuthBasic && (strings.ContainsRune(row.Username, ':') || strings.IndexByte(row.Username, 13) >= 0 || strings.IndexByte(row.Username, 10) >= 0) {
			result.Status, result.Detail = "error", "Stored SMTP username contains an invalid character"
			results = append(results, result)
			continue
		}
		nexthop := connectorNexthop(row.SmartHost, row.Port)
		master := []string{transportName + " unix - - n - - smtp"}
		tlsLevel := map[string]string{
			mailconnector.TLSModeOpportunistic:    "may",
			mailconnector.TLSModeRequired:         "encrypt",
			mailconnector.TLSModeRequiredWithCert: "verify",
		}[row.TLSMode]
		if tlsLevel == "" {
			result.Status, result.Detail = "error", "Unsupported TLS policy "+row.TLSMode
			results = append(results, result)
			continue
		}
		master = append(master, "    -o smtp_tls_security_level="+tlsLevel)
		master = append(master, "    -o smtp_tls_wrappermode="+boolSetting(row.Port == 465))
		if row.TLSMode == mailconnector.TLSModeOpportunistic {
			if _, seen := s.connectorWarned.LoadOrStore(row.ID+":tls:"+row.TLSMode, time.Now()); !seen {
				s.logger.Warn("outbound connector uses opportunistic TLS", "connector", row.Name, "host", row.SmartHost)
			}
			master = append(master, "    -o smtp_tls_loglevel=1")
		}
		if row.TLSMode == mailconnector.TLSModeRequiredWithCert {
			certPath := filepath.Join(s.cfg.PostfixDir, "connector-"+suffix+".crt")
			desiredCerts[certPath] = true
			if strings.TrimSpace(row.CertificatePEM) == "" {
				result.Status, result.Detail = "error", "Certificate validation requires a certificate bundle"
				results = append(results, result)
				continue
			}
			if _, err := mailconnector.CertificatePool(row.CertificatePEM); err != nil {
				result.Status, result.Detail = "error", "Certificate bundle is invalid: "+err.Error()
				results = append(results, result)
				continue
			}
			if _, err := writeManagedFile(certPath, strings.TrimSpace(row.CertificatePEM)+"\n", 0o644, -1, -1); err != nil {
				result.Status, result.Detail = "error", "Could not write connector certificate: "+err.Error()
				results = append(results, result)
				continue
			}
			master = append(master, "    -o smtp_tls_verify_cert_match=hostname")
			master = append(master, "    -o smtp_tls_CAfile="+certPath)
			// The supplied bundle is the trust anchor for this connector;
			// do not silently widen it with the host's CA directory.
			master = append(master, "    -o smtp_tls_CApath=")
		}
		if row.AuthType == mailconnector.AuthBasic {
			// Keep the last rendered credential map while this connector is
			// enabled. If the shared key is temporarily unavailable, the
			// running Postfix service must not lose the map it already uses.
			saslPath := filepath.Join(s.cfg.PostfixDir, "connector-"+suffix+".sasl")
			desiredSASL[saslPath] = true
			if strings.TrimSpace(s.cfg.ConnectorSecret) == "" {
				result.Status, result.Detail = "error", "Connector secret key is not configured on this host"
				results = append(results, result)
				continue
			}
			password, err := connectorcrypto.Open(s.cfg.ConnectorSecret, row.SealedSecret)
			if err != nil || password == "" {
				result.Status, result.Detail = "error", "Stored SMTP password cannot be opened; re-enter it in the admin connector"
				results = append(results, result)
				continue
			}
			if strings.ContainsAny(password, "\r\n") {
				result.Status, result.Detail = "error", "Stored SMTP password contains a line break"
				results = append(results, result)
				continue
			}
			line := "[" + strings.Trim(row.SmartHost, "[]") + "]:" + strconv.Itoa(row.Port) + " " + row.Username + ":" + password + "\n"
			fileChanged, err := writeManagedFile(saslPath, line, 0o600, -1, -1)
			if err != nil {
				result.Status, result.Detail = "error", "Could not write connector SASL map: "+err.Error()
				results = append(results, result)
				continue
			}
			if fileChanged {
				changedSASL[saslPath] = true
			}
			if _, err := os.Stat(saslPath + ".db"); err != nil {
				changedSASL[saslPath] = true
			}
			master = append(master,
				"    -o smtp_sasl_auth_enable=yes",
				"    -o smtp_sasl_password_maps=hash:"+saslPath,
				"    -o smtp_sasl_security_options=noanonymous",
				"    -o smtp_sasl_tls_security_options=noanonymous")
		} else {
			master = append(master,
				"    -o smtp_sasl_auth_enable=no",
				"    -o smtp_sasl_password_maps=")
		}
		for _, domain := range row.Domains {
			transportLines = append(transportLines, domain+" "+transportName+":"+nexthop)
			transportLines = append(transportLines, "."+domain+" "+transportName+":"+nexthop)
		}
		blocks = append(blocks, strings.Join(master, "\n"))
		if row.TLSMode == mailconnector.TLSModeOpportunistic {
			result.Status = "warning"
			result.Detail = "Applied with opportunistic TLS; cleartext fallback is possible"
		} else {
			result.Detail = "Applied to Postfix recipient-domain routing"
		}
		results = append(results, result)
	}

	sort.Strings(transportLines)
	sort.Strings(blocks)
	mapPath := filepath.Join(s.cfg.PostfixDir, "connector_transport")
	mapContent := "# Managed by Alt8Mail System Control connectors\n"
	if len(transportLines) > 0 {
		mapContent += strings.Join(transportLines, "\n") + "\n"
	}
	changed, err = writeManagedFile(mapPath, mapContent, 0o644, -1, -1)
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(mapPath + ".db"); err != nil {
		changed = true
	}
	if changed {
		if _, err := runCommand(ctx, 20*time.Second, "postmap", mapPath); err != nil {
			return changed, fmt.Errorf("postmap connector_transport failed")
		}
	}
	for path := range changedSASL {
		if _, err := runCommand(ctx, 20*time.Second, "postmap", path); err != nil {
			return changed, fmt.Errorf("postmap %s failed", filepath.Base(path))
		}
		setPostfixMapPermissions(path + ".db")
	}
	changed = changed || len(changedSASL) > 0
	masterChanged, err := s.writeMasterConnectorBlock(ctx, blocks)
	if err != nil {
		return changed || masterChanged, err
	}
	changed = changed || masterChanged

	// Preserve any operator-managed transport maps. Our map is first so a
	// connector always wins for the recipient domains it owns; removing the
	// last connector takes only our entry back out.
	currentMaps := postconfValue(ctx, "transport_maps")
	nextMaps := connectorTransportMapsValue(currentMaps, "hash:"+mapPath, len(transportLines) > 0)
	if nextMaps != currentMaps {
		settingChanged, err := postconfEnsure(ctx, "transport_maps", nextMaps)
		if err != nil {
			return changed || settingChanged, err
		}
		changed = changed || settingChanged
	}

	checkPassed := true
	if changed {
		if result, err := runCommand(ctx, 20*time.Second, "postfix", "check"); err != nil {
			checkPassed = false
			detail := strings.TrimSpace(result.Stderr + "\n" + result.Stdout)
			if detail == "" {
				detail = err.Error()
			}
			for i := range results {
				results[i].Status = "error"
				results[i].Detail = "Postfix rejected the generated configuration: " + truncateText(detail, 1500)
			}
		} else if err := reloadPostfix(ctx); err != nil {
			checkPassed = false
			for i := range results {
				results[i].Status = "error"
				results[i].Detail = err.Error()
			}
		}
	}
	if checkPassed {
		cleanupConnectorFiles(s.cfg.PostfixDir, desiredSASL, desiredCerts)
	}
	if err := s.persistConnectorState(ctx, results); err != nil {
		return changed, err
	}
	s.invalidateConnectorPolicyCache()
	if !checkPassed {
		return changed, fmt.Errorf("connector Postfix configuration was not activated")
	}
	return changed, nil
}

func (s *Server) loadActiveConnectors(ctx context.Context) ([]connectorRow, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id::text, tenant_id::text, direction, name, priority, domains,
		       smart_host, port, tls_mode, auth_type, username, secret_sealed,
		       certificate_pem
		FROM public.mail_connectors
		WHERE enabled AND validation_state IN ('valid', 'warning')
		ORDER BY direction, priority, lower(name)
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	connectors := []connectorRow{}
	for rows.Next() {
		var row connectorRow
		if rows.Scan(&row.ID, &row.TenantID, &row.Direction, &row.Name, &row.Priority, &row.Domains,
			&row.SmartHost, &row.Port, &row.TLSMode, &row.AuthType, &row.Username,
			&row.SealedSecret, &row.CertificatePEM) == nil {
			connectors = append(connectors, row)
		}
	}
	return connectors, rows.Err()
}

func connectorChecksum(row connectorRow) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		row.ID, row.Direction, row.Name, strconv.Itoa(row.Priority),
		strings.Join(row.Domains, ","), row.SmartHost, strconv.Itoa(row.Port),
		row.TLSMode, row.AuthType, row.Username, row.SealedSecret, row.CertificatePEM,
	}, "\n")))
	return hex.EncodeToString(sum[:16])
}

func (s *Server) persistConnectorState(ctx context.Context, results []connectorRenderResult) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	ids := make([]string, 0, len(results))
	for _, result := range results {
		ids = append(ids, result.ID)
		_, err := tx.Exec(ctx, `
			INSERT INTO control.mail_connector_state
			  (connector_id, tenant_id, status, transport_name, checksum, detail, applied_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,CASE WHEN $3 IN ('applied','warning') THEN now() ELSE NULL END,now())
			ON CONFLICT (connector_id) DO UPDATE SET
			  tenant_id=EXCLUDED.tenant_id, status=EXCLUDED.status,
			  transport_name=EXCLUDED.transport_name, checksum=EXCLUDED.checksum,
			  detail=EXCLUDED.detail,
			  applied_at=CASE WHEN EXCLUDED.status IN ('applied','warning') THEN now() ELSE control.mail_connector_state.applied_at END,
			  updated_at=now()
			WHERE control.mail_connector_state.status IS DISTINCT FROM EXCLUDED.status
			   OR control.mail_connector_state.checksum IS DISTINCT FROM EXCLUDED.checksum
			   OR control.mail_connector_state.detail IS DISTINCT FROM EXCLUDED.detail
		`, result.ID, result.TenantID, result.Status, result.TransportName, result.Checksum, result.Detail)
		if err != nil {
			return err
		}
	}
	if len(ids) == 0 {
		_, err = tx.Exec(ctx, `DELETE FROM control.mail_connector_state`)
	} else {
		_, err = tx.Exec(ctx, `DELETE FROM control.mail_connector_state WHERE NOT (connector_id = ANY($1::text[]))`, ids)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func cleanupConnectorFiles(dir string, keepSASL, keepCert map[string]bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "connector-") {
			continue
		}
		path := filepath.Join(dir, name)
		switch {
		case strings.HasSuffix(name, ".sasl"), strings.HasSuffix(name, ".sasl.db"):
			base := strings.TrimSuffix(path, ".db")
			if !keepSASL[base] {
				_ = os.Remove(path)
			}
		case strings.HasSuffix(name, ".crt"):
			if !keepCert[path] {
				_ = os.Remove(path)
			}
		}
	}
}

func (s *Server) writeMasterConnectorBlock(ctx context.Context, blocks []string) (bool, error) {
	path := filepath.Join(s.cfg.PostfixDir, "master.cf")
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	existing := string(raw)
	start := strings.Index(existing, connectorMasterBegin)
	finish := strings.Index(existing, connectorMasterEnd)
	if start >= 0 && finish > start {
		finish += len(connectorMasterEnd)
		existing = strings.TrimRight(existing[:start], "\n") + "\n" + strings.TrimLeft(existing[finish:], "\n")
	}
	if len(blocks) > 0 {
		block := connectorMasterBegin + "\n" + strings.Join(blocks, "\n\n") + "\n" + connectorMasterEnd + "\n"
		existing = strings.TrimRight(existing, "\n") + "\n\n" + block
	}
	return writeManagedFile(path, existing, 0o644, -1, -1)
}

func connectorNexthop(host string, port int) string {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if ip := net.ParseIP(host); ip != nil {
		return "[" + ip.String() + "]:" + strconv.Itoa(port)
	}
	return "[" + strings.ToLower(host) + "]:" + strconv.Itoa(port)
}

func connectorTransportMapsValue(current, managed string, add bool) string {
	parts := []string{}
	for _, part := range strings.Fields(current) {
		if part == managed {
			continue
		}
		parts = append(parts, part)
	}
	if add {
		parts = append([]string{managed}, parts...)
	}
	return strings.Join(parts, " ")
}

// setPostfixMapPermissions keeps a generated SASL database readable by the
// Postfix delivery processes without making the credential map world-readable.
func setPostfixMapPermissions(path string) {
	if group, err := user.LookupGroup("postfix"); err == nil {
		if gid, err := strconv.Atoi(group.Gid); err == nil {
			if os.Chown(path, 0, gid) == nil {
				_ = os.Chmod(path, 0o640)
				return
			}
		}
	}
	_ = os.Chmod(path, 0o644)
}
