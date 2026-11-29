package migration

import (
	"encoding/json"
	"net/mail"
	"strings"
	"time"
)

type migrationFolderFilter struct {
	Include []string
	Exclude []string
}

func parseMigrationFolderFilter(raw []byte) migrationFolderFilter {
	var filter migrationFolderFilter
	if len(raw) == 0 {
		return filter
	}
	var payload struct {
		Include []string `json:"include"`
		Exclude []string `json:"exclude"`
		Folders *struct {
			Include []string `json:"include"`
			Exclude []string `json:"exclude"`
		} `json:"folders"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return filter
	}
	filter.Include = append(filter.Include, payload.Include...)
	filter.Exclude = append(filter.Exclude, payload.Exclude...)
	if payload.Folders != nil {
		filter.Include = append(filter.Include, payload.Folders.Include...)
		filter.Exclude = append(filter.Exclude, payload.Folders.Exclude...)
	}
	clean := func(values []string) []string {
		seen := map[string]bool{}
		out := []string{}
		for _, value := range values {
			value = strings.ToLower(strings.TrimSpace(value))
			if value != "" && !seen[value] {
				seen[value] = true
				out = append(out, value)
			}
		}
		return out
	}
	filter.Include = clean(filter.Include)
	filter.Exclude = clean(filter.Exclude)
	return filter
}

func (f migrationFolderFilter) allows(sourceFolder, targetFolder string) bool {
	source := strings.ToLower(strings.TrimSpace(sourceFolder))
	target := strings.ToLower(strings.TrimSpace(targetFolder))
	matches := func(values []string) bool {
		for _, value := range values {
			if value == source || value == target {
				return true
			}
		}
		return false
	}
	if len(f.Include) > 0 && !matches(f.Include) {
		return false
	}
	return !matches(f.Exclude)
}

func migrationDateInRange(value time.Time, from, to *time.Time) bool {
	if from == nil && to == nil {
		return true
	}
	if value.IsZero() {
		return false
	}
	if from != nil && value.Before(*from) {
		return false
	}
	if to != nil && value.After(*to) {
		return false
	}
	return true
}

func rawMessageDate(raw []byte) time.Time {
	message, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		return time.Time{}
	}
	parsed, err := message.Header.Date()
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func imapDateBounds(from, to *time.Time) (time.Time, time.Time) {
	var since, before time.Time
	if from != nil {
		since = from.UTC()
	}
	if to != nil {
		before = to.UTC().AddDate(0, 0, 1)
	}
	return since, before
}

func gmailDateQuery(from, to *time.Time) []string {
	clauses := []string{}
	if from != nil {
		clauses = append(clauses, "after:"+from.UTC().Format("2006/01/02"))
	}
	if to != nil {
		clauses = append(clauses, "before:"+to.UTC().AddDate(0, 0, 1).Format("2006/01/02"))
	}
	return clauses
}
