package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

const maxGroupAliases = 50

func adminPageParams(r *http.Request) (int, int) {
	page, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("page")))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	if limit < 1 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	return page, limit
}

type groupWriteSettings struct {
	Privacy              *string  `json:"privacy"`
	AllowExternalSenders *bool    `json:"allowExternalSenders"`
	SendCopiesToMembers  *bool    `json:"sendCopiesToMembers"`
	Moderated            *bool    `json:"moderated"`
	ModeratorEmail       *string  `json:"moderatorEmail"`
	HiddenFromGAL        *bool    `json:"hiddenFromGal"`
	JoinLeavePolicy      *string  `json:"joinLeavePolicy"`
	Aliases              []string `json:"aliases"`
	OwnerEmails          []string `json:"ownerEmails"`
	MemberEmails         []string `json:"memberEmails"`
}

func normalizeGroupType(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "distribution":
		return "distribution", true
	case "security":
		return "security", true
	case "shared":
		return "shared", true
	case "dynamic":
		return "dynamic", true
	}
	return "", false
}

func normalizeGroupPrivacy(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "private":
		return "private", true
	case "public":
		return "public", true
	}
	return "", false
}

func normalizeGroupJoinPolicy(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "closed":
		return "closed", true
	case "open":
		return "open", true
	case "approval":
		return "approval", true
	}
	return "", false
}

// normalizeGroupAliases removes duplicates, rejects the primary address and
// enforces the per-group alias cap. Callers still check domain ownership and
// global address collisions.
func normalizeGroupAliases(primary string, aliases []string) ([]string, error) {
	primary = strings.ToLower(strings.TrimSpace(primary))
	seen := map[string]bool{}
	if primary != "" {
		seen[primary] = true
	}
	out := make([]string, 0, len(aliases))
	for _, raw := range aliases {
		address := strings.ToLower(strings.TrimSpace(raw))
		if address == "" {
			continue
		}
		if !looksLikeEmail(address) {
			return nil, fmt.Errorf("invalid group alias %q", address)
		}
		if seen[address] {
			continue
		}
		seen[address] = true
		out = append(out, address)
	}
	if len(out) > maxGroupAliases {
		return nil, fmt.Errorf("a group can have at most %d aliases", maxGroupAliases)
	}
	return out, nil
}

func normalizeGroupEmails(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, raw := range values {
		email := normalizeEmailValue(raw)
		if email == "" || seen[email] {
			continue
		}
		seen[email] = true
		out = append(out, email)
	}
	return out
}

// groupUserIDMap resolves every requested email in one query. A missing email
// is returned to the caller instead of producing a partial membership write.
func (s *Server) groupUserIDMap(ctx context.Context, tenantID string, emails []string) (map[string]string, []string, error) {
	emails = normalizeGroupEmails(emails)
	if len(emails) == 0 {
		return map[string]string{}, nil, nil
	}
	rows, err := s.store.DB.Query(ctx, `
		SELECT lower(email::text), id::text
		FROM users
		WHERE tenant_id = $1 AND deleted_at IS NULL
		  AND status = 'active' AND lower(email::text) = ANY($2)
	`, tenantID, emails)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	found := map[string]string{}
	for rows.Next() {
		var email, id string
		if rows.Scan(&email, &id) == nil {
			found[lowerTrim(email)] = id
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	missing := []string{}
	for _, email := range emails {
		if _, ok := found[email]; !ok {
			missing = append(missing, email)
		}
	}
	return found, missing, nil
}

func lowerTrim(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func (s *Server) groupIDMap(ctx context.Context, tenantID string, emails []string) (map[string]string, []string, error) {
	emails = normalizeGroupEmails(emails)
	if len(emails) == 0 {
		return map[string]string{}, nil, nil
	}
	rows, err := s.store.DB.Query(ctx, `
		SELECT lower(email::text), id::text
		FROM groups
		WHERE tenant_id = $1 AND status = 'active' AND lower(email::text) = ANY($2)
	`, tenantID, emails)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	found := map[string]string{}
	for rows.Next() {
		var email, id string
		if rows.Scan(&email, &id) == nil {
			found[lowerTrim(email)] = id
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	missing := []string{}
	for _, email := range emails {
		if _, ok := found[email]; !ok {
			missing = append(missing, email)
		}
	}
	return found, missing, nil
}

func (s *Server) groupNestedDetail(ctx context.Context, tenantID, groupID string) ([]map[string]any, error) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT g.id::text, g.name, g.email::text, g.status, g.group_type,
		       (SELECT count(*) FROM group_members gm WHERE gm.group_id = g.id) AS members,
		       CASE WHEN g.group_type = 'dynamic' THEN (
		         SELECT count(*) FROM users u
		         JOIN tenants t ON t.id = u.tenant_id
		         WHERE u.tenant_id = g.tenant_id AND u.status = 'active' AND u.deleted_at IS NULL
		           AND t.status = 'active' AND public.group_dynamic_matches(u, g.dynamic_filter)
		       ) ELSE -1 END AS dynamic_count
		FROM group_nested_members n
		JOIN groups g ON g.id = n.child_group_id AND g.tenant_id = n.tenant_id
		WHERE n.parent_group_id = $1 AND n.tenant_id = $2
		ORDER BY g.name
	`, groupID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []map[string]any{}
	for rows.Next() {
		var id, name, email, status, groupType string
		var members, dynamicCount int
		if rows.Scan(&id, &name, &email, &status, &groupType, &members, &dynamicCount) == nil {
			item := map[string]any{"id": id, "name": name, "email": email, "status": status, "type": groupType, "members": members}
			if dynamicCount >= 0 {
				item["dynamicCount"] = dynamicCount
			}
			groups = append(groups, item)
		}
	}
	return groups, rows.Err()
}

func (s *Server) groupModeratorID(ctx context.Context, tenantID, email string) (string, error) {
	email = normalizeEmailValue(email)
	if email == "" {
		return "", nil
	}
	user, err := s.workspaceUserByEmail(ctx, tenantID, email)
	if err != nil {
		return "", err
	}
	return user.ID, nil
}

func replaceGroupAliasesTx(ctx context.Context, tx pgx.Tx, tenantID, groupID string, createdBy string, aliases []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM group_email_aliases WHERE group_id = $1 AND tenant_id = $2`, groupID, tenantID); err != nil {
		return err
	}
	for _, address := range aliases {
		if _, err := tx.Exec(ctx, `
			INSERT INTO group_email_aliases (id, tenant_id, group_id, address, created_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid)
		`, newID("galias"), tenantID, groupID, address, createdBy); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) groupAliases(ctx context.Context, tenantID, groupID string) ([]string, error) {
	rows, err := s.store.DB.Query(ctx, `
		SELECT address::text FROM group_email_aliases
		WHERE tenant_id = $1 AND group_id = $2 AND active
		ORDER BY address
	`, tenantID, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	aliases := []string{}
	for rows.Next() {
		var address string
		if rows.Scan(&address) == nil {
			aliases = append(aliases, address)
		}
	}
	return aliases, rows.Err()
}

func (s *Server) groupAddressInUse(ctx context.Context, address string) bool {
	return s.groupAddressInUseExcept(ctx, address, "")
}

func (s *Server) groupAddressInUseExcept(ctx context.Context, address, groupID string) bool {
	var exists bool
	_ = s.store.DB.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM users WHERE lower(email::text) = lower($1))
		    OR EXISTS(SELECT 1 FROM user_aliases WHERE lower(email::text) = lower($1))
		    OR EXISTS(SELECT 1 FROM groups WHERE lower(email::text) = lower($1))
		    OR EXISTS(
		        SELECT 1 FROM group_email_aliases
		        WHERE lower(address::text) = lower($1)
		          AND ($2 = '' OR group_id::text <> $2)
		    )
	`, address, groupID).Scan(&exists)
	return exists
}
