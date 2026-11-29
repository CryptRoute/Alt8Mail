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

	mux.HandleFunc("GET /migration/endpoints", s.adminRequirePermission("users.read", module.AdminListEndpoints))
	mux.HandleFunc("POST /migration/endpoints", s.adminRequirePermission("users.create", module.AdminCreateEndpoint))
	mux.HandleFunc("GET /migration/endpoints/{id}", s.adminRequirePermission("users.read", module.AdminGetEndpoint))
	mux.HandleFunc("PATCH /migration/endpoints/{id}", s.adminRequirePermission("users.update", module.AdminUpdateEndpoint))
	mux.HandleFunc("DELETE /migration/endpoints/{id}", s.adminRequirePermission("users.update", module.AdminDeleteEndpoint))
	mux.HandleFunc("POST /migration/endpoints/{id}/test", s.adminRequirePermission("users.update", module.AdminTestEndpoint))

	mux.HandleFunc("GET /migration/batches", s.adminRequirePermission("users.read", module.AdminListBatches))
	mux.HandleFunc("POST /migration/batches", s.adminRequirePermission("users.create", module.AdminCreateBatch))
	mux.HandleFunc("POST /migration/batches/validate-csv", s.adminRequirePermission("users.create", module.AdminValidateMigrationCSV))
	mux.HandleFunc("GET /migration/batches/export.csv", s.adminRequirePermission("users.read", module.AdminExportMigrationCSV))
	mux.HandleFunc("GET /migration/batches/{id}", s.adminRequirePermission("users.read", module.AdminGetBatch))
	mux.HandleFunc("PATCH /migration/batches/{id}", s.adminRequirePermission("users.update", module.AdminUpdateBatch))
	mux.HandleFunc("POST /migration/batches/{id}/start", s.adminRequirePermission("users.update", module.AdminStartBatch))
	mux.HandleFunc("POST /migration/batches/{id}/cancel", s.adminRequirePermission("users.update", module.AdminCancelBatch))
	mux.HandleFunc("POST /migration/batches/{id}/complete", s.adminRequirePermission("users.update", module.AdminCompleteBatch))
	mux.HandleFunc("POST /migration/batches/{id}/pause", s.adminRequirePermission("users.update", module.AdminPauseBatch))
	mux.HandleFunc("POST /migration/batches/{id}/resume", s.adminRequirePermission("users.update", module.AdminResumeBatch))
	mux.HandleFunc("POST /migration/batches/{id}/retry-failed", s.adminRequirePermission("users.update", module.AdminRetryFailedBatch))
	mux.HandleFunc("GET /migration/batches/{id}/report", s.adminRequirePermission("users.read", module.AdminBatchReport))
}

// startMigrationWorker resumes interrupted jobs in the core server process.
// The admin process never owns migration work, matching the previous split.
func (s *Server) startMigrationWorker(ctx context.Context) {
	if s.store == nil || s.store.DB == nil {
		return
	}
	module := migration.New(enterpriseHost{server: s})
	go module.RunRecovery(ctx)
	go module.RunScheduler(ctx)
}
