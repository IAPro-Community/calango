// Rotas de privacidade do titular (issue #46). A exportação é somente leitura e scoped ao dono;
// a exclusão fica fora até o PO aprovar retenção da auditoria e dos backups.
package api

import (
	"context"
	"net/http"

	"calango/internal/core"
	"calango/internal/privacy"
)

// PrivacyExporter builds the owner's data export. *privacy.Service implements it.
type PrivacyExporter interface {
	Export(ctx context.Context, ownerID string) (privacy.Export, error)
}

func (h *handler) registerPrivacy(mux *http.ServeMux) {
	if h.privacy == nil {
		return
	}
	mux.HandleFunc("GET /v1/privacy/export", h.need(core.PermRead, h.exportPrivacy))
}

func (h *handler) exportPrivacy(w http.ResponseWriter, r *http.Request) {
	export, err := h.privacy.Export(r.Context(), h.ownerID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	// O documento vai como anexo: não deve ficar em cache de navegador nem em histórico.
	w.Header().Set("Content-Disposition", `attachment; filename="calango-export.json"`)
	writeJSON(w, http.StatusOK, export)
}
