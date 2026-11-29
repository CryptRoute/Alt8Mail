package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Server) adminListOrgUnits(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT o.id::text, COALESCE(o.parent_id::text, ''), o.name, o.description, o.path,
		       o.created_at, (SELECT count(*) FROM users u WHERE u.org_unit_id = o.id AND u.deleted_at IS NULL)
		FROM org_units o WHERE o.tenant_id = $1 ORDER BY o.path, o.name
	`, sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ORG_UNITS", "Could not load org units")
		return
	}
	defer rows.Close()
	units := []map[string]any{}
	for rows.Next() {
		var id, parentID, name, description, path string
		var created time.Time
		var users int
		if rows.Scan(&id, &parentID, &name, &description, &path, &created, &users) == nil {
			units = append(units, map[string]any{"id": id, "parentId": parentID, "name": name, "description": description, "path": path, "users": users, "createdAt": formatAdminTime(created)})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"orgUnits": units, "count": len(units)})
}

func (s *Server) adminCreateOrgUnit(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Name        string `json:"name"`
		ParentID    string `json:"parentId"`
		Description string `json:"description"`
	}
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || len([]rune(body.Name)) > 80 {
		writeError(w, http.StatusBadRequest, "NAME", "Org unit name is required and must be under 80 characters")
		return
	}
	path := "/" + slugifyAdmin(body.Name)
	if body.ParentID != "" {
		parent, err := s.adminOrgUnit(r.Context(), body.ParentID, sess.ActiveTenantID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "PARENT", "Parent org unit does not exist")
			return
		}
		if strings.Count(parent["path"].(string), "/") >= 6 {
			writeError(w, http.StatusBadRequest, "DEPTH", "Organization unit nesting is limited to six levels")
			return
		}
		path = strings.TrimRight(parent["path"].(string), "/") + "/" + slugifyAdmin(body.Name)
	}
	var id string
	err := s.store.DB.QueryRow(r.Context(), `
		INSERT INTO org_units (tenant_id, parent_id, name, description, path)
		VALUES ($1, NULLIF($2, '')::uuid, $3, $4, $5) RETURNING id::text
	`, sess.ActiveTenantID, body.ParentID, body.Name, truncate(strings.TrimSpace(body.Description), 400), path).Scan(&id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "ORG_UNIT_EXISTS", "An org unit with that name already exists at this level")
		} else {
			writeError(w, http.StatusInternalServerError, "ORG_UNIT", "Could not create org unit")
		}
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.org_unit_created", body.Name, "Created org unit", map[string]any{"orgUnitId": id, "path": path})
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "orgUnit": map[string]any{"id": id, "parentId": body.ParentID, "name": body.Name, "description": body.Description, "path": path, "users": 0}})
}

func (s *Server) adminUpdateOrgUnit(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	unit, err := s.adminOrgUnit(r.Context(), r.PathValue("id"), sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusNotFound, "ORG_UNIT_NOT_FOUND", "Org unit not found")
		return
	}
	var body struct {
		Name        *string `json:"name"`
		ParentID    *string `json:"parentId"`
		Description *string `json:"description"`
	}
	if err := decodeJSON(w, r, &body, 64*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	name := unit["name"].(string)
	parentID := unit["parentId"].(string)
	description := unit["description"].(string)
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		name = truncate(strings.TrimSpace(*body.Name), 80)
	}
	if body.Description != nil {
		description = truncate(strings.TrimSpace(*body.Description), 400)
	}
	if body.ParentID != nil {
		parentID = *body.ParentID
		if parentID == unit["id"].(string) {
			writeError(w, http.StatusBadRequest, "CYCLE", "An org unit cannot be its own parent")
			return
		}
		if parentID != "" {
			parent, err := s.adminOrgUnit(r.Context(), parentID, sess.ActiveTenantID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "PARENT", "Parent org unit does not exist")
				return
			}
			if strings.HasPrefix(parent["path"].(string)+"/", unit["path"].(string)+"/") {
				writeError(w, http.StatusBadRequest, "CYCLE", "An org unit cannot be moved inside its own descendant")
				return
			}
		}
	}
	path := "/" + slugifyAdmin(name)
	if parentID != "" {
		parent, _ := s.adminOrgUnit(r.Context(), parentID, sess.ActiveTenantID)
		path = strings.TrimRight(parent["path"].(string), "/") + "/" + slugifyAdmin(name)
	}
	oldPath := unit["path"].(string)
	tx, err := s.store.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ORG_UNIT", "Could not update org unit")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(), `UPDATE org_units SET parent_id = NULLIF($2, '')::uuid, name = $3, description = $4, path = $5, updated_at = now() WHERE id = $1`, unit["id"], parentID, name, description, path); err != nil {
		writeError(w, http.StatusInternalServerError, "ORG_UNIT", "Could not update org unit")
		return
	}
	// Keep descendant paths consistent after a rename or move.
	_, _ = tx.Exec(r.Context(), `
		UPDATE org_units SET path = $2 || substring(path FROM length($1) + 1), updated_at = now()
		WHERE tenant_id = $3 AND path LIKE $1 || '/%'
	`, oldPath, path, sess.ActiveTenantID)
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "ORG_UNIT", "Could not commit org unit update")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.org_unit_updated", name, "Updated org unit", map[string]any{"orgUnitId": unit["id"], "path": path})
	updated, _ := s.adminOrgUnit(r.Context(), unit["id"].(string), sess.ActiveTenantID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "orgUnit": updated})
}

func (s *Server) adminDeleteOrgUnit(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	unit, err := s.adminOrgUnit(r.Context(), r.PathValue("id"), sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusNotFound, "ORG_UNIT_NOT_FOUND", "Org unit not found")
		return
	}
	var childCount, userCount int
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM org_units WHERE parent_id = $1`, unit["id"]).Scan(&childCount)
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM users WHERE org_unit_id = $1 AND deleted_at IS NULL`, unit["id"]).Scan(&userCount)
	if childCount > 0 || userCount > 0 {
		writeError(w, http.StatusConflict, "ORG_UNIT_IN_USE", "Move child units and users before deleting this org unit")
		return
	}
	_, _ = s.store.DB.Exec(r.Context(), `DELETE FROM org_units WHERE id = $1 AND tenant_id = $2`, unit["id"], sess.ActiveTenantID)
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.org_unit_deleted", unit["name"].(string), "Deleted org unit", map[string]any{"orgUnitId": unit["id"]})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminOrgUnit(ctx context.Context, id, tenantID string) (map[string]any, error) {
	var unitID, parentID, name, description, path string
	var created time.Time
	var users int
	err := s.store.DB.QueryRow(ctx, `
		SELECT o.id::text, COALESCE(o.parent_id::text, ''), o.name, o.description, o.path, o.created_at,
		       (SELECT count(*) FROM users u WHERE u.org_unit_id = o.id AND u.deleted_at IS NULL)
		FROM org_units o WHERE o.id = $1 AND o.tenant_id = $2
	`, id, tenantID).Scan(&unitID, &parentID, &name, &description, &path, &created, &users)
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": unitID, "parentId": parentID, "name": name, "description": description, "path": path, "users": users, "createdAt": formatAdminTime(created)}, nil
}

func (s *Server) adminListGroups(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	groupType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	page, limit := adminPageParams(r)
	offset := (page - 1) * limit

	var total int
	if err := s.store.DB.QueryRow(r.Context(), `
		SELECT count(*) FROM groups g
		WHERE g.tenant_id = $1
		  AND ($2 = '' OR g.name ILIKE $3 OR g.email::text ILIKE $3 OR g.description ILIKE $3)
		  AND ($4 = '' OR g.group_type = $4)
		  AND ($5 = '' OR g.status = $5)
	`, sess.ActiveTenantID, query, "%"+query+"%", groupType, status).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUPS", "Could not load groups")
		return
	}

	rows, err := s.store.DB.Query(r.Context(), `
		SELECT g.id::text, g.name, g.email::text, g.description, g.group_type, g.status,
		       g.privacy, g.hidden_from_gal, g.created_at,
		       (SELECT count(*) FROM group_members gm WHERE gm.group_id = g.id) AS members,
		       (SELECT count(*) FROM group_members gm WHERE gm.group_id = g.id AND gm.member_role = 'owner') AS owners,
		       (SELECT count(*) FROM group_email_aliases ga WHERE ga.group_id = g.id AND ga.active) AS aliases,
		       (SELECT count(*) FROM group_nested_members gn WHERE gn.parent_group_id = g.id) AS nested
		FROM groups g
		WHERE g.tenant_id = $1
		  AND ($2 = '' OR g.name ILIKE $3 OR g.email::text ILIKE $3 OR g.description ILIKE $3)
		  AND ($4 = '' OR g.group_type = $4)
		  AND ($5 = '' OR g.status = $5)
		ORDER BY g.name
		LIMIT $6 OFFSET $7
	`, sess.ActiveTenantID, query, "%"+query+"%", groupType, status, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUPS", "Could not load groups")
		return
	}
	defer rows.Close()
	groups := []map[string]any{}
	for rows.Next() {
		var id, name, email, description, groupType, groupStatus, privacy string
		var hiddenFromGAL bool
		var created time.Time
		var members, owners, aliases, nested int
		if rows.Scan(&id, &name, &email, &description, &groupType, &groupStatus, &privacy,
			&hiddenFromGAL, &created, &members, &owners, &aliases, &nested) == nil {
			groups = append(groups, map[string]any{
				"id": id, "name": name, "email": email, "description": description,
				"type": groupType, "status": groupStatus, "privacy": privacy,
				"hiddenFromGal": hiddenFromGAL, "members": members, "owners": owners,
				"aliases": aliases, "nested": nested, "createdAt": formatAdminTime(created),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups, "count": len(groups), "total": total, "page": page, "limit": limit})
}

func (s *Server) adminCreateGroup(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Name                 string          `json:"name"`
		Email                string          `json:"email"`
		Description          string          `json:"description"`
		Type                 string          `json:"type"`
		Privacy              string          `json:"privacy"`
		AllowExternalSenders bool            `json:"allowExternalSenders"`
		SendCopiesToMembers  bool            `json:"sendCopiesToMembers"`
		Moderated            bool            `json:"moderated"`
		ModeratorEmail       string          `json:"moderatorEmail"`
		HiddenFromGAL        bool            `json:"hiddenFromGal"`
		JoinLeavePolicy      string          `json:"joinLeavePolicy"`
		Aliases              []string        `json:"aliases"`
		OwnerEmails          []string        `json:"ownerEmails"`
		MemberEmails         []string        `json:"memberEmails"`
		NestedGroupEmails    []string        `json:"nestedGroupEmails"`
		DynamicFilter        json.RawMessage `json:"dynamicFilter"`
	}
	if err := decodeJSON(w, r, &body, 128*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	if body.Name == "" || !looksLikeEmail(body.Email) {
		writeError(w, http.StatusBadRequest, "GROUP", "Group name and a valid group email are required")
		return
	}
	groupType, ok := normalizeGroupType(body.Type)
	if !ok {
		writeError(w, http.StatusBadRequest, "TYPE", "Invalid group type")
		return
	}
	var dynamicFilter groupDynamicFilter
	dynamicFilterJSON := []byte("{}")
	if groupType == "dynamic" {
		var filterErr error
		dynamicFilter, dynamicFilterJSON, filterErr = normalizeGroupDynamicFilter(body.DynamicFilter, true)
		if filterErr != nil {
			writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", filterErr.Error())
			return
		}
	} else if len(body.DynamicFilter) > 0 {
		writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", "Dynamic membership is only available for dynamic distribution groups")
		return
	}
	privacy, ok := normalizeGroupPrivacy(body.Privacy)
	if !ok {
		writeError(w, http.StatusBadRequest, "PRIVACY", "Group privacy must be public or private")
		return
	}
	joinPolicy, ok := normalizeGroupJoinPolicy(body.JoinLeavePolicy)
	if !ok {
		writeError(w, http.StatusBadRequest, "JOIN_POLICY", "Join policy must be closed, open or approval")
		return
	}
	aliases, err := normalizeGroupAliases(body.Email, body.Aliases)
	if err != nil {
		writeError(w, http.StatusBadRequest, "ALIAS", err.Error())
		return
	}
	if _, groupDomain := splitEmail(body.Email); !s.adminDomainVerified(r.Context(), sess.ActiveTenantID, groupDomain) {
		writeError(w, http.StatusBadRequest, "GROUP", "Group email must use a verified organization domain")
		return
	}
	for _, address := range aliases {
		_, aliasDomain := splitEmail(address)
		if !s.adminDomainVerified(r.Context(), sess.ActiveTenantID, aliasDomain) {
			writeError(w, http.StatusBadRequest, "ALIAS", "Alias "+address+" must use a verified organization domain")
			return
		}
	}
	if s.groupAddressInUse(r.Context(), body.Email) {
		writeError(w, http.StatusConflict, "ADDRESS_EXISTS", "That address is already in use")
		return
	}
	for _, address := range aliases {
		if s.groupAddressInUse(r.Context(), address) {
			writeError(w, http.StatusConflict, "ADDRESS_EXISTS", "Alias "+address+" is already in use")
			return
		}
	}

	moderatorID := ""
	if body.Moderated {
		moderatorEmail := strings.TrimSpace(body.ModeratorEmail)
		if moderatorEmail == "" {
			moderatorEmail = sess.User.Email
		}
		moderatorID, err = s.groupModeratorID(r.Context(), sess.ActiveTenantID, moderatorEmail)
		if err != nil {
			writeError(w, http.StatusBadRequest, "MODERATOR", "Choose an active moderator in this organization")
			return
		}
	}

	ownerEmails := normalizeGroupEmails(body.OwnerEmails)
	if len(ownerEmails) == 0 {
		ownerEmails = []string{normalizeEmailValue(sess.User.Email)}
	}
	memberEmails := normalizeGroupEmails(body.MemberEmails)
	if groupType == "dynamic" && len(memberEmails) > 0 {
		writeError(w, http.StatusBadRequest, "MEMBER", "Dynamic group membership is computed; remove static members")
		return
	}
	allEmails := append(append([]string{}, ownerEmails...), memberEmails...)
	userIDs, missing, err := s.groupUserIDMap(r.Context(), sess.ActiveTenantID, allEmails)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not resolve group members")
		return
	}
	if len(missing) > 0 {
		writeError(w, http.StatusBadRequest, "MEMBER", "These users are not active members of this organization: "+strings.Join(missing, ", "))
		return
	}
	nestedEmails := normalizeGroupEmails(body.NestedGroupEmails)
	if groupType == "dynamic" && len(nestedEmails) > 0 {
		writeError(w, http.StatusBadRequest, "NESTED_GROUP", "A dynamic group cannot contain nested groups")
		return
	}
	nestedIDs, missingNested, err := s.groupIDMap(r.Context(), sess.ActiveTenantID, nestedEmails)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not resolve nested groups")
		return
	}
	if len(missingNested) > 0 {
		writeError(w, http.StatusBadRequest, "NESTED_GROUP", "These groups are not active in this organization: "+strings.Join(missingNested, ", "))
		return
	}

	ctx := r.Context()
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not create group")
		return
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO groups (tenant_id, name, email, description, group_type, status,
		                    privacy, allow_external_senders, send_copies_to_members,
		                    moderated, moderator_user_id, hidden_from_gal, join_leave_policy,
		                    dynamic_filter, created_by)
		VALUES ($1,$2,$3,$4,$5,'active',$6,$7,$8,$9,NULLIF($10,'')::uuid,$11,$12,$13::jsonb,$14)
		RETURNING id::text
	`, sess.ActiveTenantID, truncate(body.Name, 100), body.Email,
		truncate(strings.TrimSpace(body.Description), 500), groupType, privacy,
		body.AllowExternalSenders, body.SendCopiesToMembers, body.Moderated,
		moderatorID, body.HiddenFromGAL, joinPolicy, string(dynamicFilterJSON), sess.User.ID).Scan(&id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "GROUP_EXISTS", "That group email is already in use")
		} else {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not create group")
		}
		return
	}
	if err := replaceGroupAliasesTx(ctx, tx, sess.ActiveTenantID, id, sess.User.ID, aliases); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "ADDRESS_EXISTS", "One of those aliases is already in use")
		} else {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not save group aliases")
		}
		return
	}
	for _, email := range nestedEmails {
		if _, err := tx.Exec(ctx, `
			INSERT INTO group_nested_members (parent_group_id, child_group_id, tenant_id, added_by)
			VALUES ($1,$2,$3,$4)
			ON CONFLICT (parent_group_id,child_group_id) DO NOTHING
		`, id, nestedIDs[email], sess.ActiveTenantID, sess.User.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not add nested groups")
			return
		}
	}
	for _, email := range ownerEmails {
		if _, err := tx.Exec(ctx, `
			INSERT INTO group_members (group_id, user_id, member_role, added_by)
			VALUES ($1,$2,'owner',$3)
			ON CONFLICT (group_id,user_id) DO UPDATE SET member_role='owner'
		`, id, userIDs[email], sess.User.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not add group owners")
			return
		}
	}
	for _, email := range memberEmails {
		if _, err := tx.Exec(ctx, `
			INSERT INTO group_members (group_id, user_id, member_role, added_by)
			VALUES ($1,$2,'member',$3)
			ON CONFLICT (group_id,user_id) DO NOTHING
		`, id, userIDs[email], sess.User.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not add group members")
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not commit group")
		return
	}
	s.recordAdminAudit(ctx, sess, sess.User, "admin.group_created", body.Email, "Created group", map[string]any{
		"groupId": id, "type": groupType, "privacy": privacy, "aliases": len(aliases),
		"owners": len(ownerEmails), "members": len(memberEmails), "nested": len(nestedEmails),
		"dynamicConditions": len(dynamicFilter.Conditions),
	})
	group, _ := s.adminGroupDetail(ctx, id, sess.ActiveTenantID)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "group": group})
}

func (s *Server) adminGetGroup(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	group, err := s.adminGroupDetail(r.Context(), r.PathValue("id"), sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusNotFound, "GROUP_NOT_FOUND", "Group not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group": group})
}

func (s *Server) adminUpdateGroup(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Name                 *string         `json:"name"`
		Email                *string         `json:"email"`
		Description          *string         `json:"description"`
		Type                 *string         `json:"type"`
		Status               *string         `json:"status"`
		ScimRole             *string         `json:"scimRole"`
		Privacy              *string         `json:"privacy"`
		AllowExternalSenders *bool           `json:"allowExternalSenders"`
		SendCopiesToMembers  *bool           `json:"sendCopiesToMembers"`
		Moderated            *bool           `json:"moderated"`
		ModeratorEmail       *string         `json:"moderatorEmail"`
		HiddenFromGAL        *bool           `json:"hiddenFromGal"`
		JoinLeavePolicy      *string         `json:"joinLeavePolicy"`
		Aliases              *[]string       `json:"aliases"`
		DynamicFilter        json.RawMessage `json:"dynamicFilter"`
	}
	if err := decodeJSON(w, r, &body, 128*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	ctx := r.Context()
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not update group")
		return
	}
	defer tx.Rollback(ctx)
	// A role mapping and nested-group changes exclude each other. Acquire the
	// tenant nesting lock before the group row lock so the two operations cannot
	// deadlock on opposite lock orders.
	if body.ScimRole != nil {
		if err := lockGroupNesting(ctx, tx, sess.ActiveTenantID); err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not update group")
			return
		}
	}
	// Lock the group before reading its mapping or writing anything: concurrent
	// membership changes must serialize against mapping/status updates.
	existing, err := scimGroupByIDTx(ctx, tx, sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "GROUP_NOT_FOUND", "Group not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not update group")
		return
	}
	name := existing.Name
	email := existing.Email
	description := existing.Description
	groupType := existing.GroupType
	status := existing.Status
	scimRole := existing.ScimRole
	var privacy, joinPolicy, moderatorEmail, moderatorID string
	var allowExternalSenders, sendCopiesToMembers, moderated, hiddenFromGAL bool
	var existingDynamicFilter []byte
	if err := tx.QueryRow(ctx, `
		SELECT g.privacy, g.allow_external_senders, g.send_copies_to_members,
		       g.moderated, COALESCE(g.moderator_user_id::text, ''), COALESCE(m.email::text, ''),
		       g.hidden_from_gal, g.join_leave_policy, g.dynamic_filter
		FROM groups g
		LEFT JOIN users m ON m.id = g.moderator_user_id AND m.tenant_id = g.tenant_id
		WHERE g.id = $1 AND g.tenant_id = $2
	`, existing.ID, sess.ActiveTenantID).Scan(&privacy, &allowExternalSenders, &sendCopiesToMembers,
		&moderated, &moderatorID, &moderatorEmail, &hiddenFromGAL, &joinPolicy, &existingDynamicFilter); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not load group settings")
		return
	}
	replaceAliases := false
	var aliasesToWrite []string
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		name = truncate(strings.TrimSpace(*body.Name), 100)
	}
	if body.Email != nil {
		email = strings.ToLower(strings.TrimSpace(*body.Email))
		_, groupDomain := splitEmail(email)
		if !s.adminDomainVerified(ctx, sess.ActiveTenantID, groupDomain) {
			writeError(w, http.StatusBadRequest, "EMAIL", "Group email must use a verified organization domain")
			return
		}
		if email != existing.Email && s.groupAddressInUseExcept(ctx, email, existing.ID) {
			writeError(w, http.StatusConflict, "ADDRESS_EXISTS", "That address is already in use")
			return
		}
	}
	if body.Description != nil {
		description = truncate(strings.TrimSpace(*body.Description), 500)
	}
	if body.Type != nil {
		normalized, ok := normalizeGroupType(*body.Type)
		if !ok {
			writeError(w, http.StatusBadRequest, "TYPE", "Invalid group type")
			return
		}
		groupType = normalized
	}
	var dynamicFilter groupDynamicFilter
	dynamicFilterJSON := existingDynamicFilter
	if body.DynamicFilter != nil {
		if groupType != "dynamic" {
			writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", "Dynamic membership is only available for dynamic distribution groups")
			return
		}
		var filterErr error
		dynamicFilter, dynamicFilterJSON, filterErr = normalizeGroupDynamicFilter(body.DynamicFilter, true)
		if filterErr != nil {
			writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", filterErr.Error())
			return
		}
	} else if groupType == "dynamic" {
		var filterErr error
		dynamicFilter, _, filterErr = normalizeGroupDynamicFilter(existingDynamicFilter, true)
		if filterErr != nil {
			writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", filterErr.Error())
			return
		}
	}
	if groupType == "dynamic" && existing.GroupType != "dynamic" {
		var regularMembers, nestedChildren int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM group_members WHERE group_id = $1 AND member_role = 'member'`, existing.ID).Scan(&regularMembers); err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not validate dynamic group membership")
			return
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM group_nested_members WHERE parent_group_id = $1 AND tenant_id = $2`, existing.ID, sess.ActiveTenantID).Scan(&nestedChildren); err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not validate dynamic group membership")
			return
		}
		if regularMembers > 0 || nestedChildren > 0 {
			writeError(w, http.StatusBadRequest, "DYNAMIC_FILTER", "Remove static members and nested groups before converting this group to dynamic")
			return
		}
	}
	if body.Status != nil {
		if *body.Status != "active" && *body.Status != "archived" {
			writeError(w, http.StatusBadRequest, "STATUS", "Invalid group status")
			return
		}
		status = *body.Status
	}
	if body.ScimRole != nil {
		normalized, ok := normalizeAdminSCIMRole(*body.ScimRole)
		if !ok {
			// owner is deliberately not mappable: the local role map may only
			// assign admin, member or readonly.
			writeError(w, http.StatusBadRequest, "ROLE", "Group role mapping must be blank, admin, member or readonly")
			return
		}
		scimRole = normalized
	}
	if body.Privacy != nil {
		normalized, ok := normalizeGroupPrivacy(*body.Privacy)
		if !ok {
			writeError(w, http.StatusBadRequest, "PRIVACY", "Group privacy must be public or private")
			return
		}
		privacy = normalized
	}
	if body.JoinLeavePolicy != nil {
		normalized, ok := normalizeGroupJoinPolicy(*body.JoinLeavePolicy)
		if !ok {
			writeError(w, http.StatusBadRequest, "JOIN_POLICY", "Join policy must be closed, open or approval")
			return
		}
		joinPolicy = normalized
	}
	if body.AllowExternalSenders != nil {
		allowExternalSenders = *body.AllowExternalSenders
	}
	if body.SendCopiesToMembers != nil {
		sendCopiesToMembers = *body.SendCopiesToMembers
	}
	if body.HiddenFromGAL != nil {
		hiddenFromGAL = *body.HiddenFromGAL
	}
	if body.Moderated != nil || body.ModeratorEmail != nil {
		if body.Moderated != nil {
			moderated = *body.Moderated
		}
		if body.ModeratorEmail != nil {
			moderatorEmail = normalizeEmailValue(*body.ModeratorEmail)
		}
		if moderated {
			if moderatorEmail == "" {
				moderatorEmail = normalizeEmailValue(sess.User.Email)
			}
			resolved, resolveErr := s.groupModeratorID(ctx, sess.ActiveTenantID, moderatorEmail)
			if resolveErr != nil {
				writeError(w, http.StatusBadRequest, "MODERATOR", "Choose an active moderator in this organization")
				return
			}
			moderatorID = resolved
			moderatorEmail = normalizeEmailValue(moderatorEmail)
		} else {
			moderatorID = ""
			moderatorEmail = ""
		}
	}
	if body.Aliases != nil {
		normalized, aliasErr := normalizeGroupAliases(email, *body.Aliases)
		if aliasErr != nil {
			writeError(w, http.StatusBadRequest, "ALIAS", aliasErr.Error())
			return
		}
		for _, address := range normalized {
			_, aliasDomain := splitEmail(address)
			if !s.adminDomainVerified(ctx, sess.ActiveTenantID, aliasDomain) {
				writeError(w, http.StatusBadRequest, "ALIAS", "Alias "+address+" must use a verified organization domain")
				return
			}
			if s.groupAddressInUseExcept(ctx, address, existing.ID) {
				writeError(w, http.StatusConflict, "ADDRESS_EXISTS", "Alias "+address+" is already in use")
				return
			}
		}
		aliasesToWrite = normalized
		replaceAliases = true
	}
	// Role mappings are only meaningful on security groups. Clearing a stale
	// mapping is always allowed so a type change can be completed safely.
	if scimRole != "" && groupType != "security" {
		writeError(w, http.StatusBadRequest, "ROLE", "Group role mapping is only available for security groups")
		return
	}
	if scimRole != "" && scimRole != existing.ScimRole {
		var nested int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM group_nested_members WHERE parent_group_id = $1 AND tenant_id = $2`, existing.ID, sess.ActiveTenantID).Scan(&nested); err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not validate group nesting")
			return
		}
		if nested > 0 {
			writeError(w, http.StatusBadRequest, "ROLE", "Remove nested groups before mapping this group to an administrator role")
			return
		}
	}
	mappingChanged := body.ScimRole != nil && scimRole != existing.ScimRole
	statusChanged := status != existing.Status
	typeChanged := groupType != existing.GroupType
	// C1: changing a role mapping, or archiving/reactivating a mapped group, can
	// grant or remove tenant-wide roles. groups.manage alone must not reach that.
	if (mappingChanged || (existing.ScimRole != "" && (statusChanged || typeChanged))) && !sess.can("roles.manage") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only an administrator with role management permission can change a group role mapping or a mapped group's status")
		return
	}

	sets := []string{}
	args := []any{existing.ID, sess.ActiveTenantID}
	addSet := func(column string, value any) {
		args = append(args, value)
		sets = append(sets, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	if name != existing.Name {
		addSet("name", name)
	}
	if email != existing.Email {
		addSet("email", email)
	}
	if description != existing.Description {
		addSet("description", description)
	}
	if groupType != existing.GroupType {
		addSet("group_type", groupType)
	}
	if status != existing.Status {
		addSet("status", status)
	}
	if scimRole != existing.ScimRole {
		addSet("scim_role", scimRole)
	}
	if body.Privacy != nil {
		addSet("privacy", privacy)
	}
	if body.AllowExternalSenders != nil {
		addSet("allow_external_senders", allowExternalSenders)
	}
	if body.SendCopiesToMembers != nil {
		addSet("send_copies_to_members", sendCopiesToMembers)
	}
	if body.HiddenFromGAL != nil {
		addSet("hidden_from_gal", hiddenFromGAL)
	}
	if body.JoinLeavePolicy != nil {
		addSet("join_leave_policy", joinPolicy)
	}
	if body.DynamicFilter != nil {
		args = append(args, string(dynamicFilterJSON))
		sets = append(sets, fmt.Sprintf("dynamic_filter = $%d::jsonb", len(args)))
	}
	if body.Moderated != nil || body.ModeratorEmail != nil {
		addSet("moderated", moderated)
		args = append(args, moderatorID)
		sets = append(sets, fmt.Sprintf("moderator_user_id = NULLIF($%d,'')::uuid", len(args)))
	}
	if len(sets) > 0 {
		sets = append(sets, "updated_at = now()")
		tag, execErr := tx.Exec(ctx, `UPDATE groups SET `+strings.Join(sets, ", ")+` WHERE id = $1 AND tenant_id = $2`, args...)
		if execErr != nil || tag.RowsAffected() == 0 {
			if execErr != nil && isUniqueViolation(execErr) {
				writeError(w, http.StatusConflict, "ADDRESS_EXISTS", "That address is already in use")
			} else {
				writeError(w, http.StatusConflict, "GROUP", "Could not update group; email may already be in use")
			}
			return
		}
	}
	if replaceAliases {
		if err := replaceGroupAliasesTx(ctx, tx, sess.ActiveTenantID, existing.ID, sess.User.ID, aliasesToWrite); err != nil {
			if isUniqueViolation(err) {
				writeError(w, http.StatusConflict, "ADDRESS_EXISTS", "One of those aliases is already in use")
			} else {
				writeError(w, http.StatusInternalServerError, "GROUP", "Could not save group aliases")
			}
			return
		}
	}
	var roleChanges []scimRoleChange
	if mappingChanged || statusChanged || typeChanged {
		// Any of these can change the role every member should hold; recompute
		// them under the same group lock.
		memberIDs, memberErr := scimGroupMemberIDsTx(ctx, tx, existing.ID)
		if memberErr != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not update group membership roles")
			return
		}
		roleChanges, err = s.scimRecomputeRolesTx(ctx, tx, sess.ActiveTenantID, memberIDs)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP", "Could not update group membership roles")
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not commit group update")
		return
	}
	s.recordAdminAudit(ctx, sess, sess.User, "admin.group_updated", email, "Updated group", map[string]any{"groupId": existing.ID})
	if body.DynamicFilter != nil {
		s.recordAdminAudit(ctx, sess, sess.User, "admin.group_dynamic_filter_updated", email, "Updated dynamic membership", map[string]any{
			"groupId": existing.ID, "conditions": len(dynamicFilter.Conditions), "match": dynamicFilter.Match,
		})
	}
	if mappingChanged {
		detail := "Cleared group role mapping"
		if scimRole != "" {
			detail = "Mapped group to the " + scimRole + " role"
		}
		s.recordAdminAudit(ctx, sess, sess.User, "admin.group_role_mapping_updated", email, detail, map[string]any{
			"groupId": existing.ID, "oldScimRole": existing.ScimRole, "scimRole": scimRole,
		})
	}
	s.adminAuditRoleChanges(ctx, sess, roleChanges)
	updated, _ := s.adminGroupDetail(ctx, existing.ID, sess.ActiveTenantID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "group": updated})
}

// normalizeAdminSCIMRole validates the local group→role mapping value. The
// owner role is intentionally not accepted: SCIM/mapping must never grant it.
func normalizeAdminSCIMRole(value string) (string, bool) {
	switch strings.TrimSpace(value) {
	case "", "admin", "member", "readonly":
		return strings.TrimSpace(value), true
	}
	return "", false
}

func (s *Server) adminDeleteGroup(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	ctx := r.Context()
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not delete group")
		return
	}
	defer tx.Rollback(ctx)
	existing, err := scimGroupByIDTx(ctx, tx, sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "GROUP_NOT_FOUND", "Group not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not delete group")
		return
	}
	if existing.ScimRole != "" && !sess.can("roles.manage") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only an administrator with role management permission can delete a group with a role mapping")
		return
	}
	formerMembers, err := scimGroupMemberIDsTx(ctx, tx, existing.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not delete group")
		return
	}
	if _, err := tx.Exec(ctx, `DELETE FROM groups WHERE id = $1 AND tenant_id = $2`, existing.ID, sess.ActiveTenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not delete group")
		return
	}
	roleChanges, err := s.scimRecomputeRolesTx(ctx, tx, sess.ActiveTenantID, formerMembers)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not delete group")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP", "Could not commit group deletion")
		return
	}
	s.recordAdminAudit(ctx, sess, sess.User, "admin.group_deleted", existing.Email, "Deleted group", map[string]any{"groupId": existing.ID})
	s.adminAuditRoleChanges(ctx, sess, roleChanges)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminAddGroupMember(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		UserID     string `json:"userId"`
		MemberRole string `json:"memberRole"`
	}
	if err := decodeJSON(w, r, &body, 32*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	if body.MemberRole == "" {
		body.MemberRole = "member"
	}
	if body.MemberRole != "member" && body.MemberRole != "owner" {
		writeError(w, http.StatusBadRequest, "MEMBER_ROLE", "Member role must be member or owner")
		return
	}
	ctx := r.Context()
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not add group member")
		return
	}
	defer tx.Rollback(ctx)
	existing, err := scimGroupByIDTx(ctx, tx, sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "GROUP_NOT_FOUND", "Group not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not add group member")
		return
	}
	// C1: membership of a mapped group is a role grant, so groups.manage alone
	// cannot reach it.
	if existing.ScimRole != "" && !sess.can("roles.manage") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only an administrator with role management permission can change membership of a group with a role mapping")
		return
	}
	if existing.GroupType == "dynamic" && body.MemberRole != "owner" {
		writeError(w, http.StatusBadRequest, "MEMBER", "Dynamic group membership is computed; only owners can be added")
		return
	}
	var userEmail string
	if err := tx.QueryRow(ctx, `
		SELECT email::text FROM users
		WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL
	`, body.UserID, sess.ActiveTenantID).Scan(&userEmail); err != nil {
		writeError(w, http.StatusBadRequest, "USER", "User does not belong to this organization")
		return
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO group_members (group_id, user_id, member_role, added_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (group_id, user_id) DO UPDATE SET member_role = EXCLUDED.member_role
	`, existing.ID, body.UserID, body.MemberRole, sess.User.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not add group member")
		return
	}
	// Membership is resource state; keep the SCIM lastModified/version fresh.
	if _, err := tx.Exec(ctx, `UPDATE groups SET updated_at = now() WHERE id = $1 AND tenant_id = $2`, existing.ID, sess.ActiveTenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not add group member")
		return
	}
	roleChanges, err := s.scimRecomputeRolesTx(ctx, tx, sess.ActiveTenantID, []string{body.UserID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not update group member roles")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not commit group member")
		return
	}
	s.recordAdminAudit(ctx, sess, sess.User, "admin.group_member_added", existing.Email, "Added "+userEmail+" to group", map[string]any{"groupId": existing.ID, "userId": body.UserID})
	s.adminAuditRoleChanges(ctx, sess, roleChanges)
	updated, _ := s.adminGroupDetail(ctx, existing.ID, sess.ActiveTenantID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "group": updated})
}

func (s *Server) adminRemoveGroupMember(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	userID := r.PathValue("userId")
	if _, err := uuid.Parse(userID); err != nil {
		writeError(w, http.StatusBadRequest, "USER", "Invalid user id")
		return
	}
	ctx := r.Context()
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not remove group member")
		return
	}
	defer tx.Rollback(ctx)
	existing, err := scimGroupByIDTx(ctx, tx, sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "GROUP_NOT_FOUND", "Group not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not remove group member")
		return
	}
	if existing.ScimRole != "" && !sess.can("roles.manage") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only an administrator with role management permission can change membership of a group with a role mapping")
		return
	}
	deleteSQL := `DELETE FROM group_members WHERE group_id = $1 AND user_id = $2`
	if existing.GroupType == "dynamic" {
		deleteSQL += ` AND member_role = 'owner'`
	}
	tag, err := tx.Exec(ctx, deleteSQL, existing.ID, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not remove group member")
		return
	}
	if tag.RowsAffected() == 0 && existing.GroupType == "dynamic" {
		writeError(w, http.StatusBadRequest, "MEMBER", "Dynamic group membership is computed; only owners can be removed")
		return
	}
	if tag.RowsAffected() > 0 {
		// Membership is resource state; keep the SCIM lastModified/version fresh.
		if _, err := tx.Exec(ctx, `UPDATE groups SET updated_at = now() WHERE id = $1 AND tenant_id = $2`, existing.ID, sess.ActiveTenantID); err != nil {
			writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not remove group member")
			return
		}
	}
	roleChanges, err := s.scimRecomputeRolesTx(ctx, tx, sess.ActiveTenantID, []string{userID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not update group member roles")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "GROUP_MEMBER", "Could not commit group member removal")
		return
	}
	s.recordAdminAudit(ctx, sess, sess.User, "admin.group_member_removed", existing.Email, "Removed a group member", map[string]any{"groupId": existing.ID, "userId": userID})
	s.adminAuditRoleChanges(ctx, sess, roleChanges)
	updated, _ := s.adminGroupDetail(ctx, existing.ID, sess.ActiveTenantID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "group": updated})
}

func (s *Server) adminGroupDetail(ctx context.Context, id, tenantID string) (map[string]any, error) {
	var groupID, name, email, description, groupType, status, scimRole string
	var privacy, moderatorEmail, joinPolicy string
	var allowExternalSenders, sendCopiesToMembers, moderated, hiddenFromGAL bool
	var created time.Time
	var dynamicFilterRaw []byte
	err := s.store.DB.QueryRow(ctx, `
		SELECT g.id::text, g.name, g.email::text, g.description, g.group_type, g.status, g.scim_role,
		       g.privacy, g.allow_external_senders, g.send_copies_to_members, g.moderated,
		       COALESCE(m.email::text, ''), g.hidden_from_gal, g.join_leave_policy, g.created_at,
		       g.dynamic_filter
		FROM groups g
		LEFT JOIN users m ON m.id = g.moderator_user_id AND m.tenant_id = g.tenant_id
		WHERE g.id = $1 AND g.tenant_id = $2
	`, id, tenantID).Scan(&groupID, &name, &email, &description, &groupType, &status, &scimRole,
		&privacy, &allowExternalSenders, &sendCopiesToMembers, &moderated,
		&moderatorEmail, &hiddenFromGAL, &joinPolicy, &created, &dynamicFilterRaw)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.DB.Query(ctx, `
		SELECT u.id::text, u.email::text, u.name, u.initials, u.color, gm.member_role
		FROM group_members gm
		JOIN groups g ON g.id = gm.group_id
		JOIN users u ON u.id = gm.user_id AND u.tenant_id = g.tenant_id
		WHERE gm.group_id = $1 AND g.tenant_id = $2 AND u.deleted_at IS NULL
		ORDER BY u.name
	`, groupID, tenantID)
	if err != nil {
		return nil, err
	}
	members := []map[string]any{}
	owners := []map[string]any{}
	for rows.Next() {
		var userID, userEmail, userName, initials, color, memberRole string
		if rows.Scan(&userID, &userEmail, &userName, &initials, &color, &memberRole) == nil {
			item := map[string]any{"id": userID, "email": userEmail, "name": userName, "initials": initials, "color": color, "memberRole": memberRole}
			members = append(members, item)
			if memberRole == "owner" {
				owners = append(owners, item)
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	aliases, err := s.groupAliases(ctx, tenantID, groupID)
	if err != nil {
		return nil, err
	}
	nestedGroups, err := s.groupNestedDetail(ctx, tenantID, groupID)
	if err != nil {
		return nil, err
	}
	dynamicFilter := json.RawMessage(`{"match":"all","conditions":[]}`)
	if len(dynamicFilterRaw) > 0 {
		dynamicFilter = json.RawMessage(dynamicFilterRaw)
	}
	dynamicCount := 0
	dynamicPreview := []map[string]any{}
	if groupType == "dynamic" {
		var filter groupDynamicFilter
		if err := json.Unmarshal(dynamicFilterRaw, &filter); err != nil {
			return nil, err
		}
		dynamicCount, dynamicPreview, err = s.groupDynamicPreview(ctx, tenantID, filter, 10)
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"id": groupID, "name": name, "email": email, "description": description,
		"type": groupType, "status": status, "scimRole": scimRole, "createdAt": formatAdminTime(created),
		"privacy": privacy, "allowExternalSenders": allowExternalSenders,
		"sendCopiesToMembers": sendCopiesToMembers, "moderated": moderated,
		"moderatorEmail": moderatorEmail, "hiddenFromGal": hiddenFromGAL,
		"joinLeavePolicy": joinPolicy, "aliases": aliases, "owners": owners,
		"nestedGroups": nestedGroups, "nestedCount": len(nestedGroups),
		"dynamicFilter": dynamicFilter, "dynamicCount": dynamicCount, "dynamicPreview": dynamicPreview,
		"members": members, "memberCount": len(members), "ownerCount": len(owners),
	}, nil
}

func (s *Server) adminListRoles(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT r.id::text, r.name, r.description, r.permissions, r.is_system, r.created_at,
		       (SELECT count(*) FROM admin_role_assignments a WHERE a.role_id = r.id AND (a.expires_at IS NULL OR a.expires_at > now())) AS assignments
		FROM admin_roles r WHERE r.tenant_id = $1 ORDER BY r.is_system DESC, r.name
	`, sess.ActiveTenantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ROLES", "Could not load roles")
		return
	}
	defer rows.Close()
	roles := []map[string]any{}
	for rows.Next() {
		var id, name, description string
		var permissions []string
		var isSystem bool
		var created time.Time
		var assignments int
		if rows.Scan(&id, &name, &description, &permissions, &isSystem, &created, &assignments) == nil {
			roles = append(roles, map[string]any{"id": id, "name": name, "description": description, "permissions": permissions, "isSystem": isSystem, "assignments": assignments, "createdAt": formatAdminTime(created)})
		}
	}
	implicit := []map[string]any{
		{"id": "implicit-owner", "name": "Owner", "description": "Organization owner with full tenant administration rights.", "permissions": tenantAdminPermissionKeys, "isSystem": true, "assignments": 0, "implicit": true},
		{"id": "implicit-admin", "name": "Admin", "description": "Organization administrator with full tenant administration rights.", "permissions": tenantAdminPermissionKeys, "isSystem": true, "assignments": 0, "implicit": true},
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": append(implicit, roles...), "catalog": adminPermissionCatalog, "count": len(roles) + 2})
}

func (s *Server) adminCreateRole(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := decodeJSON(w, r, &body, 128*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || len([]rune(body.Name)) > 80 {
		writeError(w, http.StatusBadRequest, "NAME", "Role name is required")
		return
	}
	permissions := normalizeAdminPermissions(body.Permissions, false)
	if len(permissions) == 0 {
		writeError(w, http.StatusBadRequest, "PERMISSIONS", "Choose at least one permission")
		return
	}
	var id string
	err := s.store.DB.QueryRow(r.Context(), `
		INSERT INTO admin_roles (tenant_id, name, description, permissions, created_by)
		VALUES ($1, $2, $3, $4, $5) RETURNING id::text
	`, sess.ActiveTenantID, body.Name, truncate(strings.TrimSpace(body.Description), 300), permissions, sess.User.ID).Scan(&id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "ROLE_EXISTS", "A role with that name already exists")
		} else {
			writeError(w, http.StatusInternalServerError, "ROLE", "Could not create role")
		}
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.role_created", body.Name, "Created custom admin role", map[string]any{"roleId": id, "permissions": permissions})
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "role": map[string]any{"id": id, "name": body.Name, "description": body.Description, "permissions": permissions, "isSystem": false, "assignments": 0}})
}

func (s *Server) adminUpdateRole(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var id, name, description string
	var isSystem bool
	var current []string
	err := s.store.DB.QueryRow(r.Context(), `SELECT id::text, name, description, permissions, is_system FROM admin_roles WHERE id = $1 AND tenant_id = $2`, r.PathValue("id"), sess.ActiveTenantID).Scan(&id, &name, &description, &current, &isSystem)
	if err != nil {
		writeError(w, http.StatusNotFound, "ROLE_NOT_FOUND", "Role not found")
		return
	}
	if isSystem {
		writeError(w, http.StatusBadRequest, "SYSTEM_ROLE", "Built-in roles cannot be edited; create a custom role instead")
		return
	}
	var body struct {
		Name        *string   `json:"name"`
		Description *string   `json:"description"`
		Permissions *[]string `json:"permissions"`
	}
	if err := decodeJSON(w, r, &body, 128*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		name = truncate(strings.TrimSpace(*body.Name), 80)
	}
	if body.Description != nil {
		description = truncate(strings.TrimSpace(*body.Description), 300)
	}
	permissions := current
	if body.Permissions != nil {
		permissions = normalizeAdminPermissions(*body.Permissions, false)
		if len(permissions) == 0 {
			writeError(w, http.StatusBadRequest, "PERMISSIONS", "Choose at least one permission")
			return
		}
	}
	_, err = s.store.DB.Exec(r.Context(), `UPDATE admin_roles SET name = $2, description = $3, permissions = $4, updated_at = now() WHERE id = $1`, id, name, description, permissions)
	if err != nil {
		writeError(w, http.StatusConflict, "ROLE", "Could not update role; name may already be in use")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.role_updated", name, "Updated custom admin role", map[string]any{"roleId": id, "permissions": permissions})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role": map[string]any{"id": id, "name": name, "description": description, "permissions": permissions, "isSystem": false}})
}

func (s *Server) adminDeleteRole(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var id, name string
	var isSystem bool
	err := s.store.DB.QueryRow(r.Context(), `SELECT id::text, name, is_system FROM admin_roles WHERE id = $1 AND tenant_id = $2`, r.PathValue("id"), sess.ActiveTenantID).Scan(&id, &name, &isSystem)
	if err != nil {
		writeError(w, http.StatusNotFound, "ROLE_NOT_FOUND", "Role not found")
		return
	}
	if isSystem {
		writeError(w, http.StatusBadRequest, "SYSTEM_ROLE", "Built-in roles cannot be deleted")
		return
	}
	var assignments int
	_ = s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM admin_role_assignments WHERE role_id = $1 AND (expires_at IS NULL OR expires_at > now())`, id).Scan(&assignments)
	if assignments > 0 {
		writeError(w, http.StatusConflict, "ROLE_IN_USE", "Remove this role from all users before deleting it")
		return
	}
	_, _ = s.store.DB.Exec(r.Context(), `DELETE FROM admin_roles WHERE id = $1 AND tenant_id = $2`, id, sess.ActiveTenantID)
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.role_deleted", name, "Deleted custom admin role", map[string]any{"roleId": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminAssignRole(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var roleID, roleName string
	var isSystem bool
	err := s.store.DB.QueryRow(r.Context(), `SELECT id::text, name, is_system FROM admin_roles WHERE id = $1 AND tenant_id = $2`, r.PathValue("id"), sess.ActiveTenantID).Scan(&roleID, &roleName, &isSystem)
	if err != nil {
		writeError(w, http.StatusNotFound, "ROLE_NOT_FOUND", "Role not found")
		return
	}
	var body struct {
		UserID    string `json:"userId"`
		ExpiresAt string `json:"expiresAt"`
	}
	if err := decodeJSON(w, r, &body, 32*1024); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	user, err := s.adminUserByID(r.Context(), body.UserID)
	if err != nil || user.TenantID != sess.ActiveTenantID || user.DeletedAt != nil {
		writeError(w, http.StatusBadRequest, "USER", "User does not belong to this organization")
		return
	}
	var expires any
	if body.ExpiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, body.ExpiresAt)
		if err != nil || parsed.Before(time.Now()) {
			writeError(w, http.StatusBadRequest, "EXPIRES", "Expiry must be a valid future time")
			return
		}
		expires = parsed
	}
	_, err = s.store.DB.Exec(r.Context(), `
		INSERT INTO admin_role_assignments (user_id, role_id, tenant_id, assigned_by, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, role_id) DO UPDATE SET expires_at = EXCLUDED.expires_at, assigned_by = EXCLUDED.assigned_by
	`, user.ID, roleID, sess.ActiveTenantID, sess.User.ID, expires)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ROLE", "Could not assign role")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.role_assigned", user.Email, "Assigned role "+roleName, map[string]any{"roleId": roleID, "userId": user.ID, "isSystem": isSystem})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminUnassignRole(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	roleID := r.PathValue("id")
	userID := r.PathValue("userId")
	_, _ = s.store.DB.Exec(r.Context(), `DELETE FROM admin_role_assignments WHERE role_id = $1 AND user_id = $2 AND tenant_id = $3`, roleID, userID, sess.ActiveTenantID)
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.role_unassigned", userID, "Removed admin role assignment", map[string]any{"roleId": roleID, "userId": userID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func normalizeAdminPermissions(input []string, allowSystem bool) []string {
	allowed := adminPermissionKeys()
	seen := map[string]bool{}
	result := []string{}
	for _, key := range input {
		key = strings.TrimSpace(key)
		if !allowed[key] || seen[key] {
			continue
		}
		if !allowSystem && strings.HasPrefix(key, "system.") {
			continue
		}
		seen[key] = true
		result = append(result, key)
	}
	return result
}

func (s *Server) adminActiveTenantDomain(ctx context.Context, tenantID string) string {
	var domain string
	_ = s.store.DB.QueryRow(ctx, `SELECT domain::text FROM mail_domains WHERE tenant_id = $1 ORDER BY is_primary DESC, created_at LIMIT 1`, tenantID).Scan(&domain)
	return domain
}

func slugifyAdmin(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var out strings.Builder
	lastDash := false
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			out.WriteRune(char)
			lastDash = false
		} else if !lastDash {
			out.WriteByte('-')
			lastDash = true
		}
	}
	result := strings.Trim(out.String(), "-")
	if result == "" {
		return "unit"
	}
	return result
}
