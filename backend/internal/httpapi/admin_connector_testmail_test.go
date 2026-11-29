package httpapi

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailconnector"
)

// fakeSMTP accepts one connection and speaks just enough SMTP for the
// connector validator. It returns the listener port.
func fakeSMTP(t *testing.T, advertiseTLS bool) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		write := func(line string) {
			_, _ = writer.WriteString(line + "\r\n")
			_ = writer.Flush()
		}
		write("220 fake.example ESMTP")
		inData := false
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					write("250 2.0.0 Ok: queued as FAKE123")
				}
				continue
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				if advertiseTLS {
					write("250-fake.example")
					write("250-STARTTLS")
					write("250 AUTH PLAIN")
				} else {
					write("250-fake.example")
					write("250 AUTH PLAIN")
				}
			case strings.HasPrefix(line, "HELO"):
				write("250 fake.example")
			case strings.HasPrefix(line, "MAIL FROM"):
				write("250 2.1.0 Ok")
			case strings.HasPrefix(line, "RCPT TO"):
				write("250 2.1.5 Ok")
			case line == "DATA":
				write("354 End data with <CR><LF>.<CR><LF>")
				inData = true
			case line == "QUIT":
				write("221 2.0.0 Bye")
				return
			default:
				write("250 Ok")
			}
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port
}

func TestConnectorSMTPValidationReportsActualResponses(t *testing.T) {
	port := fakeSMTP(t, false)
	config := mailconnector.Config{
		Direction: mailconnector.DirectionOutbound,
		SmartHost: "127.0.0.1", Port: port,
		TLSMode: mailconnector.TLSModeOpportunistic, AuthType: mailconnector.AuthNone,
	}
	outcome := testOutboundConnectorSMTP(config, "", "postmaster@a.example", "user@b.example", "Partner relay", "localhost")
	if outcome.Status != "ok" {
		t.Fatalf("status=%s detail=%s", outcome.Status, outcome.Detail)
	}
	if !strings.Contains(outcome.SMTPResponse, "250") || !strings.Contains(outcome.Detail, "Message accepted") {
		t.Fatalf("missing SMTP response: %#v", outcome)
	}
	if !strings.Contains(outcome.Detail, "MAIL FROM accepted") || !strings.Contains(outcome.Detail, "RCPT TO accepted") {
		t.Fatalf("missing envelope transcript: %s", outcome.Detail)
	}
}

func TestConnectorSMTPRequiredTLSFailsClosed(t *testing.T) {
	port := fakeSMTP(t, false)
	config := mailconnector.Config{
		Direction: mailconnector.DirectionOutbound,
		SmartHost: "127.0.0.1", Port: port,
		TLSMode: mailconnector.TLSModeRequired, AuthType: mailconnector.AuthNone,
	}
	outcome := testOutboundConnectorSMTP(config, "", "postmaster@a.example", "user@b.example", "Partner relay", "localhost")
	if outcome.Status != "failed" {
		t.Fatalf("TLS-required connector succeeded against a cleartext server: %#v", outcome)
	}
	if !strings.Contains(outcome.Detail, "does not advertise STARTTLS") {
		t.Fatalf("unexpected failure detail: %s", outcome.Detail)
	}
}

func TestConnectorSMTPErrorText(t *testing.T) {
	if got := connectorSMTPErrorText(fmt.Errorf("dial failed")); got != "dial failed" {
		t.Fatalf("got %q", got)
	}
}
