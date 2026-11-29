package migration

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-imap"
	imapclient "github.com/emersion/go-imap/client"
)

// minimalPOP3 is a deliberately small POP3 client for mailbox migration. It
// only implements the commands needed to validate a login and download
// messages (USER, PASS, LIST, RETR, QUIT) with TLS or STLS.
type minimalPOP3 struct {
	conn net.Conn
	text *textproto.Reader
	buf  *bufio.Writer
}

func dialPOP3(host string, port int, security string, skipVerify bool) (*minimalPOP3, error) {
	address := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", address, 12*time.Second)
	if err != nil {
		return nil, fmt.Errorf("connect to POP3 server: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	client := &minimalPOP3{conn: conn, text: textproto.NewReader(bufio.NewReader(conn)), buf: bufio.NewWriter(conn)}
	if err := client.expectOK("greeting"); err != nil {
		conn.Close()
		return nil, err
	}
	if security == "ssl" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: skipVerify}) // #nosec G402 -- explicit endpoint setting with admin warning
		if err := tlsConn.Handshake(); err != nil {
			conn.Close()
			return nil, fmt.Errorf("POP3 TLS handshake: %w", err)
		}
		client.conn = tlsConn
		client.text = textproto.NewReader(bufio.NewReader(tlsConn))
		client.buf = bufio.NewWriter(tlsConn)
	} else if security == "starttls" {
		if _, err := client.command("STLS"); err != nil {
			conn.Close()
			return nil, fmt.Errorf("POP3 STLS rejected: %w", err)
		}
		tlsConn := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: skipVerify}) // #nosec G402 -- explicit endpoint setting with admin warning
		if err := tlsConn.Handshake(); err != nil {
			conn.Close()
			return nil, fmt.Errorf("POP3 STARTTLS handshake: %w", err)
		}
		client.conn = tlsConn
		client.text = textproto.NewReader(bufio.NewReader(tlsConn))
		client.buf = bufio.NewWriter(tlsConn)
	}
	return client, nil
}

func (p *minimalPOP3) close() {
	_, _ = p.command("QUIT")
	_ = p.conn.Close()
}

func (p *minimalPOP3) expectOK(context string) error {
	line, err := p.text.ReadLine()
	if err != nil {
		return fmt.Errorf("POP3 %s: %w", context, err)
	}
	if !strings.HasPrefix(line, "+OK") {
		return fmt.Errorf("POP3 %s: %s", context, strings.TrimSpace(line))
	}
	return nil
}

func (p *minimalPOP3) command(format string, args ...any) (string, error) {
	if _, err := fmt.Fprintf(p.buf, format+"\r\n", args...); err != nil {
		return "", err
	}
	if err := p.buf.Flush(); err != nil {
		return "", err
	}
	line, err := p.text.ReadLine()
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(line, "+OK") {
		return "", fmt.Errorf("%s", strings.TrimSpace(strings.TrimPrefix(line, "-ERR")))
	}
	return line, nil
}

func (p *minimalPOP3) login(user, password string) error {
	if _, err := p.command("USER %s", user); err != nil {
		return fmt.Errorf("POP3 user: %w", err)
	}
	if _, err := p.command("PASS %s", password); err != nil {
		return fmt.Errorf("POP3 password: %w", err)
	}
	return nil
}

func (p *minimalPOP3) list() ([]int, error) {
	if _, err := p.command("LIST"); err != nil {
		return nil, err
	}
	indexes := []int{}
	for {
		line, err := p.text.ReadLine()
		if err != nil {
			return indexes, err
		}
		if line == "." {
			return indexes, nil
		}
		fields := strings.Fields(line)
		if len(fields) >= 1 {
			if index, err := strconv.Atoi(fields[0]); err == nil && index > 0 {
				indexes = append(indexes, index)
			}
		}
	}
}

func (p *minimalPOP3) retrieve(index int, maxBytes int64) ([]byte, error) {
	if _, err := p.command("RETR %d", index); err != nil {
		return nil, err
	}
	var buffer strings.Builder
	var total int64
	tooLarge := false
	for {
		line, err := p.text.ReadLine()
		if err != nil {
			return nil, err
		}
		if line == "." {
			break
		}
		if strings.HasPrefix(line, "..") {
			line = line[1:]
		}
		size := int64(len(line) + 2)
		if maxBytes > 0 && total+size > maxBytes {
			tooLarge = true
			continue
		}
		total += size
		buffer.WriteString(line)
		buffer.WriteString("\r\n")
	}
	if tooLarge {
		return nil, errMailImportMessageTooLarge
	}
	return []byte(buffer.String()), nil
}

func validatePOP3Login(host string, port int, security, user, password string, skipVerify bool) error {
	client, err := dialPOP3(host, port, security, skipVerify)
	if err != nil {
		return err
	}
	defer client.close()
	return client.login(user, password)
}

func readPOP3Message(reader io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(reader, 64<<20))
}

func listIMAPMailboxes(conn *imapclient.Client) ([]string, error) {
	channel := make(chan *imap.MailboxInfo, 32)
	done := make(chan error, 1)
	go func() { done <- conn.List("", "*", channel) }()
	result := []string{}
	for mailbox := range channel {
		if mailbox != nil && mailbox.Name != "" {
			result = append(result, mailbox.Name)
		}
	}
	if err := <-done; err != nil {
		return nil, fmt.Errorf("list IMAP folders: %w", err)
	}
	sort.Strings(result)
	return result, nil
}

func sanitizeMailText(value string) string {
	if value == "" {
		return value
	}
	if !utf8.ValidString(value) {
		value = strings.ToValidUTF8(value, "�")
	}
	if strings.IndexByte(value, 0) >= 0 {
		value = strings.ReplaceAll(value, "\x00", "�")
	}
	return value
}

func mustJSON(value any) json.RawMessage {
	raw, _ := json.Marshal(value)
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}
