package httpapi

import "net/http"

func (s *Server) writeSeatUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "LICENSE_SEAT_UNAVAILABLE", "License seats are available only while a paid Alt8Mail license is valid or in grace.")
}

func (s *Server) adminTargetUserForSeat(w http.ResponseWriter, r *http.Request) (adminUser, bool) {
	sess := s.requireAdminSession(r)
	user, err := s.adminUserByID(r.Context(), r.PathValue("id"))
	if err != nil || user.TenantID != sess.ActiveTenantID || user.DeletedAt != nil {
		writeError(w, http.StatusNotFound, "USER_NOT_FOUND", "User not found")
		return adminUser{}, false
	}
	return user, true
}

func (s *Server) adminGetUserSeat(w http.ResponseWriter, r *http.Request) {
	user, ok := s.adminTargetUserForSeat(w, r)
	if !ok {
		return
	}
	info, err := s.licenseSeatInfo(r.Context(), user.TenantID, user.ID, user.Email)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LICENSE_SEAT_CHECK", "Could not load the license seat state")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"seat": info})
}

func (s *Server) adminAssignUserSeat(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	user, ok := s.adminTargetUserForSeat(w, r)
	if !ok {
		return
	}
	if !s.licenseSeatsEnabled() {
		s.writeSeatUnavailable(w)
		return
	}
	if seatExemptEmail(user.Email) {
		writeError(w, http.StatusConflict, "SEAT_EXEMPT", "owner@, postmaster@, administrator@ and admin@ mailboxes always receive licensed benefits and cannot be assigned a seat.")
		return
	}
	if scope := s.licenseSeatTenant(); scope != "" && scope != user.TenantID {
		writeError(w, http.StatusConflict, "SEAT_SCOPE", "This license covers a different organization.")
		return
	}
	if s.store == nil || s.store.DB == nil {
		writeError(w, http.StatusServiceUnavailable, "LICENSE_SEAT_CHECK", "Could not verify the license seat limit")
		return
	}
	ctx := r.Context()
	tx, err := s.store.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SEAT", "Could not start the seat assignment")
		return
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT id FROM tenants WHERE id = $1 FOR UPDATE`, user.TenantID); err != nil {
		writeError(w, http.StatusInternalServerError, "SEAT", "Could not lock the organization for seat assignment")
		return
	}
	if s.licenseSeatTenant() == "" {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1, $2)`, globalSeatLockClass, s.globalSeatLockKey()); err != nil {
			writeError(w, http.StatusInternalServerError, "SEAT", "Could not lock the license seat pool")
			return
		}
	}
	var already bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tenant_license_seats WHERE tenant_id = $1 AND user_id = $2)`, user.TenantID, user.ID).Scan(&already); err != nil {
		writeError(w, http.StatusInternalServerError, "SEAT", "Could not inspect the current seat assignment")
		return
	}
	used, err := s.assignedSeatCount(ctx, tx)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("license seat count failed", "err", err)
		}
		writeError(w, http.StatusInternalServerError, "SEAT", "Could not verify the license seat limit")
		return
	}
	limit := s.licenseSeatLimit()
	if !already && limit > 0 && used >= limit {
		_ = tx.Rollback(ctx)
		s.recordAdminAudit(ctx, sess, sess.User, "license.seat_limit_blocked", user.Email,
			"License seat allocation blocked: the pool is full", map[string]any{
				"tenantId": user.TenantID, "limit": limit, "used": used, "mode": "assigned",
			})
		writeError(w, http.StatusConflict, "SEAT_LIMIT", "All license seats are assigned. Revoke a seat or upgrade the license.")
		return
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO tenant_license_seats (tenant_id, user_id, assigned_by, assigned_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (tenant_id, user_id) DO UPDATE
		SET assigned_by = EXCLUDED.assigned_by, assigned_at = now()
	`, user.TenantID, user.ID, sess.User.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "SEAT", "Could not assign the license seat")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "SEAT", "Could not save the license seat")
		return
	}
	detail := "Assigned a license seat"
	if already {
		detail = "License seat was already assigned"
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "license.seat_assigned", user.Email, detail, map[string]any{
		"tenantId": user.TenantID, "limit": limit, "used": used, "mode": "assigned",
	})
	info, err := s.licenseSeatInfo(r.Context(), user.TenantID, user.ID, user.Email)
	if err != nil {
		info = map[string]any{"enabled": true, "assigned": true, "active": true, "reason": "assigned"}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "seat": info})
}

func (s *Server) adminRevokeUserSeat(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	user, ok := s.adminTargetUserForSeat(w, r)
	if !ok {
		return
	}
	if !s.licenseSeatsEnabled() {
		s.writeSeatUnavailable(w)
		return
	}
	if seatExemptEmail(user.Email) {
		writeError(w, http.StatusConflict, "SEAT_EXEMPT", "Reserved operational mailboxes do not hold assignable seats.")
		return
	}
	tag, err := s.store.DB.Exec(r.Context(), `DELETE FROM tenant_license_seats WHERE tenant_id = $1 AND user_id = $2`, user.TenantID, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SEAT", "Could not revoke the license seat")
		return
	}
	if tag.RowsAffected() > 0 {
		s.recordAdminAudit(r.Context(), sess, sess.User, "license.seat_revoked", user.Email,
			"Revoked the license seat", map[string]any{"tenantId": user.TenantID, "mode": "assigned"})
	}
	info, err := s.licenseSeatInfo(r.Context(), user.TenantID, user.ID, user.Email)
	if err != nil {
		info = map[string]any{"enabled": s.licenseSeatsEnabled(), "assigned": false, "active": false, "reason": "unassigned"}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "seat": info})
}
