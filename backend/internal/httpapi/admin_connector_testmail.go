package httpapi

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/connectorcrypto"
	"github.com/CryptRoute/Alt8Mail/backend/internal/mailconnector"
	"github.com/jackc/pgx/v5"
)

type connectorTestOutcome struct {
	Status       string
	SMTPResponse string
	Detail       string
}

func (s *Server) adminTestConnector(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	id := connectorPathID(r)
	record, err := s.loadMailConnector(r.Context(), sess.ActiveTenantID, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Connector not found")
			return
		}
		writeFromError(w, err)
		return
	}
	var body struct {
		Recipient string `json:"recipient"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &body, 64<<10); err != nil {
			writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
			return
		}
	}
	config := connectorConfigFromRecord(record)
	errorsList, warnings := mailconnector.Prepare(&config)
	if len(errorsList) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{
			"code": "CONNECTOR_INVALID", "message": "Fix the connector validation errors before sending a test",
			"details": map[string]any{"validationErrors": errorsList, "validationWarnings": warnings},
		}})
		return
	}
	recipient := strings.TrimSpace(body.Recipient)
	if recipient == "" {
		if record.Direction != mailconnector.DirectionInbound {
			writeError(w, http.StatusBadRequest, "CONNECTOR_TEST_RECIPIENT", "Enter the validation recipient at the remote organization")
			return
		}
		recipient = sess.User.Email
	}
	recipient, err = normalizeConnectorRecipient(recipient)
	if err != nil {
		writeError(w, http.StatusBadRequest, "CONNECTOR_TEST_RECIPIENT", err.Error())
		return
	}
	localDomain, err := s.connectorTenantDomain(r.Context(), sess.ActiveTenantID)
	if err != nil || localDomain == "" {
		writeError(w, http.StatusBadRequest, "CONNECTOR_DOMAIN", "Add a mail domain before testing this connector")
		return
	}

	var outcome connectorTestOutcome
	if record.Direction == mailconnector.DirectionInbound {
		if !s.connectorRecipientIsLocal(r.Context(), sess.ActiveTenantID, recipient) {
			writeError(w, http.StatusBadRequest, "CONNECTOR_TEST_RECIPIENT", "For an inbound connector, the validation recipient must be a mailbox or alias on one of this organization's domains")
			return
		}
		from := "postmaster@" + strings.SplitN(recipient, "@", 2)[1]
		outcome = testInboundConnectorSMTP(s.cfg.SMTPInboundAddr, from, recipient, record.Name)
		outcome.Detail = "Local SMTP response: " + outcome.Detail + ". End-to-end partner validation still requires the partner to connect from an allowlisted IP address."
	} else {
		secret := ""
		if record.AuthType == mailconnector.AuthBasic {
			if strings.TrimSpace(s.connectorKey) == "" || record.sealedSecret == "" {
				writeError(w, http.StatusBadRequest, "CONNECTOR_SECRET", "The stored SMTP password cannot be opened; check the shared connector secret file")
				return
			}
			secret, err = connectorcrypto.Open(s.connectorKey, record.sealedSecret)
			if err != nil {
				writeError(w, http.StatusBadRequest, "CONNECTOR_SECRET", err.Error())
				return
			}
		}
		from := "postmaster@" + localDomain
		helo := strings.TrimSpace(s.cfg.MailHostname)
		if helo == "" {
			helo = "localhost"
		}
		outcome = testOutboundConnectorSMTP(config, secret, from, recipient, record.Name, helo)
	}

	testID := newID("conntest")
	status := "ok"
	lastError := ""
	if outcome.Status != "ok" {
		status = "failed"
		lastError = truncate(outcome.Detail, 2000)
	}
	_, err = s.store.DB.Exec(r.Context(), `
		INSERT INTO public.mail_connector_tests
		  (id, connector_id, tenant_id, direction, test_address, status, smtp_response, detail, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, testID, record.ID, sess.ActiveTenantID, record.Direction, recipient, status,
		truncate(outcome.SMTPResponse, 2000), truncate(outcome.Detail, 4000), sess.User.ID)
	if err != nil {
		writeFromError(w, err)
		return
	}
	_, _ = s.store.DB.Exec(r.Context(), `
		UPDATE public.mail_connectors
		SET last_tested_at=now(), last_test_status=$3, last_test_detail=$4, last_error=$5
		WHERE id=$1 AND tenant_id=$2
	`, record.ID, sess.ActiveTenantID, status, truncate(outcome.Detail, 4000), lastError)
	s.recordAdminAudit(r.Context(), sess, adminUser{}, "admin.mail_connector_tested", record.ID,
		"Sent connector validation mail to "+recipient,
		map[string]any{"status": status, "direction": record.Direction, "smtpResponse": outcome.SMTPResponse})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": status == "ok", "status": status, "smtpResponse": outcome.SMTPResponse,
		"detail": outcome.Detail, "testAddress": recipient,
		"test": map[string]any{
			"id": testID, "testAddress": recipient, "status": status,
			"smtpResponse": outcome.SMTPResponse, "detail": outcome.Detail, "createdAt": time.Now().UTC(),
		},
	})
}

func (s *Server) connectorTenantDomain(ctx context.Context, tenantID string) (string, error) {
	var domain string
	err := s.store.DB.QueryRow(ctx, `
		SELECT lower(domain::text) FROM public.mail_domains
		WHERE tenant_id=$1
		ORDER BY is_primary DESC, (verified_at IS NOT NULL) DESC, created_at ASC
		LIMIT 1
	`, tenantID).Scan(&domain)
	return domain, err
}

func (s *Server) connectorRecipientIsLocal(ctx context.Context, tenantID, recipient string) bool {
	domain := ""
	if at := strings.LastIndex(recipient, "@"); at >= 0 {
		domain = strings.ToLower(strings.TrimSpace(recipient[at+1:]))
	}
	if domain == "" {
		return false
	}
	var exists bool
	_ = s.store.DB.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM public.mail_domains WHERE tenant_id=$1 AND lower(domain::text)=$2)
	`, tenantID, domain).Scan(&exists)
	return exists
}

type connectorPlainAuth struct {
	username string
	password string
}

func (a *connectorPlainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a *connectorPlainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("SMTP server requested an unsupported authentication step")
	}
	return nil, nil
}

func testOutboundConnectorSMTP(config mailconnector.Config, secret, from, recipient, name, helo string) connectorTestOutcome {
	address := net.JoinHostPort(config.SmartHost, strconv.Itoa(config.Port))
	steps := []string{"Connected to " + address}
	lastResponse := ""
	fail := func(err error) connectorTestOutcome {
		response := lastResponse
		if response == "" {
			response = connectorSMTPErrorText(err)
		}
		steps = append(steps, err.Error())
		return connectorTestOutcome{Status: "failed", SMTPResponse: truncate(response, 2000), Detail: truncate(strings.Join(steps, "; "), 4000)}
	}

	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: config.SmartHost}
	switch config.TLSMode {
	case mailconnector.TLSModeRequiredWithCert:
		pool, err := mailconnector.CertificatePool(config.CertificatePEM)
		if err != nil {
			return fail(fmt.Errorf("certificate bundle is invalid: %w", err))
		}
		tlsConfig.RootCAs = pool
	default:
		// Postfix "encrypt" and opportunistic TLS protect the channel without
		// authenticating the remote certificate. Certificate authentication is
		// the explicit required_with_cert mode.
		tlsConfig.InsecureSkipVerify = true
	}

	dialer := &net.Dialer{Timeout: 12 * time.Second}
	implicitTLS := config.Port == 465
	var conn net.Conn
	var err error
	if implicitTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", address, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", address)
	}
	if err != nil {
		return fail(fmt.Errorf("TCP connection failed: %w", err))
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(35 * time.Second))
	client, err := smtp.NewClient(conn, config.SmartHost)
	if err != nil {
		return fail(fmt.Errorf("SMTP greeting failed: %w", err))
	}
	defer client.Close()
	if err := client.Hello(helo); err != nil {
		return fail(fmt.Errorf("EHLO/HELO failed: %w", err))
	}
	if implicitTLS {
		steps = append(steps, "Implicit TLS established with "+config.SmartHost)
	} else {
		offered, _ := client.Extension("STARTTLS")
		switch {
		case offered:
			if err := client.StartTLS(tlsConfig); err != nil {
				return fail(fmt.Errorf("STARTTLS failed: %w", err))
			}
			steps = append(steps, "STARTTLS established")
		case config.TLSMode == mailconnector.TLSModeRequired, config.TLSMode == mailconnector.TLSModeRequiredWithCert:
			return fail(errors.New("remote server does not advertise STARTTLS while TLS is required"))
		default:
			steps = append(steps, "TLS unavailable; opportunistic mode continued in cleartext")
		}
	}
	if config.AuthType == mailconnector.AuthBasic {
		authOffered, _ := client.Extension("AUTH")
		if !authOffered {
			return fail(errors.New("remote server does not advertise SMTP AUTH"))
		}
		if err := client.Auth(&connectorPlainAuth{username: config.Username, password: secret}); err != nil {
			return fail(fmt.Errorf("SMTP authentication failed: %w", err))
		}
		steps = append(steps, "SMTP AUTH accepted")
	}
	envelopeSteps, lastResponse, ok := connectorSendEnvelope(client, from, recipient,
		connectorValidationMessage(from, recipient, name, config.Direction))
	steps = append(steps, envelopeSteps...)
	if !ok {
		return connectorTestOutcome{Status: "failed", SMTPResponse: truncate(lastResponse, 2000), Detail: truncate(strings.Join(steps, "; "), 4000)}
	}
	return connectorTestOutcome{Status: "ok", SMTPResponse: truncate(lastResponse, 2000), Detail: truncate(strings.Join(steps, "; "), 4000)}
}

func testInboundConnectorSMTP(address, from, recipient, name string) connectorTestOutcome {
	steps := []string{"Connected to " + address}
	lastResponse := ""
	fail := func(err error) connectorTestOutcome {
		response := lastResponse
		if response == "" {
			response = connectorSMTPErrorText(err)
		}
		steps = append(steps, err.Error())
		return connectorTestOutcome{Status: "failed", SMTPResponse: truncate(response, 2000), Detail: truncate(strings.Join(steps, "; "), 4000)}
	}
	conn, err := (&net.Dialer{Timeout: 12 * time.Second}).Dial("tcp", address)
	if err != nil {
		return fail(fmt.Errorf("local SMTP connection failed: %w", err))
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(35 * time.Second))
	client, err := smtp.NewClient(conn, "localhost")
	if err != nil {
		return fail(fmt.Errorf("local SMTP greeting failed: %w", err))
	}
	defer client.Close()
	if err := client.Hello("localhost"); err != nil {
		return fail(fmt.Errorf("local SMTP HELO failed: %w", err))
	}
	envelopeSteps, lastResponse, ok := connectorSendEnvelope(client, from, recipient,
		connectorValidationMessage(from, recipient, name, mailconnector.DirectionInbound))
	steps = append(steps, envelopeSteps...)
	if !ok {
		return connectorTestOutcome{Status: "failed", SMTPResponse: truncate(lastResponse, 2000), Detail: truncate(strings.Join(steps, "; "), 4000)}
	}
	return connectorTestOutcome{Status: "ok", SMTPResponse: truncate(lastResponse, 2000), Detail: truncate(strings.Join(steps, "; "), 4000)}
}

// connectorSendEnvelope uses textproto directly so the validation report can
// show the actual SMTP reply for MAIL FROM, RCPT TO and DATA acceptance.
func connectorSendEnvelope(client *smtp.Client, from, to string, message []byte) ([]string, string, bool) {
	steps := []string{}
	response, err := connectorSMTPCommand(client, 250, "MAIL FROM:<%s>", from)
	if err != nil {
		if response == "" {
			response = connectorSMTPErrorText(err)
		}
		return append(steps, "MAIL FROM rejected: "+response), response, false
	}
	steps = append(steps, "MAIL FROM accepted: "+response)
	lastResponse := response
	response, err = connectorSMTPCommand(client, 250, "RCPT TO:<%s>", to)
	if err != nil {
		if response == "" {
			response = connectorSMTPErrorText(err)
		}
		return append(steps, "RCPT TO rejected: "+response), response, false
	}
	steps = append(steps, "RCPT TO accepted: "+response)
	lastResponse = response
	response, err = connectorSMTPCommand(client, 354, "DATA")
	if err != nil {
		if response == "" {
			response = connectorSMTPErrorText(err)
		}
		return append(steps, "DATA rejected: "+response), response, false
	}
	writer := client.Text.DotWriter()
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return append(steps, "message write failed: "+err.Error()), lastResponse, false
	}
	if err := writer.Close(); err != nil {
		return append(steps, "message write failed: "+err.Error()), lastResponse, false
	}
	code, reply, err := client.Text.ReadResponse(250)
	lastResponse = fmt.Sprintf("%d %s", code, reply)
	if err != nil {
		if code == 0 && reply == "" {
			lastResponse = connectorSMTPErrorText(err)
		}
		return append(steps, "Message rejected: "+lastResponse), lastResponse, false
	}
	steps = append(steps, "Message accepted: "+lastResponse)
	_, _ = connectorSMTPCommand(client, 221, "QUIT")
	return steps, lastResponse, true
}

func connectorSMTPCommand(client *smtp.Client, expect int, format string, args ...any) (string, error) {
	if _, err := client.Text.Cmd(format, args...); err != nil {
		return "", err
	}
	code, message, err := client.Text.ReadResponse(expect)
	return fmt.Sprintf("%d %s", code, message), err
}

func connectorSMTPErrorText(err error) string {
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) {
		return fmt.Sprintf("%d %s", protoErr.Code, protoErr.Msg)
	}
	return err.Error()
}

func connectorValidationMessage(from, to, name, direction string) []byte {
	now := time.Now().UTC()
	domain := "alt8mail.local"
	if at := strings.LastIndex(from, "@"); at >= 0 {
		domain = from[at+1:]
	}
	subject := mime.QEncoding.Encode("utf-8", "Alt8Mail connector validation: "+name)
	body := "This is an automated Alt8Mail connector validation message.\r\n\r\n" +
		"Connector: " + name + "\r\n" +
		"Direction: " + direction + "\r\n" +
		"Sent at: " + now.Format(time.RFC3339) + "\r\n" +
		"Recipient: " + to + "\r\n\r\n" +
		"If you received this message, the connector's SMTP path accepted mail.\r\n"
	return []byte("From: " + from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Date: " + now.Format(time.RFC1123Z) + "\r\n" +
		"Message-ID: <" + strconv.FormatInt(now.UnixNano(), 10) + "@" + domain + ">\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n" +
		"\r\n" + body)
}
