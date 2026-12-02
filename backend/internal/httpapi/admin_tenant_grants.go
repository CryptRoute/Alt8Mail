package httpapi

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

// Cross-organization administration grants.
//
// A grant is written by the organization that is being accessed, never by the
// grantee. It names an existing, active user and either a role from this
// organization, an explicit permission list, or both. The grant is independent
// of the user's home-tenant role, so a member of another customer organization
// can be a helpdesk administrator here without inheriting any local owner
// rights. Only tenant-scoped permissions can be granted; system.* permissions
// remain exclusive to system administrators.

type adminTenantGrant struct {
	UserID      string     `json:"userId"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	RoleID      string     `json:"roleId,omitempty"`
	RoleName    string     `json:"roleName,omitempty"`
	Permissions []string   `json:"permissions"`
	FullAccess  bool       `json:"fullAccess"`
	GrantedBy   string     `json:"grantedBy,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

func (s *Server) adminListTenantGrants(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	if !s.requireMultiTenant(w, "Cross-organization access grants") {
		return
	}
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT u.id::text, u.email::text, u.name, COALESCE(g.role_id::text, ''), COALESCE(r.name, ''),
		       g.permissions, COALESCE(r.permissions, '{}'::text[]), COALESCE(g.granted_by::text, ''),
		       g.expires_at, g.created_at
		FROM admin_tenant_grants g
		JOIN users u ON u.id = g.user_id
		LEFT JOIN admin_roles r ON r.id = g.role_id AND r.tenant_id = g.tenant_id
		WHERE g.tenant_id = $1
		ORDER BY g.created_at DESC, u.email
	`, sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GRANTS", "Could not load cross-organization access")
		return
	}
	defer rows.Close()
	grants := []adminTenantGrant{}
	for rows.Next() {
		var grant adminTenantGrant
		var direct, rolePermissions []string
		var expires *time.Time
		if err := rows.Scan(&grant.UserID, &grant.Email, &grant.Name, &grant.RoleID, &grant.RoleName,
			&direct, &rolePermissions, &grant.GrantedBy, &expires, &grant.CreatedAt); err != nil {
			continue
		}
		grant.ExpiresAt = expires
		grant.Permissions = mergeGrantPermissions(direct, rolePermissions)
		grant.FullAccess = len(grant.Permissions) >= len(tenantAdminPermissionKeys)
		grants = append(grants, grant)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "GRANTS", "Could not load cross-organization access")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"grants": grants, "count": len(grants)})
}

func mergeGrantPermissions(direct, fromRole []string) []string {
	catalog := adminPermissionKeys()
	seen := map[string]bool{}
	result := []string{}
	for _, list := range [][]string{direct, fromRole} {
		for _, key := range list {
			key = strings.TrimSpace(key)
			if key == "" || seen[key] || !catalog[key] || strings.HasPrefix(key, "system.") {
				continue
			}
			seen[key] = true
			result = append(result, key)
		}
	}
	sort.Strings(result)
	return result
}

func (s *Server) adminCreateTenantGrant(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	if !s.requireMultiTenant(w, "Cross-organization access grants") {
		return
	}
	var body struct {
		Email       string   `json:"email"`
		RoleID      string   `json:"roleId"`
		Permissions []string `json:"permissions"`
		FullAccess  bool     `json:"fullAccess"`
		ExpiresAt   string   `json:"expiresAt"`
	}
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if email == "" {
		writeError(w, http.StatusBadRequest, "EMAIL_REQUIRED", "Enter the administrator's work email")
		return
	}
	user, err := s.adminUserByEmail(r.Context(), email)
	if err != nil {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", "No active user account matches that email")
		return
	}
	if user.Status != "active" || user.DeletedAt != nil {
		writeError(w, http.StatusBadRequest, "USER_INACTIVE", "That user account is not active")
		return
	}
	if user.IsSystemAdmin {
		writeError(w, http.StatusBadRequest, "SYSTEM_ADMIN", "System administrators already have access to every organization")
		return
	}
	if user.ID == sess.User.ID {
		writeError(w, http.StatusBadRequest, "SELF_GRANT", "You cannot grant administration access to your own account")
		return
	}
	if user.TenantID == sess.ActiveTenantID {
		writeError(w, http.StatusBadRequest, "SAME_ORGANIZATION", "Use a role assignment for a user in this organization")
		return
	}

	roleID := strings.TrimSpace(body.RoleID)
	if roleID == "full" {
		roleID = ""
		body.FullAccess = true
	}
	var rolePermissions []string
	if roleID != "" {
		if err := s.store.DB.QueryRow(r.Context(), `
			SELECT permissions FROM admin_roles WHERE id = $1 AND tenant_id = $2
		`, roleID, sess.ActiveTenantID).Scan(&rolePermissions); err != nil {
			writeError(w, http.StatusBadRequest, "ROLE_NOT_FOUND", "Choose a role from this organization")
			return
		}
	}
	direct := mergeGrantPermissions(body.Permissions, nil)
	if body.FullAccess {
		direct = append(direct, tenantAdminPermissionKeys...)
		direct = mergeGrantPermissions(direct, nil)
	}
	if len(direct) == 0 && len(rolePermissions) == 0 {
		writeError(w, http.StatusBadRequest, "PERMISSIONS_REQUIRED", "Choose a role or at least one permission")
		return
	}
	var expires *time.Time
	if value := strings.TrimSpace(body.ExpiresAt); value != "" {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			writeError(w, http.StatusBadRequest, "EXPIRY_INVALID", "Choose a valid access expiry")
			return
		}
		if !parsed.After(time.Now().Add(5 * time.Minute)) {
			writeError(w, http.StatusBadRequest, "EXPIRY_INVALID", "Access must expire in the future")
			return
		}
		if parsed.After(time.Now().AddDate(5, 0, 0)) {
			writeError(w, http.StatusBadRequest, "EXPIRY_INVALID", "Access cannot be granted for more than five years")
			return
		}
		expires = &parsed
	}
	if roleID != "" {
		rolePermissions = mergeGrantPermissions(rolePermissions, nil)
	}
	effective := mergeGrantPermissions(direct, rolePermissions)
	if !sess.User.IsSystemAdmin {
		for _, permission := range effective {
			if !sess.can(permission) {
				writeError(w, http.StatusForbidden, "GRANT_ESCALATION", "You cannot grant permissions you do not hold")
				return
			}
		}
	}
	_, err = s.store.DB.Exec(r.Context(), `
		INSERT INTO admin_tenant_grants (user_id, tenant_id, role_id, permissions, granted_by, expires_at)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6)
		ON CONFLICT (user_id, tenant_id) DO UPDATE
		SET role_id = EXCLUDED.role_id, permissions = EXCLUDED.permissions,
		    granted_by = EXCLUDED.granted_by, expires_at = EXCLUDED.expires_at, updated_at = now()
	`, user.ID, sess.ActiveTenantID, roleID, direct, sess.User.ID, expires)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GRANT", "Could not save cross-organization access")
		return
	}
	metadata := map[string]any{
		"tenantId": sess.ActiveTenantID, "email": user.Email, "roleId": roleID,
		"permissions": effective, "fullAccess": body.FullAccess,
	}
	if expires != nil {
		metadata["expiresAt"] = expires.UTC().Format(time.RFC3339)
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.tenant_grant", user.Email, "Granted cross-organization administrator access", metadata)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "email": user.Email, "permissions": effective})
}

func (s *Server) adminDeleteTenantGrant(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	if !s.requireMultiTenant(w, "Cross-organization access grants") {
		return
	}
	userID := strings.TrimSpace(r.PathValue("userId"))
	if userID == "" {
		writeError(w, http.StatusBadRequest, "USER_REQUIRED", "Choose an administrator to revoke")
		return
	}
	var email string
	if err := s.store.DB.QueryRow(r.Context(), `
		SELECT u.email::text FROM admin_tenant_grants g JOIN users u ON u.id = g.user_id
		WHERE g.tenant_id = $1 AND g.user_id = $2
	`, sess.ActiveTenantID, userID).Scan(&email); err != nil {
		writeError(w, http.StatusNotFound, "GRANT_NOT_FOUND", "That cross-organization grant no longer exists")
		return
	}
	tag, err := s.store.DB.Exec(r.Context(), `
		DELETE FROM admin_tenant_grants WHERE tenant_id = $1 AND user_id = $2
	`, sess.ActiveTenantID, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GRANT", "Could not revoke cross-organization access")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "GRANT_NOT_FOUND", "That cross-organization grant no longer exists")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.tenant_grant_revoked", email, "Revoked cross-organization administrator access", map[string]any{"tenantId": sess.ActiveTenantID, "email": email})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
