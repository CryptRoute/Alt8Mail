package migration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	imapclient "github.com/emersion/go-imap/client"
)

type Module struct {
	host Host

	importMu         *sync.Mutex
	activeImports    map[string]bool
	importHTTPClient *http.Client
	gmailBaseURL     string
	graphBaseURL     string
	gmailTokenURL    string
	graphTokenURL    string
}

var standardIMAPFolders = []string{"INBOX", "Sent", "Drafts", "Archive", "Junk", "Trash"}

func ensureIMAPFolders(conn *imapclient.Client) {
	for _, name := range standardIMAPFolders {
		if name == "INBOX" {
			continue
		}
		_ = conn.Create(name)
	}
}

// dialLocalTarget connects to the deployment's local IMAP server using the
// destination mailbox credentials exposed by the core.
func (m Module) dialLocalTarget(targetEmail string) (*imapclient.Client, error) {
	addr, tlsConfig, loginUser, password, err := m.host.LocalIMAPConfig(targetEmail)
	if err != nil {
		return nil, err
	}
	conn, err := imapclient.DialTLS(addr, tlsConfig)
	if err != nil {
		return nil, fmt.Errorf("connect to the Alt8Mail mail server: %w", err)
	}
	conn.Timeout = 90 * time.Second
	if err := conn.Login(loginUser, password); err != nil {
		conn.Logout()
		return nil, fmt.Errorf("Alt8Mail mailbox login: %w", err)
	}
	ensureIMAPFolders(conn)
	return conn, nil
}

// New builds a migration module. The core owns route and worker registration.
func New(host Host) *Module {
	return &Module{
		host:          host,
		importMu:      &sync.Mutex{},
		activeImports: map[string]bool{},
	}
}

const (
	minImportQuotaByte = int64(512 * 1024 * 1024)
	maxImportQuotaByte = int64(1024 * 1024 * 1024 * 1024)
)

func validUserRole(value string) bool {
	switch value {
	case "owner", "admin", "member", "readonly":
		return true
	}
	return false
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any, limit int64) error {
	if !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		return fmt.Errorf("Send JSON with Content-Type: application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}
