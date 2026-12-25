package api

import (
	"io"
	"net/http"

	"calango/internal/core"
	"calango/internal/templates"
)

// registerTemplates serves portable agent templates (#218): export, preview and
// confirm-gated import. Nothing runs on import: routines arrive paused and
// skills inactive.
func (h *handler) registerTemplates(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/templates/export", h.need(core.PermRead, h.exportTemplate))
	mux.HandleFunc("POST /v1/templates/preview", h.need(core.PermRead, h.previewTemplate))
	mux.HandleFunc("POST /v1/templates/import", h.need(core.PermWrite, h.importTemplate))
}

func (h *handler) exportTemplate(w http.ResponseWriter, r *http.Request) {
	m, err := h.templates.Export(r.Context(), h.ownerID, r.URL.Query().Get("agent_id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func readManifest(w http.ResponseWriter, r *http.Request) (templates.Manifest, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, templates.MaxManifestBytes+1))
	if err != nil {
		writeServiceError(w, core.ErrInvalidInput)
		return templates.Manifest{}, false
	}
	m, err := templates.DecodeManifest(body)
	if err != nil {
		writeServiceError(w, err)
		return templates.Manifest{}, false
	}
	return m, true
}

func (h *handler) previewTemplate(w http.ResponseWriter, r *http.Request) {
	m, ok := readManifest(w, r)
	if !ok {
		return
	}
	plan, err := h.templates.Preview(r.Context(), h.ownerID, m)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (h *handler) importTemplate(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "true" && r.URL.Query().Get("confirm") != "1" {
		writeServiceError(w, core.ErrInvalidInput)
		return
	}
	m, ok := readManifest(w, r)
	if !ok {
		return
	}
	result, err := h.templates.Import(r.Context(), h.ownerID, m, r.URL.Query().Get("plan"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusCreated
	if result.CreatedAgents == 0 && result.CreatedRoutines == 0 && result.CreatedSkills == 0 {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}
