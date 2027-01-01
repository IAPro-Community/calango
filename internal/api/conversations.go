package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"calango/internal/conversations"
	"calango/internal/core"
)

// idempotencyHeader carries the client key that makes message and retry requests safe to repeat.
const idempotencyHeader = "Idempotency-Key"

type createConversationBody struct {
	AgentID string `json:"agent_id"`
	Title   string `json:"title"`
}

type conversationResponse struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Title      string     `json:"title"`
	CreatedAt  time.Time  `json:"created_at"`
	AgentID    string     `json:"agent_id,omitempty"`
	AgentName  string     `json:"agent_name,omitempty"`
	Pinned     bool       `json:"pinned"`
	Archived   bool       `json:"archived"`
	Unread     int        `json:"unread"`
	LastReadAt *time.Time `json:"last_read_at,omitempty"`
}

func conversationViewResponseOf(v core.ConversationView) conversationResponse {
	return conversationResponse{
		ID: v.ID, Kind: v.Kind, Title: v.Title, CreatedAt: v.CreatedAt,
		AgentID: v.AgentID, AgentName: v.AgentName, Pinned: v.Pinned, Archived: v.Archived,
		Unread: v.Unread, LastReadAt: v.LastReadAt,
	}
}

type sendMessageBody struct {
	Body   string `json:"body"`
	TaskID string `json:"task_id,omitempty"`
}

type messageResponse struct {
	ID             string    `json:"id"`
	ConversationID string    `json:"conversation_id"`
	AuthorKind     string    `json:"author_kind"`
	AuthorID       string    `json:"author_id"`
	Body           string    `json:"body"`
	CreatedAt      time.Time `json:"created_at"`
}

type retryBody struct {
	Instructions string `json:"instructions"`
}

type steerBody struct {
	Guidance string `json:"guidance"`
}

type runResponse struct {
	ID              string     `json:"id"`
	AgentID         string     `json:"agent_id"`
	ConversationID  string     `json:"conversation_id"`
	SourceMessageID string     `json:"source_message_id"`
	Trigger         string     `json:"trigger"`
	Status          string     `json:"status"`
	Instructions    string     `json:"instructions,omitempty"`
	RetryOf         string     `json:"retry_of,omitempty"`
	SteerOf         string     `json:"steer_of,omitempty"`
	TaskID          string     `json:"task_id,omitempty"`
	TokensIn        int64      `json:"tokens_in"`
	TokensOut       int64      `json:"tokens_out"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
	ErrorCode       string     `json:"error_code,omitempty"`
}

type stepResponse struct {
	ID        string    `json:"id"`
	Seq       int64     `json:"seq"`
	Kind      string    `json:"kind"`
	Payload   string    `json:"payload"`
	CreatedAt time.Time `json:"created_at"`
}

type runDetailResponse struct {
	runResponse
	Steps []stepResponse `json:"steps"`
}

type sendMessageResponse struct {
	Message messageResponse `json:"message"`
	Run     runResponse     `json:"run"`
}

func conversationOf(c core.Conversation) conversationResponse {
	return conversationResponse{ID: c.ID, Kind: c.Kind, Title: c.Title, CreatedAt: c.CreatedAt}
}

func messageOf(m core.Message) messageResponse {
	return messageResponse{
		ID: m.ID, ConversationID: m.ConversationID, AuthorKind: m.AuthorKind,
		AuthorID: m.AuthorID, Body: m.Body, CreatedAt: m.CreatedAt,
	}
}

func runOf(r core.Run) runResponse {
	return runResponse{
		ID: r.ID, AgentID: r.AgentID, ConversationID: r.ConversationID,
		SourceMessageID: r.SourceMessageID, Trigger: r.Trigger, Status: string(r.Status),
		TaskID:       r.TaskID,
		Instructions: r.Instructions, RetryOf: r.RetryOf, SteerOf: r.SteerOf, TokensIn: r.TokensIn,
		TokensOut: r.TokensOut, StartedAt: r.StartedAt, EndedAt: r.EndedAt, ErrorCode: r.ErrorCode,
	}
}

func runDetailOf(d conversations.RunDetail) runDetailResponse {
	steps := make([]stepResponse, 0, len(d.Steps))
	for _, st := range d.Steps {
		steps = append(steps, stepResponse{ID: st.ID, Seq: st.Seq, Kind: st.Kind, Payload: st.Payload, CreatedAt: st.CreatedAt})
	}
	return runDetailResponse{runResponse: runOf(d.Run), Steps: steps}
}

func (h *handler) registerConversations(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/conversations", h.need(core.PermRead, h.listConversations))
	mux.HandleFunc("POST /v1/conversations", h.need(core.PermWrite, h.createConversation))
	mux.HandleFunc("PATCH /v1/conversations/{id}", h.need(core.PermWrite, h.organizeConversation))
	mux.HandleFunc("GET /v1/conversations/{id}/messages", h.need(core.PermRead, h.listMessages))
	mux.HandleFunc("POST /v1/conversations/{id}/messages", h.need(core.PermWrite, h.sendMessage))
	mux.HandleFunc("GET /v1/runs/{id}", h.need(core.PermRead, h.getRun))
	mux.HandleFunc("POST /v1/runs/{id}/stop", h.need(core.PermWrite, h.stopRun))
	mux.HandleFunc("POST /v1/runs/{id}/retry", h.need(core.PermWrite, h.retryRun))
	mux.HandleFunc("POST /v1/runs/{id}/steer", h.need(core.PermWrite, h.steerRun))
}

// nextCursorHeader carries the cursor of the next page; the body stays a plain list.
const nextCursorHeader = "X-Next-Cursor"

// listConversations answers the whole list when neither limit nor cursor is sent, as it
// always did. With limit (1..200) or cursor it answers one page and, when more remain,
// the cursor of the next one in X-Next-Cursor (#431).
func (h *handler) listConversations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var (
		list []core.ConversationView
		next string
		err  error
	)
	if q.Get("limit") == "" && q.Get("cursor") == "" {
		list, err = h.conversations.ListConversationViews(r.Context(), h.ownerID, q.Get("q"))
	} else {
		limit := conversations.DefaultConversationPage
		if raw := q.Get("limit"); raw != "" {
			n, convErr := strconv.Atoi(raw)
			if convErr != nil {
				writeServiceError(w, fmt.Errorf("%w: limit must be an integer", core.ErrInvalidInput))
				return
			}
			limit = n
		}
		list, next, err = h.conversations.ListConversationPage(r.Context(), h.ownerID, q.Get("q"), limit, q.Get("cursor"))
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]conversationResponse, 0, len(list))
	for _, v := range list {
		out = append(out, conversationViewResponseOf(v))
	}
	if next != "" {
		w.Header().Set(nextCursorHeader, next)
	}
	writeJSON(w, http.StatusOK, out)
}

type organizeConversationBody struct {
	Pinned   *bool `json:"pinned"`
	Archived *bool `json:"archived"`
	Read     *bool `json:"read"`
}

// organizeConversation stores pinned/archived/read for the owner (#220).
func (h *handler) organizeConversation(w http.ResponseWriter, r *http.Request) {
	var body organizeConversationBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	if body.Pinned == nil && body.Archived == nil && body.Read == nil {
		writeServiceError(w, fmt.Errorf("%w: send pinned, archived or read", core.ErrInvalidInput))
		return
	}
	v, err := h.conversations.UpdateOrganization(r.Context(), h.ownerID, r.PathValue("id"), conversations.OrganizationPatch{
		Pinned: body.Pinned, Archived: body.Archived, Read: body.Read,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, conversationViewResponseOf(v))
}

func (h *handler) createConversation(w http.ResponseWriter, r *http.Request) {
	var body createConversationBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	c, err := h.conversations.CreateDM(r.Context(), h.ownerID, body.AgentID, body.Title)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, conversationOf(c))
}

func (h *handler) listMessages(w http.ResponseWriter, r *http.Request) {
	list, err := h.conversations.ListMessages(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]messageResponse, 0, len(list))
	for _, m := range list {
		out = append(out, messageOf(m))
	}
	writeJSON(w, http.StatusOK, out)
}

// sendMessage stores the message and admits its run. The response carries both, so the
// client does not need a second request to learn the run id.
func (h *handler) sendMessage(w http.ResponseWriter, r *http.Request) {
	var body sendMessageBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	if body.TaskID != "" && webSessionOf(r.Context()) != nil {
		writeError(w, http.StatusForbidden, codeForbidden, "task execution requires bearer or device authorization")
		return
	}
	var msg core.Message
	var run core.Run
	var err error
	if body.TaskID == "" {
		msg, run, err = h.conversations.SendMessage(r.Context(), h.ownerID, r.PathValue("id"), body.Body, r.Header.Get(idempotencyHeader))
	} else {
		msg, run, err = h.conversations.SendTaskMessage(r.Context(), h.ownerID, body.TaskID, r.PathValue("id"), body.Body, r.Header.Get(idempotencyHeader))
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sendMessageResponse{Message: messageOf(msg), Run: runOf(run)})
}

func (h *handler) getRun(w http.ResponseWriter, r *http.Request) {
	d, err := h.conversations.GetRun(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if d.Run.TaskID != "" && webSessionOf(r.Context()) != nil {
		writeError(w, http.StatusForbidden, codeForbidden, "task runs require bearer or device authorization")
		return
	}
	writeJSON(w, http.StatusOK, runDetailOf(d))
}

func (h *handler) stopRun(w http.ResponseWriter, r *http.Request) {
	if !h.allowRunSurface(w, r) {
		return
	}
	if err := h.conversations.Stop(r.Context(), h.ownerID, r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// retryRun admits a new run for a stopped or failed run. Retrying with the same key returns the same run.
func (h *handler) retryRun(w http.ResponseWriter, r *http.Request) {
	if !h.allowRunSurface(w, r) {
		return
	}
	var body retryBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	run, err := h.conversations.Retry(r.Context(), h.ownerID, r.PathValue("id"), body.Instructions, r.Header.Get(idempotencyHeader))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, runOf(run))
}

// steerRun gives a queued or running run the owner's guidance. It answers with the continuation run.
func (h *handler) steerRun(w http.ResponseWriter, r *http.Request) {
	if !h.allowRunSurface(w, r) {
		return
	}
	var body steerBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeServiceError(w, err)
		return
	}
	run, err := h.conversations.Steer(r.Context(), h.ownerID, r.PathValue("id"), body.Guidance, r.Header.Get(idempotencyHeader))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, runOf(run))
}

// Cookie sessions retain the pilot's conversation permissions, not the new
// task capability. Read only authorized metadata before a run mutation.
func (h *handler) allowRunSurface(w http.ResponseWriter, r *http.Request) bool {
	if webSessionOf(r.Context()) == nil {
		return true
	}
	run, err := h.conversations.GetRunRecord(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return false
	}
	if run.TaskID != "" {
		writeError(w, http.StatusForbidden, codeForbidden, "task runs require bearer or device authorization")
		return false
	}
	return true
}
