package migration

import (
	"bytes"
	"context"
	"fmt"
	"time"

	imapclient "github.com/emersion/go-imap/client"
)

const importQuarantineMailbox = "Quarantine"

// scanImportedMessage scans a source message before it is appended to the
// destination mailbox. Infected messages are appended to Quarantine instead of
// their original folder; the application does not map that folder, so they are
// not exposed in webmail. Scanner transport failures abort the import item
// (fail closed) rather than silently importing unscanned mail.
func (m Module) scanImportedMessage(ctx context.Context, target *imapclient.Client, raw []byte,
	flags []string, date time.Time, sourceEmail, messageID string) (bool, error) {
	infected, err := m.host.ImportScan(ctx, raw)
	if err != nil {
		return false, err
	}
	if !infected {
		return false, nil
	}
	if date.IsZero() {
		date = time.Now()
	}
	if appendErr := target.Append(importQuarantineMailbox, importFlags(flags), date, bytes.NewReader(raw)); appendErr != nil {
		_ = target.Create(importQuarantineMailbox)
		if retryErr := target.Append(importQuarantineMailbox, importFlags(flags), date, bytes.NewReader(raw)); retryErr != nil {
			return false, fmt.Errorf("quarantine infected message: %w", retryErr)
		}
	}
	if m.host.Logger() != nil {
		m.host.Logger().Warn("mail import quarantined infected message",
			"source", sanitizeMailText(sourceEmail), "messageId", sanitizeMailText(messageID))
	}
	return true, nil
}
