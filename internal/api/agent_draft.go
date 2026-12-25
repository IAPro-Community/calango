package api

import (
	"net/http"

	"calango/internal/agentdraft"
)

type agentDraftBody struct {
	Description string `json:"description"`
}

// agentDraft returns an editable structured draft from a description (#123).
// It persists nothing and never grants tools, connectors or permissions.
func (h *handler) agentDraft(w http.ResponseWriter, r *http.Request) {
	var body agentDraftBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	kinds := make([]string, 0)
	seen := map[string]bool{}
	if h.accounts != nil {
		views, err := h.accounts.List(r.Context(), h.ownerID)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		for _, v := range views {
			if !seen[v.Kind] {
				seen[v.Kind] = true
				kinds = append(kinds, v.Kind)
			}
		}
	}
	draft, err := agentdraft.Parse(body.Description, kinds)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
}
