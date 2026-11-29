package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// lockGroupNesting serializes nested-group changes with role-mapping changes
// for one tenant. Both paths take this advisory lock before any group row lock.
func lockGroupNesting(ctx context.Context, tx pgx.Tx, tenantID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "group-nesting:"+tenantID)
	return err
}

func (s *Server) adminAddGroupNested(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		GroupEmail string `json:"groupEmail"`
		GroupID    string `json:"groupId"`
	}
	if err := decodeJSON(w, r, &body, 32*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	ctx := r.Context()
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not add the nested group")
		return
	}
	defer tx.Rollback(ctx)
	if err := lockGroupNesting(ctx, tx, sess.ActiveTenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not add the nested group")
		return
	}
	parent, err := scimGroupByIDTx(ctx, tx, sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "GROUP_NOT_FOUND", "Group not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not load the group")
		return
	}
	if parent.GroupType == "dynamic" {
		writeError(w, http.StatusBadRequest, "NESTED_GROUP", "A dynamic group computes its own membership and cannot contain nested groups")
		return
	}
	if parent.ScimRole != "" {
		writeError(w, http.StatusBadRequest, "ROLE", "A role-mapped security group cannot contain nested groups")
		return
	}
	var childID, childEmail, childStatus string
	err = tx.QueryRow(ctx, `
		SELECT id::text, email::text, status
		FROM groups
		WHERE tenant_id = $1
		  AND (($2 <> '' AND id = NULLIF($2, '')::uuid) OR ($3 <> '' AND lower(email::text) = lower($3)))
	`, sess.ActiveTenantID, strings.TrimSpace(body.GroupID), normalizeEmailValue(body.GroupEmail)).Scan(&childID, &childEmail, &childStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "GROUP", "Choose a group in this organization")
			return
		}
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not resolve the nested group")
		return
	}
	if childStatus != "active" {
		writeError(w, http.StatusBadRequest, "GROUP", "An archived group cannot be nested")
		return
	}
	if childID == parent.ID {
		writeError(w, http.StatusBadRequest, "GROUP_CYCLE", "A group cannot contain itself")
		return
	}
	var cycle bool
	if err := tx.QueryRow(ctx, `
		WITH RECURSIVE descendants AS (
			SELECT child_group_id FROM group_nested_members
			WHERE parent_group_id = $1 AND tenant_id = $2
			UNION
			SELECT n.child_group_id FROM group_nested_members n
			JOIN descendants d ON d.child_group_id = n.parent_group_id
			WHERE n.tenant_id = $2
		)
		SELECT EXISTS(SELECT 1 FROM descendants WHERE child_group_id = $3)
	`, childID, sess.ActiveTenantID, parent.ID).Scan(&cycle); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not validate the group tree")
		return
	}
	if cycle {
		writeError(w, http.StatusBadRequest, "GROUP_CYCLE", "That group would create a loop in the nested tree")
		return
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO group_nested_members (parent_group_id, child_group_id, tenant_id, added_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (parent_group_id, child_group_id) DO NOTHING
	`, parent.ID, childID, sess.ActiveTenantID, sess.User.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not add the nested group")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "GROUP_NESTED", "That group is already nested here")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE groups SET updated_at = now() WHERE id = $1 AND tenant_id = $2`, parent.ID, sess.ActiveTenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not update the group")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not commit the nested group")
		return
	}
	s.recordAdminAudit(ctx, sess, sess.User, "admin.group_nested_added", parent.Email, "Nested group "+childEmail, map[string]any{"groupId": parent.ID, "childGroupId": childID})
	group, _ := s.adminGroupDetail(ctx, parent.ID, sess.ActiveTenantID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "group": group})
}

func (s *Server) adminRemoveGroupNested(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	childID := strings.TrimSpace(r.PathValue("childId"))
	ctx := r.Context()
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not remove the nested group")
		return
	}
	defer tx.Rollback(ctx)
	if err := lockGroupNesting(ctx, tx, sess.ActiveTenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not remove the nested group")
		return
	}
	parent, err := scimGroupByIDTx(ctx, tx, sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "GROUP_NOT_FOUND", "Group not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not load the group")
		return
	}
	if parent.ScimRole != "" {
		writeError(w, http.StatusBadRequest, "ROLE", "A role-mapped security group cannot contain nested groups")
		return
	}
	tag, err := tx.Exec(ctx, `
		DELETE FROM group_nested_members
		WHERE parent_group_id = $1 AND child_group_id = $2 AND tenant_id = $3
	`, parent.ID, childID, sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not remove the nested group")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "GROUP_NESTED", "Nested group not found")
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE groups SET updated_at = now() WHERE id = $1 AND tenant_id = $2`, parent.ID, sess.ActiveTenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not update the group")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_NESTED", "Could not commit the nested group removal")
		return
	}
	s.recordAdminAudit(ctx, sess, sess.User, "admin.group_nested_removed", parent.Email, "Removed nested group "+childID, map[string]any{"groupId": parent.ID, "childGroupId": childID})
	group, _ := s.adminGroupDetail(ctx, parent.ID, sess.ActiveTenantID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "group": group})
}
