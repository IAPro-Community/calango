package api

import (
	"net/http"

	"calango/internal/core"
	"calango/internal/skills"
)

type skillBody struct {
	Scope       string `json:"scope"`
	ScopeID     string `json:"scope_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BodyMD      string `json:"body_md"`
	Source      string `json:"source"`
}

type skillPatchBody struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	BodyMD      *string `json:"body_md"`
	Action      string  `json:"action"`
	Version     int     `json:"version"`
}

type skillResponse struct {
	ID          string  `json:"id"`
	Scope       string  `json:"scope"`
	ScopeID     string  `json:"scope_id,omitempty"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	BodyMD      string  `json:"body_md"`
	Source      string  `json:"source"`
	Status      string  `json:"status"`
	Version     int     `json:"version"`
	ApprovedAt  *string `json:"approved_at,omitempty"`
	ExpiresAt   *string `json:"expires_at,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func skillResponseOf(sk core.Skill) skillResponse {
	resp := skillResponse{
		ID: sk.ID, Scope: string(sk.Scope), Name: sk.Name, Description: sk.Description, BodyMD: sk.BodyMD,
		Source: string(sk.Source), Status: string(sk.Status), Version: sk.Version,
		CreatedAt: sk.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt: sk.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
	if sk.Scope == core.SkillScopeAgent {
		resp.ScopeID = sk.AgentID
	}
	if sk.ApprovedAt != nil {
		v := sk.ApprovedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
		resp.ApprovedAt = &v
	}
	if sk.ExpiresAt != nil {
		v := sk.ExpiresAt.UTC().Format("2006-01-02T15:04:05Z07:00")
		resp.ExpiresAt = &v
	}
	return resp
}

// registerSkillBook serves /v1/skills: proposed skills approved by the person (#124).
// Imported skills from Claude Code and Codex stay under /v1/skill-imports.
func (h *handler) registerSkillBook(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/skills", h.need(core.PermRead, h.listSkills))
	mux.HandleFunc("POST /v1/skills", h.need(core.PermWrite, h.proposeSkill))
	mux.HandleFunc("GET /v1/skills/{id}", h.need(core.PermRead, h.getSkill))
	mux.HandleFunc("PATCH /v1/skills/{id}", h.need(core.PermWrite, h.reviewSkill))
	mux.HandleFunc("DELETE /v1/skills/{id}", h.need(core.PermWrite, h.deleteSkill))
}

func (h *handler) listSkills(w http.ResponseWriter, r *http.Request) {
	list, err := h.skillsBook.List(r.Context(), h.ownerID,
		core.SkillStatus(r.URL.Query().Get("status")), core.SkillScope(r.URL.Query().Get("scope")))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]skillResponse, 0, len(list))
	for _, sk := range list {
		out = append(out, skillResponseOf(sk))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) proposeSkill(w http.ResponseWriter, r *http.Request) {
	var body skillBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	sk, created, err := h.skillsBook.Propose(r.Context(), h.ownerID, skills.ProposeInput{
		Scope: core.SkillScope(body.Scope), AgentID: body.ScopeID,
		Name: body.Name, Description: body.Description, BodyMD: body.BodyMD,
		Source: core.SkillSource(body.Source),
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, skillResponseOf(sk))
}

func (h *handler) getSkill(w http.ResponseWriter, r *http.Request) {
	sk, err := h.skillsBook.Get(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, skillResponseOf(sk))
}

func (h *handler) reviewSkill(w http.ResponseWriter, r *http.Request) {
	var body skillPatchBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	sk, err := h.skillsBook.Review(r.Context(), h.ownerID, r.PathValue("id"), skills.ReviewInput{
		Name: body.Name, Description: body.Description, BodyMD: body.BodyMD, Action: body.Action, Version: body.Version,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, skillResponseOf(sk))
}

func (h *handler) deleteSkill(w http.ResponseWriter, r *http.Request) {
	if err := h.skillsBook.Delete(r.Context(), h.ownerID, r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
