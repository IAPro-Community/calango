package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"calango/internal/core"
)

type taskCreateBody struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	AgentID     string `json:"agent_id"`
	SourceRunID string `json:"source_run_id"`
}

type taskReplaceBody struct {
	Title       string         `json:"title"`
	Description string         `json:"description"`
	AgentID     string         `json:"agent_id"`
	State       core.TaskState `json:"state"`
	Revision    int64          `json:"revision,string"`
}

type taskResponse struct {
	ID              string         `json:"id"`
	Title           string         `json:"title"`
	Description     string         `json:"description"`
	AgentID         string         `json:"agent_id,omitempty"`
	Origin          string         `json:"origin"`
	SourceRunID     string         `json:"source_run_id,omitempty"`
	SourceAgentID   string         `json:"source_agent_id,omitempty"`
	State           core.TaskState `json:"state"`
	Revision        int64          `json:"revision,string"`
	LatestRunID     string         `json:"latest_run_id,omitempty"`
	LatestRunStatus core.RunStatus `json:"latest_run_status,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

type taskHistoryResponse struct {
	ID        string         `json:"id"`
	At        time.Time      `json:"at"`
	ActorKind string         `json:"actor_kind"`
	ActorID   string         `json:"actor_id"`
	Action    string         `json:"action"`
	Facts     map[string]any `json:"facts"`
}

func taskOf(t core.Task) taskResponse {
	return taskResponse{
		ID: t.ID, Title: t.Title, Description: t.Description, AgentID: t.AgentID,
		Origin: t.Origin, SourceRunID: t.SourceRunID, SourceAgentID: t.SourceAgentID,
		State: t.State, Revision: t.Revision, LatestRunID: t.LatestRunID, LatestRunStatus: t.LatestStatus,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func (h *handler) registerTasks(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/tasks", h.need(core.PermRead, h.listTasks))
	mux.HandleFunc("POST /v1/tasks", h.need(core.PermWrite, h.createTask))
	mux.HandleFunc("GET /v1/tasks/{id}", h.need(core.PermRead, h.getTask))
	mux.HandleFunc("PUT /v1/tasks/{id}", h.need(core.PermWrite, h.replaceTask))
	mux.HandleFunc("DELETE /v1/tasks/{id}", h.need(core.PermWrite, h.deleteTask))
	mux.HandleFunc("GET /v1/tasks/{id}/runs", h.need(core.PermRead, h.taskRuns))
	mux.HandleFunc("GET /v1/tasks/{id}/history", h.need(core.PermRead, h.taskHistory))
}

func (h *handler) listTasks(w http.ResponseWriter, r *http.Request) {
	list, err := h.tasks.List(r.Context(), h.ownerID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]taskResponse, 0, len(list))
	for _, t := range list {
		out = append(out, taskOf(t))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) createTask(w http.ResponseWriter, r *http.Request) {
	var body taskCreateBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	t, err := h.tasks.Create(r.Context(), h.ownerID, core.Task{
		Title: body.Title, Description: body.Description, AgentID: body.AgentID, SourceRunID: body.SourceRunID,
	}, r.Header.Get(idempotencyHeader))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, taskOf(t))
}

func (h *handler) getTask(w http.ResponseWriter, r *http.Request) {
	t, err := h.tasks.Get(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, taskOf(t))
}

func (h *handler) replaceTask(w http.ResponseWriter, r *http.Request) {
	var body taskReplaceBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	t, err := h.tasks.Replace(r.Context(), h.ownerID, r.PathValue("id"), core.Task{
		Title: body.Title, Description: body.Description, AgentID: body.AgentID, State: body.State,
	}, body.Revision)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, taskOf(t))
}

func (h *handler) deleteTask(w http.ResponseWriter, r *http.Request) {
	revision, err := strconv.ParseInt(r.URL.Query().Get("revision"), 10, 64)
	if err != nil {
		writeServiceError(w, fmt.Errorf("%w: expected task revision is required", core.ErrInvalidInput))
		return
	}
	if err := h.tasks.Delete(r.Context(), h.ownerID, r.PathValue("id"), revision); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) taskRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := h.tasks.Runs(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]runResponse, 0, len(runs))
	for _, run := range runs {
		out = append(out, runOf(run))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) taskHistory(w http.ResponseWriter, r *http.Request) {
	history, err := h.tasks.History(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]taskHistoryResponse, 0, len(history))
	for _, ev := range history {
		out = append(out, taskHistoryResponse{ID: ev.ID, At: ev.At, ActorKind: ev.ActorKind, ActorID: ev.ActorID, Action: ev.Action, Facts: ev.Facts})
	}
	writeJSON(w, http.StatusOK, out)
}
