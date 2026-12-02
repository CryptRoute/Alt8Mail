package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
)

func TestOfficeWopiBaseUsesRequestHost(t *testing.T) {
	server := &Server{cfg: config.Config{PublicURL: "https://mail.example.com"}}
	request := httptest.NewRequest(http.MethodPost, "https://demo.example.com/api/office/documents/x/open", nil)
	request.Host = "mail.example.com"
	if got := server.officeWopiBase(request); got != "https://mail.example.com" {
		t.Fatalf("known webmail host = %q", got)
	}
	request.Host = "evil.example.com"
	if got := server.officeWopiBase(request); got != "https://mail.example.com" {
		t.Fatalf("unknown webmail host should fall back, got %q", got)
	}
}
