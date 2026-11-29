package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const adminResourceUtilizationDays = 30

const adminResourceSelect = `
	r.id, r.name, r.email::text, r.kind, r.location, r.capacity, r.active, r.managed_by_tenant,
	r.description, r.requires_approval,
	COALESCE(r.created_by::text, ''), COALESCE(owner.name, ''), COALESCE(owner.email::text, ''),
	COALESCE(r.approver_user_id::text, ''), COALESCE(approver.name, ''), COALESCE(approver.email::text, ''),
	r.booking_policy, COALESCE(array_to_json(r.delegates_user_ids)::text, '[]'),
	r.created_at, r.updated_at, r.last_booked_at, r.archived_at,
	COALESCE(util.bookings, 0), COALESCE(util.minutes, 0)
FROM public.calendar_resources r
LEFT JOIN public.users owner ON owner.id=r.created_by
LEFT JOIN public.users approver ON approver.id=r.approver_user_id
LEFT JOIN LATERAL (
	SELECT count(*)::int AS bookings,
	       COALESCE(sum(EXTRACT(EPOCH FROM (e.ends_at - e.starts_at)) / 60), 0)::float8 AS minutes
	FROM public.calendar_event_resources er
	JOIN public.calendar_events e ON e.id=er.event_id
	WHERE er.resource_id=r.id AND er.status='accepted' AND e.status<>'cancelled'
	  AND e.starts_at >= now() - interval '30 days' AND e.starts_at <= now()
) util ON true
`

type adminResourceRecord struct {
	ID                string
	Name              string
	Email             string
	Kind              string
	Location          string
	Capacity          int
	Active            bool
	ManagedByTenant   bool
	Description       string
	RequiresApproval  bool
	CreatedBy         string
	CreatedByName     string
	CreatedByEmail    string
	ApproverUserID    string
	ApproverName      string
	ApproverEmail     string
	BookingPolicy     []byte
	Delegates         []string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	LastBookedAt      *time.Time
	ArchivedAt        *time.Time
	UtilizationCount  int
	UtilizationMinute float64
}

type adminResourceCreateRequest struct {
	Name             string          `json:"name"`
	Email            string          `json:"email"`
	Kind             string          `json:"kind"`
	Description      string          `json:"description"`
	Location         string          `json:"location"`
	Capacity         int             `json:"capacity"`
	RequiresApproval bool            `json:"requiresApproval"`
	ApproverEmail    string          `json:"approverEmail"`
	ApproverUserID   string          `json:"approverUserId"`
	Delegates        []string        `json:"delegates"`
	BookingPolicy    json.RawMessage `json:"bookingPolicy"`
}

type adminResourceUpdateRequest struct {
	Name             *string         `json:"name"`
	Email            *string         `json:"email"`
	Kind             *string         `json:"kind"`
	Description      *string         `json:"description"`
	Location         *string         `json:"location"`
	Capacity         *int            `json:"capacity"`
	RequiresApproval *bool           `json:"requiresApproval"`
	ApproverEmail    *string         `json:"approverEmail"`
	ApproverUserID   *string         `json:"approverUserId"`
	Delegates        *[]string       `json:"delegates"`
	BookingPolicy    json.RawMessage `json:"bookingPolicy"`
	Status           *string         `json:"status"`
}

func (s *Server) scanAdminResource(row interface{ Scan(...any) error }) (adminResourceRecord, bool) {
	var record adminResourceRecord
	var policy []byte
	var delegatesJSON string
	if err := row.Scan(&record.ID, &record.Name, &record.Email, &record.Kind, &record.Location,
		&record.Capacity, &record.Active, &record.ManagedByTenant, &record.Description,
		&record.RequiresApproval, &record.CreatedBy, &record.CreatedByName, &record.CreatedByEmail,
		&record.ApproverUserID, &record.ApproverName, &record.ApproverEmail,
		&policy, &delegatesJSON, &record.CreatedAt, &record.UpdatedAt, &record.LastBookedAt,
		&record.ArchivedAt, &record.UtilizationCount, &record.UtilizationMinute); err != nil {
		return record, false
	}
	record.BookingPolicy = policy
	record.Delegates = []string{}
	_ = json.Unmarshal([]byte(delegatesJSON), &record.Delegates)
	return record, true
}

func (s *Server) adminResourceByID(ctx context.Context, tenantID, id string) (adminResourceRecord, error) {
	record, ok := s.scanAdminResource(s.store.DB.QueryRow(ctx, `
		SELECT `+adminResourceSelect+`
		WHERE r.id=$1 AND r.tenant_id=$2
	`, id, tenantID))
	if !ok {
		return record, fmt.Errorf("not found")
	}
	return record, nil
}

func (s *Server) adminResourcePolicy(record adminResourceRecord) resourceBookingPolicy {
	policy, err := parseResourceBookingPolicy(record.BookingPolicy)
	if err != nil {
		policy = defaultResourceBookingPolicy()
	}
	return policy
}

func adminResourceStatus(active bool) string {
	if active {
		return "active"
	}
	return "archived"
}

func adminResourceUtilizationPercent(minutes float64) float64 {
	if minutes <= 0 {
		return 0
	}
	available := float64(adminResourceUtilizationDays * 8 * 60)
	percent := minutes / available * 100
	if percent > 100 {
		percent = 100
	}
	return mathRound(percent, 1)
}

func mathRound(value float64, places int) float64 {
	multiplier := 1.0
	for index := 0; index < places; index++ {
		multiplier *= 10
	}
	return float64(int64(value*multiplier+0.5)) / multiplier
}

func (s *Server) adminResourceListPayload(record adminResourceRecord) map[string]any {
	return map[string]any{
		"id": record.ID, "name": record.Name, "email": record.Email, "kind": record.Kind,
		"location": record.Location, "capacity": record.Capacity,
		"status": adminResourceStatus(record.Active), "active": record.Active,
		"managedByTenant":  record.ManagedByTenant,
		"requiresApproval": record.RequiresApproval, "autoAccept": !record.RequiresApproval,
		"approverEmail": record.ApproverEmail, "ownerName": record.CreatedByName,
		"ownerEmail": record.CreatedByEmail, "delegateCount": len(record.Delegates),
		"createdAt": formatAdminTime(record.CreatedAt), "updatedAt": formatAdminTime(record.UpdatedAt),
		"lastBookedAt": formatAdminTimePtr(record.LastBookedAt),
		"utilization": map[string]any{
			"bookings": record.UtilizationCount, "bookedMinutes": int(record.UtilizationMinute),
			"percent":    adminResourceUtilizationPercent(record.UtilizationMinute),
			"windowDays": adminResourceUtilizationDays,
		},
	}
}

func formatAdminTimePtr(value *time.Time) string {
	if value == nil || value.IsZero() {
		return ""
	}
	return formatAdminTime(*value)
}

func (s *Server) adminResourceDetailPayload(ctx context.Context, tenantID, id string) (map[string]any, error) {
	record, err := s.adminResourceByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	policy := s.adminResourcePolicy(record)
	delegates := []map[string]any{}
	rows, err := s.store.DB.Query(ctx, `
		SELECT u.id::text, u.email::text, u.name, u.status
		FROM public.calendar_resources r
		CROSS JOIN LATERAL unnest(r.delegates_user_ids) AS delegated(user_id)
		JOIN public.users u ON u.id=delegated.user_id
		WHERE r.id=$1 AND r.tenant_id=$2 AND u.deleted_at IS NULL
		ORDER BY u.name
	`, id, tenantID)
	if err == nil {
		for rows.Next() {
			var userID, email, name, status string
			if rows.Scan(&userID, &email, &name, &status) == nil {
				delegates = append(delegates, map[string]any{"id": userID, "email": email, "name": name, "status": status})
			}
		}
		rows.Close()
	}
	upcoming := []map[string]any{}
	rows, err = s.store.DB.Query(ctx, `
		SELECT e.id, COALESCE(e.title,''), e.starts_at, e.ends_at, er.status,
		       COALESCE(u.name,''), COALESCE(u.email::text,'')
		FROM public.calendar_event_resources er
		JOIN public.calendar_events e ON e.id=er.event_id
		LEFT JOIN public.users u ON u.id=e.user_id
		WHERE er.resource_id=$1 AND er.status<>'declined' AND e.status<>'cancelled'
		  AND e.ends_at > now()
		ORDER BY e.starts_at ASC LIMIT 20
	`, id)
	if err == nil {
		for rows.Next() {
			var eventID, title, status, organizerName, organizerEmail string
			var startsAt, endsAt time.Time
			if rows.Scan(&eventID, &title, &startsAt, &endsAt, &status, &organizerName, &organizerEmail) == nil {
				upcoming = append(upcoming, map[string]any{
					"eventId": eventID, "title": title, "startsAt": formatAdminTime(startsAt),
					"endsAt": formatAdminTime(endsAt), "status": status,
					"organizerName": organizerName, "organizerEmail": organizerEmail,
				})
			}
		}
		rows.Close()
	}
	recent := []map[string]any{}
	rows, err = s.store.DB.Query(ctx, `
		SELECT ev.id, COALESCE(ev.event_id,''), ev.status, COALESCE(ev.actor_user_id::text,''),
		       COALESCE(u.name,''), ev.created_at
		FROM public.resource_booking_events ev
		LEFT JOIN public.users u ON u.id=ev.actor_user_id
		WHERE ev.resource_id=$1 AND ev.tenant_id=$2
		ORDER BY ev.created_at DESC LIMIT 20
	`, id, tenantID)
	if err == nil {
		for rows.Next() {
			var eventID, resourceEventID, status, actorID, actorName string
			var createdAt time.Time
			if rows.Scan(&resourceEventID, &eventID, &status, &actorID, &actorName, &createdAt) == nil {
				recent = append(recent, map[string]any{
					"id": resourceEventID, "eventId": eventID, "status": status,
					"actorId": actorID, "actorName": actorName, "createdAt": formatAdminTime(createdAt),
				})
			}
		}
		rows.Close()
	}
	payload := s.adminResourceListPayload(record)
	payload["description"] = record.Description
	payload["approverUserId"] = record.ApproverUserID
	payload["approverName"] = record.ApproverName
	payload["createdByName"] = record.CreatedByName
	payload["createdByEmail"] = record.CreatedByEmail
	payload["managedByTenant"] = record.ManagedByTenant
	payload["bookingPolicy"] = policy
	payload["delegates"] = delegates
	payload["upcomingBookings"] = upcoming
	payload["recentBookings"] = recent
	return payload, nil
}

func (s *Server) adminListResources(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if kind != "" && kind != "room" && kind != "equipment" && kind != "other" {
		writeError(w, http.StatusBadRequest, "RESOURCE_KIND", "Choose room, equipment or other")
		return
	}
	if status == "all" {
		status = ""
	}
	if status != "" && status != "active" && status != "archived" {
		writeError(w, http.StatusBadRequest, "RESOURCE_STATE", "Choose active or archived resources")
		return
	}
	page, limit := adminPageParams(r)
	offset := (page - 1) * limit
	where := []string{
		"r.tenant_id = $1",
		"(r.created_by IS NOT NULL OR r.managed_by_tenant)",
	}
	args := []any{sess.ActiveTenantID}
	if query != "" {
		args = append(args, "%"+query+"%")
		where = append(where, fmt.Sprintf("(r.name ILIKE $%d OR r.email::text ILIKE $%d OR r.location ILIKE $%d OR r.description ILIKE $%d)", len(args), len(args), len(args), len(args)))
	}
	if kind != "" {
		args = append(args, kind)
		where = append(where, fmt.Sprintf("r.kind=$%d", len(args)))
	}
	if status != "" {
		args = append(args, status == "active")
		where = append(where, fmt.Sprintf("r.active=$%d", len(args)))
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.store.DB.QueryRow(r.Context(), `SELECT count(*) FROM public.calendar_resources r WHERE `+whereSQL, args...).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not load resources")
		return
	}
	args = append(args, limit, offset)
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT `+adminResourceSelect+`
		WHERE `+whereSQL+`
		ORDER BY r.active DESC, r.kind, lower(r.name)
		LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args))+`
	`, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not load resources")
		return
	}
	defer rows.Close()
	resources := []map[string]any{}
	for rows.Next() {
		record, ok := s.scanAdminResource(rows)
		if ok {
			resources = append(resources, s.adminResourceListPayload(record))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"resources": resources, "total": total, "page": page, "limit": limit,
		"windowDays": adminResourceUtilizationDays,
	})
}

func (s *Server) adminCreateResource(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body adminResourceCreateRequest
	if !s.decodeBody(w, r, &body, 128*1024) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len([]rune(name)) > 120 {
		writeError(w, http.StatusBadRequest, "RESOURCE_NAME", "Give the room or resource a name")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(body.Kind))
	if kind != "room" && kind != "equipment" && kind != "other" {
		writeError(w, http.StatusBadRequest, "RESOURCE_KIND", "Choose room, equipment or other")
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if !calendarEmailPattern.MatchString(email) {
		writeError(w, http.StatusBadRequest, "RESOURCE_EMAIL", "Enter a valid resource address")
		return
	}
	_, domain := splitEmail(email)
	if !s.adminDomainVerified(r.Context(), sess.ActiveTenantID, domain) {
		writeError(w, http.StatusBadRequest, "RESOURCE_DOMAIN", "Choose a verified organization domain for the resource address")
		return
	}
	if body.Capacity < 0 || body.Capacity > 10000 {
		writeError(w, http.StatusBadRequest, "RESOURCE_CAPACITY", "Capacity must be between 0 and 10000")
		return
	}
	capacity := body.Capacity
	if kind != "room" {
		capacity = 0
	}
	if s.adminAddressInUse(r.Context(), email) || s.adminResourceEmailTaken(r.Context(), sess.ActiveTenantID, email, "") {
		writeError(w, http.StatusConflict, "RESOURCE_EMAIL", "That address is already in use by a user, group or resource")
		return
	}
	_, policyJSON, err := normalizeResourceBookingPolicy(body.BookingPolicy)
	if err != nil {
		writeError(w, http.StatusBadRequest, "RESOURCE_POLICY", err.Error())
		return
	}
	approverID := ""
	if body.RequiresApproval {
		value := firstNonEmpty(strings.TrimSpace(body.ApproverUserID), strings.TrimSpace(body.ApproverEmail))
		if value == "" {
			approverID = sess.User.ID
		} else {
			user, resolveErr := s.adminResourceActiveUser(r.Context(), sess.ActiveTenantID, value)
			if resolveErr != nil {
				writeError(w, http.StatusBadRequest, "RESOURCE_APPROVER", "Choose an active approver in this organization")
				return
			}
			approverID = user.ID
		}
	}
	delegateIDs, err := s.adminResourceResolveDelegates(r.Context(), sess.ActiveTenantID, body.Delegates)
	if err != nil {
		writeError(w, http.StatusBadRequest, "RESOURCE_DELEGATE", err.Error())
		return
	}
	if body.RequiresApproval && approverID == "" && len(delegateIDs) == 0 {
		writeError(w, http.StatusBadRequest, "RESOURCE_APPROVER", "Choose an approver or delegate for an approval-required resource")
		return
	}
	id := newID("resource")
	if _, err := s.store.DB.Exec(r.Context(), `
		INSERT INTO public.calendar_resources
			(id, tenant_id, name, email, kind, location, capacity, active, managed_by_tenant,
			 description, requires_approval, approver_user_id, booking_policy, delegates_user_ids, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,true,true,$8,$9,NULLIF($10,'')::uuid,$11::jsonb,
		        ARRAY(SELECT unnest($12::text[])::uuid),$13)
	`, id, sess.ActiveTenantID, name, email, kind, truncate(strings.TrimSpace(body.Location), 160),
		capacity, truncate(strings.TrimSpace(body.Description), 1000), body.RequiresApproval,
		approverID, string(policyJSON), delegateIDs, sess.User.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not save the resource")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.resource_created", name,
		"Created a "+kind+" resource", map[string]any{"resourceId": id, "email": email})
	payload, err := s.adminResourceDetailPayload(r.Context(), sess.ActiveTenantID, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Resource saved but could not be reloaded")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "resource": payload})
}

func (s *Server) adminGetResource(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	payload, err := s.adminResourceDetailPayload(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "Resource not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"resource": payload})
}

func (s *Server) adminUpdateResource(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	current, err := s.adminResourceByID(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "Resource not found")
		return
	}
	var body adminResourceUpdateRequest
	if !s.decodeBody(w, r, &body, 128*1024) {
		return
	}
	name := current.Name
	if body.Name != nil {
		name = strings.TrimSpace(*body.Name)
	}
	if name == "" || len([]rune(name)) > 120 {
		writeError(w, http.StatusBadRequest, "RESOURCE_NAME", "Give the room or resource a name")
		return
	}
	kind := current.Kind
	if body.Kind != nil {
		kind = strings.ToLower(strings.TrimSpace(*body.Kind))
	}
	if kind != "room" && kind != "equipment" && kind != "other" {
		writeError(w, http.StatusBadRequest, "RESOURCE_KIND", "Choose room, equipment or other")
		return
	}
	email := current.Email
	if body.Email != nil {
		email = strings.ToLower(strings.TrimSpace(*body.Email))
	}
	if !calendarEmailPattern.MatchString(email) {
		writeError(w, http.StatusBadRequest, "RESOURCE_EMAIL", "Enter a valid resource address")
		return
	}
	if !strings.EqualFold(email, current.Email) {
		_, domain := splitEmail(email)
		if !s.adminDomainVerified(r.Context(), sess.ActiveTenantID, domain) {
			writeError(w, http.StatusBadRequest, "RESOURCE_DOMAIN", "Choose a verified organization domain for the resource address")
			return
		}
		if s.adminAddressInUse(r.Context(), email) || s.adminResourceEmailTaken(r.Context(), sess.ActiveTenantID, email, current.ID) {
			writeError(w, http.StatusConflict, "RESOURCE_EMAIL", "That address is already in use by a user, group or resource")
			return
		}
	}
	capacity := current.Capacity
	if body.Capacity != nil {
		capacity = *body.Capacity
	}
	if capacity < 0 || capacity > 10000 {
		writeError(w, http.StatusBadRequest, "RESOURCE_CAPACITY", "Capacity must be between 0 and 10000")
		return
	}
	if kind != "room" {
		capacity = 0
	}
	description := current.Description
	if body.Description != nil {
		description = truncate(strings.TrimSpace(*body.Description), 1000)
	}
	location := current.Location
	if body.Location != nil {
		location = truncate(strings.TrimSpace(*body.Location), 160)
	}
	requiresApproval := current.RequiresApproval
	if body.RequiresApproval != nil {
		requiresApproval = *body.RequiresApproval
	}
	approverID := current.ApproverUserID
	if requiresApproval {
		approverValue := ""
		if body.ApproverUserID != nil {
			approverValue = strings.TrimSpace(*body.ApproverUserID)
		}
		if body.ApproverEmail != nil {
			approverValue = firstNonEmpty(approverValue, strings.TrimSpace(*body.ApproverEmail))
		}
		if approverValue != "" {
			user, resolveErr := s.adminResourceActiveUser(r.Context(), sess.ActiveTenantID, approverValue)
			if resolveErr != nil {
				writeError(w, http.StatusBadRequest, "RESOURCE_APPROVER", "Choose an active approver in this organization")
				return
			}
			approverID = user.ID
		} else if approverID == "" {
			approverID = sess.User.ID
		}
	} else {
		approverID = ""
	}
	delegateIDs := current.Delegates
	if body.Delegates != nil {
		delegateIDs, err = s.adminResourceResolveDelegates(r.Context(), sess.ActiveTenantID, *body.Delegates)
		if err != nil {
			writeError(w, http.StatusBadRequest, "RESOURCE_DELEGATE", err.Error())
			return
		}
	}
	policyJSON := current.BookingPolicy
	if len(strings.TrimSpace(string(body.BookingPolicy))) > 0 {
		_, policyJSON, err = normalizeResourceBookingPolicy(body.BookingPolicy)
		if err != nil {
			writeError(w, http.StatusBadRequest, "RESOURCE_POLICY", err.Error())
			return
		}
	}
	active := current.Active
	if body.Status != nil {
		switch strings.ToLower(strings.TrimSpace(*body.Status)) {
		case "active":
			active = true
		case "archived":
			active = false
		default:
			writeError(w, http.StatusBadRequest, "RESOURCE_STATE", "Choose active or archived")
			return
		}
	}
	var archivedAt any
	if !active && current.ArchivedAt == nil {
		archivedAt = time.Now()
	} else if !active {
		archivedAt = current.ArchivedAt
	}
	_, err = s.store.DB.Exec(r.Context(), `
		UPDATE public.calendar_resources
		SET name=$3, email=$4, kind=$5, location=$6, capacity=$7, description=$8,
		    requires_approval=$9, approver_user_id=NULLIF($10,'')::uuid, booking_policy=$11::jsonb,
		    delegates_user_ids=ARRAY(SELECT unnest($12::text[])::uuid), active=$13, archived_at=$14,
		    updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, current.ID, sess.ActiveTenantID, name, email, kind, location, capacity, description,
		requiresApproval, approverID, string(policyJSON), delegateIDs, active, archivedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not save the resource")
		return
	}
	action := "admin.resource_updated"
	detail := "Updated resource"
	if active != current.Active {
		if active {
			action = "admin.resource_restored"
			detail = "Restored resource"
		} else {
			action = "admin.resource_archived"
			detail = "Archived resource"
		}
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, action, name, detail,
		map[string]any{"resourceId": current.ID, "email": email})
	payload, err := s.adminResourceDetailPayload(r.Context(), sess.ActiveTenantID, current.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Resource saved but could not be reloaded")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "resource": payload})
}

func (s *Server) adminDeleteResource(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	current, err := s.adminResourceByID(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "Resource not found")
		return
	}
	if current.Active {
		if _, err := s.store.DB.Exec(r.Context(), `
			UPDATE public.calendar_resources
			SET active=false, archived_at=now(), updated_at=now()
			WHERE id=$1 AND tenant_id=$2
		`, current.ID, sess.ActiveTenantID); err != nil {
			writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not archive the resource")
			return
		}
		s.recordAdminAudit(r.Context(), sess, sess.User, "admin.resource_archived", current.Name,
			"Archived resource", map[string]any{"resourceId": current.ID, "email": current.Email})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "archived"})
}

func (s *Server) adminBulkResources(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	var body struct {
		Action string   `json:"action"`
		IDs    []string `json:"ids"`
	}
	if !s.decodeBody(w, r, &body, 256*1024) {
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	if action != "archive" && action != "restore" {
		writeError(w, http.StatusBadRequest, "RESOURCE_STATE", "Action must be archive or restore")
		return
	}
	ids := []string{}
	seen := map[string]bool{}
	for _, id := range body.IDs {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] && len(ids) < 200 {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		writeError(w, http.StatusBadRequest, "RESOURCE_STATE", "Select at least one resource")
		return
	}
	active := action == "restore"
	var archivedAt any
	if !active {
		archivedAt = time.Now()
	}
	tag, err := s.store.DB.Exec(r.Context(), `
		UPDATE public.calendar_resources
		SET active=$3, archived_at=$4, updated_at=now()
		WHERE tenant_id=$1 AND id = ANY($2::text[])
	`, sess.ActiveTenantID, ids, active, archivedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not update the selected resources")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.resource_bulk_updated",
		fmt.Sprintf("%d resources", tag.RowsAffected()), "Bulk "+action,
		map[string]any{"resourceIds": ids, "action": action})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "affected": tag.RowsAffected(), "status": adminResourceStatus(active)})
}

func (s *Server) adminAddResourceDelegate(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	current, err := s.adminResourceByID(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "Resource not found")
		return
	}
	var body struct {
		Email  string `json:"email"`
		UserID string `json:"userId"`
	}
	if !s.decodeBody(w, r, &body, 32*1024) {
		return
	}
	value := firstNonEmpty(strings.TrimSpace(body.UserID), strings.TrimSpace(body.Email))
	user, err := s.adminResourceActiveUser(r.Context(), sess.ActiveTenantID, value)
	if err != nil {
		writeError(w, http.StatusBadRequest, "RESOURCE_DELEGATE", "Choose an active user in this organization")
		return
	}
	ids := append([]string{}, current.Delegates...)
	found := false
	for _, id := range ids {
		if id == user.ID {
			found = true
			break
		}
	}
	if !found {
		if len(ids) >= 50 {
			writeError(w, http.StatusBadRequest, "RESOURCE_DELEGATE", "A resource can have at most 50 delegates")
			return
		}
		ids = append(ids, user.ID)
	}
	if _, err := s.store.DB.Exec(r.Context(), `
		UPDATE public.calendar_resources
		SET delegates_user_ids=ARRAY(SELECT unnest($3::text[])::uuid), updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, current.ID, sess.ActiveTenantID, ids); err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not save the delegate")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.resource_delegate_added", current.Name,
		"Added resource delegate", map[string]any{"resourceId": current.ID, "userId": user.ID})
	s.writeAdminResourceDetail(w, r, sess, current.ID)
}

func (s *Server) adminRemoveResourceDelegate(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	current, err := s.adminResourceByID(r.Context(), sess.ActiveTenantID, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "Resource not found")
		return
	}
	userID := strings.TrimSpace(r.PathValue("userId"))
	ids := []string{}
	for _, id := range current.Delegates {
		if id != userID {
			ids = append(ids, id)
		}
	}
	if _, err := s.store.DB.Exec(r.Context(), `
		UPDATE public.calendar_resources
		SET delegates_user_ids=ARRAY(SELECT unnest($3::text[])::uuid), updated_at=now()
		WHERE id=$1 AND tenant_id=$2
	`, current.ID, sess.ActiveTenantID, ids); err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not remove the delegate")
		return
	}
	s.recordAdminAudit(r.Context(), sess, sess.User, "admin.resource_delegate_removed", current.Name,
		"Removed resource delegate", map[string]any{"resourceId": current.ID, "userId": userID})
	s.writeAdminResourceDetail(w, r, sess, current.ID)
}

func (s *Server) writeAdminResourceDetail(w http.ResponseWriter, r *http.Request, sess *adminSessionRecord, id string) {
	payload, err := s.adminResourceDetailPayload(r.Context(), sess.ActiveTenantID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "Resource not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "resource": payload})
}

func (s *Server) adminExportResources(w http.ResponseWriter, r *http.Request) {
	sess := s.requireAdminSession(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	where := []string{"r.tenant_id = $1", "(r.created_by IS NOT NULL OR r.managed_by_tenant)"}
	args := []any{sess.ActiveTenantID}
	if query != "" {
		args = append(args, "%"+query+"%")
		where = append(where, fmt.Sprintf("(r.name ILIKE $%d OR r.email::text ILIKE $%d OR r.location ILIKE $%d OR r.description ILIKE $%d)", len(args), len(args), len(args), len(args)))
	}
	if kind == "room" || kind == "equipment" || kind == "other" {
		args = append(args, kind)
		where = append(where, fmt.Sprintf("r.kind=$%d", len(args)))
	}
	if status == "active" || status == "archived" {
		args = append(args, status == "active")
		where = append(where, fmt.Sprintf("r.active=$%d", len(args)))
	}
	rows, err := s.store.DB.Query(r.Context(), `
		SELECT `+adminResourceSelect+`
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY r.active DESC, r.kind, lower(r.name) LIMIT 10000
	`, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "RESOURCES", "Could not export resources")
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="resources.csv"`)
	writer := csv.NewWriter(w)
	defer writer.Flush()
	_ = writer.Write([]string{"id", "name", "email", "type", "location", "capacity", "approval", "approver",
		"status", "managed_by_tenant", "bookings_30d", "booked_minutes_30d", "created_at"})
	for rows.Next() {
		record, ok := s.scanAdminResource(rows)
		if !ok {
			continue
		}
		approval := "auto-accept"
		if record.RequiresApproval {
			approval = "approval required"
		}
		_ = writer.Write([]string{
			adminCSVSafe(record.ID), adminCSVSafe(record.Name), adminCSVSafe(record.Email),
			adminCSVSafe(record.Kind), adminCSVSafe(record.Location), strconv.Itoa(record.Capacity),
			approval, adminCSVSafe(record.ApproverEmail), adminResourceStatus(record.Active),
			strconv.FormatBool(record.ManagedByTenant), strconv.Itoa(record.UtilizationCount),
			strconv.Itoa(int(record.UtilizationMinute)), formatAdminTime(record.CreatedAt),
		})
	}
}

func adminCSVSafe(value string) string {
	if value == "" {
		return value
	}
	trimmed := strings.TrimLeft(value, " \t\r")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	}
	return value
}

func (s *Server) adminResourceEmailTaken(ctx context.Context, tenantID, email, exceptID string) bool {
	var exists bool
	_ = s.store.DB.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM public.calendar_resources
			WHERE tenant_id=$1 AND lower(email::text)=lower($2) AND ($3='' OR id<>$3)
		)
	`, tenantID, email, exceptID).Scan(&exists)
	return exists
}

func (s *Server) adminResourceActiveUser(ctx context.Context, tenantID, value string) (userRecord, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return userRecord{}, fmt.Errorf("choose an active user")
	}
	var user userRecord
	err := s.store.DB.QueryRow(ctx, `
		SELECT id::text, tenant_id::text, email::text, name, initials, color, role, status
		FROM public.users
		WHERE tenant_id=$1 AND deleted_at IS NULL AND status='active'
		  AND (id::text=$2 OR lower(email::text)=lower($2))
	`, tenantID, value).Scan(&user.ID, &user.TenantID, &user.Email, &user.Name, &user.Initials, &user.Color, &user.Role, &user.Status)
	if err != nil {
		return userRecord{}, err
	}
	return user, nil
}

func (s *Server) adminResourceResolveDelegates(ctx context.Context, tenantID string, values []string) ([]string, error) {
	if len(values) > 50 {
		return nil, fmt.Errorf("a resource can have at most 50 delegates")
	}
	ids := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		user, err := s.adminResourceActiveUser(ctx, tenantID, value)
		if err != nil {
			return nil, fmt.Errorf("%s is not an active user in this organization", value)
		}
		if seen[user.ID] {
			continue
		}
		seen[user.ID] = true
		ids = append(ids, user.ID)
	}
	return ids, nil
}

func (s *Server) registerAdminResourceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /resources", s.adminRequirePermission("resources.read", s.adminListResources))
	mux.HandleFunc("POST /resources", s.adminRequirePermission("resources.manage", s.adminCreateResource))
	mux.HandleFunc("POST /resources/bulk", s.adminRequirePermission("resources.manage", s.adminBulkResources))
	mux.HandleFunc("GET /resources/export.csv", s.adminRequirePermission("resources.read", s.adminExportResources))
	mux.HandleFunc("GET /resources/{id}", s.adminRequirePermission("resources.read", s.adminGetResource))
	mux.HandleFunc("PATCH /resources/{id}", s.adminRequirePermission("resources.manage", s.adminUpdateResource))
	mux.HandleFunc("DELETE /resources/{id}", s.adminRequirePermission("resources.manage", s.adminDeleteResource))
	mux.HandleFunc("POST /resources/{id}/delegates", s.adminRequirePermission("resources.manage", s.adminAddResourceDelegate))
	mux.HandleFunc("DELETE /resources/{id}/delegates/{userId}", s.adminRequirePermission("resources.manage", s.adminRemoveResourceDelegate))
}
