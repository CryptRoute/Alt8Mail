package httpapi

import (
	"context"
	"net/http"

	"github.com/CryptRoute/Alt8Mail/backend/internal/migration"
)

// registerMigrationRoutes exposes the community migration engine. The legacy
// paths are kept so existing jobs, bookmarks and the current import view keep
// working while the batch UI is built.
func (s *Server) registerMigrationRoutes(mux *http.ServeMux) {
	if s.store == nil || s.store.DB == nil {
		return
	}
	module := migration.New(enterpriseHost{server: s, mux: mux, admin: true})
	mux.HandleFunc("POST /mail-import/jobs", s.adminRequirePermission("users.create", module.AdminCreate))
	mux.HandleFunc("GET /mail-import/jobs", s.adminRequirePermission("users.read", module.AdminList))
	mux.HandleFunc("GET /mail-import/jobs/{id}", s.adminRequirePermission("users.read", module.AdminGet))
	mux.HandleFunc("PUT /mail-import/jobs/{id}/mapping", s.adminRequirePermission("users.update", module.AdminMap))
	mux.HandleFunc("POST /mail-import/jobs/{id}/cancel", s.adminRequirePermission("users.update", module.AdminCancel))
	mux.HandleFunc("GET /mail-import/jobs/{id}/fidelity", s.adminRequirePermission("users.read", module.AdminFidelity))
}

// startMigrationWorker resumes interrupted jobs in the core server process.
// The admin process never owns migration work, matching the previous split.
func (s *Server) startMigrationWorker(ctx context.Context) {
	if s.store == nil || s.store.DB == nil {
		return
	}
	module := migration.New(enterpriseHost{server: s})
	go module.RunRecovery(ctx)
}
