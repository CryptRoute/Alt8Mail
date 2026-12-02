package flowd

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/mailflow"
	"github.com/CryptRoute/Alt8Mail/backend/internal/remotedomain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	groupCacheTTL    = 60 * time.Second
	groupCacheMax    = 50000
	runRetentionDays = 30
	refreshInterval  = 2 * time.Second
	cleanupInterval  = time.Hour
	runInsertTimeout = 3 * time.Second
)

type groupCacheEntry struct {
	allowed bool
	expires time.Time
}

// Cache holds the active rule and local-domain view used by the milter. It is
// refreshed independently of mail sessions so a database hiccup never stops
// message delivery.
type Cache struct {
	db     *pgxpool.Pool
	logger *slog.Logger

	mu      sync.RWMutex
	rules   map[string][]mailflow.Rule
	domains map[string]string
	remote  map[string][]remotedomain.Rule

	groupMu    sync.Mutex
	groupCache map[string]groupCacheEntry

	runQueue chan runBatch
}

type runBatch struct {
	matches   []mailflow.Match
	messageID string
	queueID   string
}

func NewCache(db *pgxpool.Pool, logger *slog.Logger) *Cache {
	return &Cache{
		db: db, logger: logger,
		rules: map[string][]mailflow.Rule{}, domains: map[string]string{},
		remote:     map[string][]remotedomain.Rule{},
		groupCache: map[string]groupCacheEntry{},
		runQueue:   make(chan runBatch, 1024),
	}
}

func (c *Cache) Start(ctx context.Context) {
	if err := c.refresh(ctx); err != nil && c.logger != nil {
		c.logger.Warn("initial transport rule cache refresh failed", "err", err)
	}
	go c.refreshLoop(ctx)
	go c.cleanupLoop(ctx)
	go c.runWorker(ctx)
}

func (c *Cache) runWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case batch := <-c.runQueue:
			recordCtx, cancel := context.WithTimeout(context.Background(), runInsertTimeout)
			c.RecordRuns(recordCtx, batch.matches, batch.messageID, batch.queueID)
			cancel()
		}
	}
}

func (c *Cache) refreshLoop(ctx context.Context) {
	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.refresh(ctx); err != nil && c.logger != nil {
				c.logger.Warn("transport rule cache refresh failed", "err", err)
			}
		}
	}
}

func (c *Cache) cleanupLoop(ctx context.Context) {
	c.cleanup(ctx)
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.cleanup(ctx)
		}
	}
}

func (c *Cache) cleanup(ctx context.Context) {
	timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if _, err := c.db.Exec(timeout, `
		DELETE FROM public.mail_flow_rule_runs
		WHERE created_at < now() - make_interval(days => $1)
	`, runRetentionDays); err != nil && c.logger != nil {
		c.logger.Warn("transport rule run cleanup failed", "err", err)
	}
}

func (c *Cache) refresh(ctx context.Context) error {
	timeout, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	rows, err := c.db.Query(timeout, `
		SELECT id, tenant_id::text, name, description, rule_type, enabled, priority,
		       stop_processing, conditions, exceptions, actions, validation_state,
		       unsupported_reason, active_from, active_to, size_bytes, last_executed_at,
		       last_execution_status, COALESCE(created_by::text, ''), COALESCE(updated_by::text, ''),
		       created_at, updated_at
		FROM public.mail_flow_rules
		WHERE enabled AND validation_state IN ('valid', 'warning')
		ORDER BY tenant_id, priority, created_at, id
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	rules := map[string][]mailflow.Rule{}
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			continue
		}
		rules[rule.TenantID] = append(rules[rule.TenantID], rule)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	domainRows, err := c.db.Query(timeout, `
		SELECT lower(domain::text), tenant_id::text
		FROM public.mail_domains
		WHERE status IN ('verified', 'manual')
	`)
	if err != nil {
		return err
	}
	defer domainRows.Close()
	domains := map[string]string{}
	for domainRows.Next() {
		var domain, tenantID string
		if domainRows.Scan(&domain, &tenantID) == nil && domain != "" {
			domains[domain] = tenantID
		}
	}
	if err := domainRows.Err(); err != nil {
		return err
	}
	remoteRows, err := c.db.Query(timeout, `
		SELECT id::text, tenant_id::text, name, pattern::text, is_default, reply_type,
		       allow_auto_replies, allow_auto_forwarding, allow_delivery_reports,
		       allow_non_delivery_reports, allow_meeting_forward, rich_text,
		       mime_charset, non_mime_charset, priority
		FROM public.remote_domains
	`)
	if err != nil {
		return err
	}
	defer remoteRows.Close()
	remote := map[string][]remotedomain.Rule{}
	for remoteRows.Next() {
		var tenantID string
		var rule remotedomain.Rule
		if remoteRows.Scan(&rule.ID, &tenantID, &rule.Name, &rule.Pattern, &rule.IsDefault,
			&rule.ReplyType, &rule.AllowAutoReplies, &rule.AllowAutoForwarding,
			&rule.AllowDeliveryReports, &rule.AllowNonDeliveryReports, &rule.AllowMeetingForward,
			&rule.RichText, &rule.MIMECharset, &rule.NonMIMECharset, &rule.Priority) == nil {
			remote[tenantID] = append(remote[tenantID], rule)
		}
	}
	if err := remoteRows.Err(); err != nil {
		return err
	}
	for tenantID := range rules {
		mailflow.SortRules(rules[tenantID])
	}
	c.mu.Lock()
	c.rules = rules
	c.domains = domains
	c.remote = remote
	c.mu.Unlock()
	return nil
}

type ruleScanner interface {
	Scan(dest ...any) error
}

func scanRule(scanner ruleScanner) (mailflow.Rule, error) {
	var rule mailflow.Rule
	var conditionsJSON, exceptionsJSON, actionsJSON []byte
	var activeFrom, activeTo, lastExecuted *time.Time
	err := scanner.Scan(&rule.ID, &rule.TenantID, &rule.Name, &rule.Description, &rule.RuleType,
		&rule.Enabled, &rule.Priority, &rule.StopProcessing, &conditionsJSON, &exceptionsJSON,
		&actionsJSON, &rule.ValidationState, &rule.UnsupportedReason, &activeFrom, &activeTo,
		&rule.SizeBytes, &lastExecuted, &rule.LastExecutionStatus, &rule.CreatedBy, &rule.UpdatedBy,
		&rule.CreatedAt, &rule.UpdatedAt)
	if err != nil {
		return rule, err
	}
	if err := json.Unmarshal(conditionsJSON, &rule.Conditions); err != nil {
		return rule, err
	}
	if err := json.Unmarshal(exceptionsJSON, &rule.Exceptions); err != nil {
		return rule, err
	}
	if err := json.Unmarshal(actionsJSON, &rule.Actions); err != nil {
		return rule, err
	}
	rule.ActiveFrom = activeFrom
	rule.ActiveTo = activeTo
	rule.LastExecutedAt = lastExecuted
	return rule, nil
}

// RemotePolicy resolves the strictest outbound policy for the external
// recipients of a message. Domains hosted by the same tenant are local and do
// not use a remote-domain rule.
func (c *Cache) RemotePolicy(tenantID string, recipients []string) remotedomain.Effective {
	c.mu.RLock()
	defer c.mu.RUnlock()
	domains := []string{}
	for _, recipient := range recipients {
		domain := emailDomain(recipient)
		if domain == "" || c.domains[domain] == tenantID {
			continue
		}
		domains = append(domains, domain)
	}
	return remotedomain.Merge(c.remote[tenantID], domains)
}

func (c *Cache) RulesForTenant(tenantID string) []mailflow.Rule {
	c.mu.RLock()
	defer c.mu.RUnlock()
	source := c.rules[tenantID]
	if len(source) == 0 {
		return nil
	}
	result := make([]mailflow.Rule, len(source))
	copy(result, source)
	return result
}

// ResolveMessage chooses one tenant for a message. Messages that span local
// domains in more than one tenant are left untouched so one tenant's rules can
// never act on another tenant's recipients.
func (c *Cache) ResolveMessage(from string, recipients []string) (tenantID, direction string, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	senderDomain := emailDomain(from)
	senderTenant := c.domains[senderDomain]
	tenantSet := map[string]bool{}
	for _, recipient := range recipients {
		if tenant := c.domains[emailDomain(recipient)]; tenant != "" {
			tenantSet[tenant] = true
		}
	}
	if len(tenantSet) > 1 {
		return "", "", false
	}
	if len(tenantSet) == 1 {
		for tenant := range tenantSet {
			tenantID = tenant
		}
		if senderTenant == tenantID {
			return tenantID, "internal", true
		}
		return tenantID, "inbound", true
	}
	if senderTenant != "" {
		return senderTenant, "outbound", true
	}
	return "", "", false
}

func (c *Cache) GroupMember(ctx context.Context, tenantID, group, address string) bool {
	group = strings.TrimSpace(group)
	address = strings.ToLower(strings.TrimSpace(address))
	if group == "" || address == "" || !strings.Contains(address, "@") {
		return false
	}
	key := tenantID + "\x00" + strings.ToLower(group) + "\x00" + address
	c.groupMu.Lock()
	if entry, ok := c.groupCache[key]; ok && time.Now().Before(entry.expires) {
		c.groupMu.Unlock()
		return entry.allowed
	}
	c.groupMu.Unlock()
	timeout, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var allowed bool
	err := c.db.QueryRow(timeout, `
		SELECT EXISTS (
			SELECT 1
			FROM public.groups g
			JOIN public.group_members gm ON gm.group_id=g.id
			JOIN public.users u ON u.id=gm.user_id
			WHERE g.tenant_id=$1 AND g.status='active'
			  AND (lower(g.email::text)=lower($2) OR g.id::text=$2)
			  AND lower(u.email::text)=lower($3)
		)
	`, tenantID, group, address).Scan(&allowed)
	if err != nil {
		if c.logger != nil {
			c.logger.Warn("transport rule group lookup failed", "err", err)
		}
		return false
	}
	c.groupMu.Lock()
	if len(c.groupCache) >= groupCacheMax {
		c.groupCache = map[string]groupCacheEntry{}
	}
	c.groupCache[key] = groupCacheEntry{allowed: allowed, expires: time.Now().Add(groupCacheTTL)}
	c.groupMu.Unlock()
	return allowed
}

func (c *Cache) RecordRunsAsync(ctx context.Context, matches []mailflow.Match, messageID, queueID string) {
	if len(matches) == 0 {
		return
	}
	batch := runBatch{matches: append([]mailflow.Match(nil), matches...), messageID: messageID, queueID: queueID}
	select {
	case c.runQueue <- batch:
	default:
		if c.logger != nil {
			c.logger.Warn("transport rule telemetry queue full; dropping run batch", "matches", len(matches))
		}
	}
}

func (c *Cache) RecordRuns(ctx context.Context, matches []mailflow.Match, messageID, queueID string) {
	for _, match := range matches {
		action := match.ActionSummary()
		if len(action) > 500 {
			action = action[:500]
		}
		result := match.Result
		switch result {
		case mailflow.ResultMatched, mailflow.ResultModified, mailflow.ResultRejected,
			mailflow.ResultDiscarded, mailflow.ResultQuarantined, mailflow.ResultLoopGuarded, mailflow.ResultError:
		default:
			result = mailflow.ResultMatched
		}
		_, err := c.db.Exec(ctx, `
			INSERT INTO public.mail_flow_rule_runs
				(id, tenant_id, rule_id, message_id, queue_id, action, result, duration_ms)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, "flr_"+uuid.NewString(), match.Rule.TenantID, match.Rule.ID, truncate(messageID, 500),
			truncate(queueID, 200), action, result, match.Duration.Milliseconds())
		if err != nil {
			if c.logger != nil {
				c.logger.Warn("transport rule run insert failed", "err", err, "rule", match.Rule.ID)
			}
			continue
		}
		_, _ = c.db.Exec(ctx, `
			UPDATE public.mail_flow_rules
			SET last_executed_at=now(), last_execution_status=$2
			WHERE id=$1
		`, match.Rule.ID, result)
	}
}

func emailDomain(address string) string {
	address = strings.ToLower(strings.TrimSpace(address))
	index := strings.LastIndex(address, "@")
	if index < 0 || index == len(address)-1 {
		return ""
	}
	return address[index+1:]
}

func truncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func (c *Cache) String() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return fmt.Sprintf("%d tenants", len(c.rules))
}
