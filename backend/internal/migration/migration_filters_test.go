package migration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMigrationFolderFilter(t *testing.T) {
	filter := parseMigrationFolderFilter([]byte(`{"include":["INBOX","Sent"],"exclude":["Junk"]}`))
	if !filter.allows("INBOX", "INBOX") || !filter.allows("Sent Items", "Sent") {
		t.Fatal("expected included folders")
	}
	if filter.allows("Junk E-mail", "Junk") || filter.allows("Archive", "Archive") {
		t.Fatal("excluded or non-included folder was allowed")
	}
	wrapped := parseMigrationFolderFilter([]byte(`{"folders":{"include":["Archive"]}}`))
	if !wrapped.allows("Archive", "Archive") {
		t.Fatal("nested folder filter was not parsed")
	}
}

func TestMigrationDateFilters(t *testing.T) {
	from := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	if !migrationDateInRange(from.Add(time.Hour), &from, &to) {
		t.Fatal("in-range date rejected")
	}
	if migrationDateInRange(from.Add(-time.Hour), &from, &to) || migrationDateInRange(to.Add(time.Hour), &from, &to) {
		t.Fatal("out-of-range date accepted")
	}
	if !migrationDateInRange(time.Time{}, nil, nil) {
		t.Fatal("empty filter rejected an unknown date")
	}
}

func TestMigrationCSVValidation(t *testing.T) {
	module := Module{}
	csvText := "email,password,notify_email\none@example.com,secret,owner@example.com\ntwo@example.com,token,\n"
	body, _ := json.Marshal(map[string]any{"csv": csvText})
	request := httptest.NewRequest(http.MethodPost, "/api/migration/batches/validate-csv", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	module.AdminValidateMigrationCSV(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("valid CSV = %d %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"total":2`) || !strings.Contains(recorder.Body.String(), `"ok":true`) {
		t.Fatalf("valid CSV body = %s", recorder.Body.String())
	}

	unknown, _ := json.Marshal(map[string]any{"csv": "email,password,sql\none@example.com,secret,drop\n"})
	request = httptest.NewRequest(http.MethodPost, "/api/migration/batches/validate-csv", bytes.NewReader(unknown))
	request.Header.Set("Content-Type", "application/json")
	recorder = httptest.NewRecorder()
	module.AdminValidateMigrationCSV(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unknown column status = %d", recorder.Code)
	}

	duplicate, _ := json.Marshal(map[string]any{"csv": "email,password\none@example.com,secret\nONE@example.com,secret\n"})
	request = httptest.NewRequest(http.MethodPost, "/api/migration/batches/validate-csv", bytes.NewReader(duplicate))
	request.Header.Set("Content-Type", "application/json")
	recorder = httptest.NewRecorder()
	module.AdminValidateMigrationCSV(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "duplicates mailbox") {
		t.Fatalf("duplicate CSV = %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestCSVFormulaEscaping(t *testing.T) {
	for _, value := range []string{"=cmd", "+sum", "-2", "@user"} {
		if got := csvSafe(value); !strings.HasPrefix(got, "'") {
			t.Fatalf("csvSafe(%q) = %q", value, got)
		}
	}
	if csvSafe("normal") != "normal" {
		t.Fatal("normal CSV value changed")
	}
}
