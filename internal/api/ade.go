package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"calango/internal/ade"
	"calango/internal/core"

	"github.com/IAPro-Community/IAPro-SDK/gitops"
)

// registerADE mounts authorized projects (#82) and task worktrees (#83).
func (h *handler) registerADE(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/ade/projects", h.need(core.PermRead, h.listADEProjects))
	mux.HandleFunc("POST /v1/ade/projects", h.need(core.PermWrite, h.createADEProject))
	mux.HandleFunc("GET /v1/ade/projects/{id}", h.need(core.PermRead, h.getADEProject))
	mux.HandleFunc("DELETE /v1/ade/projects/{id}", h.need(core.PermWrite, h.deleteADEProject))
	mux.HandleFunc("GET /v1/ade/worktrees", h.need(core.PermRead, h.listADEWorktrees))
	mux.HandleFunc("POST /v1/ade/worktrees", h.need(core.PermWrite, h.createADEWorktree))
	mux.HandleFunc("GET /v1/ade/worktrees/{id}/diff", h.need(core.PermRead, h.diffADEWorktree))
	mux.HandleFunc("POST /v1/ade/worktrees/{id}/merge", h.need(core.PermWrite, h.mergeADEWorktree))
	mux.HandleFunc("POST /v1/ade/worktrees/{id}/discard", h.need(core.PermWrite, h.discardADEWorktree))
	mux.HandleFunc("GET /v1/ade/worktrees/{id}/files", h.need(core.PermRead, h.listADEFiles))
	mux.HandleFunc("GET /v1/ade/worktrees/{id}/file", h.need(core.PermRead, h.readADEFile))
	mux.HandleFunc("PUT /v1/ade/worktrees/{id}/file", h.need(core.PermWrite, h.writeADEFile))
	mux.HandleFunc("GET /v1/ade/worktrees/{id}/file-diff", h.need(core.PermRead, h.diffADEFile))
}

type adeProjectRequest struct {
	Name        string `json:"name"`
	RepoPath    string `json:"repo_path"`
	DefaultBase string `json:"default_base"`
}

type adeProjectResponse struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	RepoPath    string    `json:"repo_path"`
	DefaultBase string    `json:"default_base"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type adeWorktreeRequest struct {
	ProjectID string `json:"project_id"`
	TaskID    string `json:"task_id"`
	Name      string `json:"name"`
	Base      string `json:"base"`
}

type adeWorktreeResponse struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"project_id"`
	TaskID     string    `json:"task_id"`
	Branch     string    `json:"branch"`
	Path       string    `json:"path"`
	BaseCommit string    `json:"base_commit"`
	State      string    `json:"state"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type adeDiscardRequest struct {
	Confirm bool `json:"confirm"`
}

type adeTreeEntry struct {
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size,omitempty"`
}

type adeFileRequest struct {
	Path string `json:"path"`
}

type adeFileResponse struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type adeFileWriteRequest struct {
	Path     string `json:"path"`
	Expected string `json:"expected"`
	Content  string `json:"content"`
}

type adeFileDiffResponse struct {
	Path string `json:"path"`
	Diff string `json:"diff"`
}

type adeDiffResponse struct {
	WorktreeID string      `json:"worktree_id"`
	Changes    []adeChange `json:"changes"`
}

type adeChange struct {
	Path         string `json:"path"`
	Index        string `json:"index"`
	Worktree     string `json:"worktree"`
	OriginalPath string `json:"original_path,omitempty"`
}

func adeProjectOf(p core.ADEProject) adeProjectResponse {
	return adeProjectResponse{
		ID: p.ID, Name: p.Name, RepoPath: p.RepoPath, DefaultBase: p.DefaultBase,
		CreatedAt: p.CreatedAt.UTC(), UpdatedAt: p.UpdatedAt.UTC(),
	}
}

func adeWorktreeOf(w core.ADEWorktree) adeWorktreeResponse {
	return adeWorktreeResponse{
		ID: w.ID, ProjectID: w.ProjectID, TaskID: w.TaskID, Branch: w.Branch, Path: w.Path,
		BaseCommit: w.BaseCommit, State: w.State, CreatedAt: w.CreatedAt.UTC(), UpdatedAt: w.UpdatedAt.UTC(),
	}
}

// decodeADEBody reads a bounded JSON body. Empty bodies are allowed only when
// allowEmpty is set.
func decodeADEBody(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		return core.ErrInvalidInput
	}
	if len(body) == 0 {
		if allowEmpty {
			return nil
		}
		return core.ErrInvalidInput
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return core.ErrInvalidInput
	}
	return nil
}

func (h *handler) listADEProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.ade.ListProjects(r.Context(), h.ownerID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]adeProjectResponse, 0, len(projects))
	for _, p := range projects {
		out = append(out, adeProjectOf(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) createADEProject(w http.ResponseWriter, r *http.Request) {
	var req adeProjectRequest
	if err := decodeADEBody(w, r, &req, false); err != nil {
		writeServiceError(w, err)
		return
	}
	p, err := h.ade.CreateProject(r.Context(), h.ownerID, req.Name, req.RepoPath, req.DefaultBase)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, adeProjectOf(p))
}

func (h *handler) getADEProject(w http.ResponseWriter, r *http.Request) {
	p, err := h.ade.GetProject(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, adeProjectOf(p))
}

func (h *handler) deleteADEProject(w http.ResponseWriter, r *http.Request) {
	if err := h.ade.DeleteProject(r.Context(), h.ownerID, r.PathValue("id")); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) listADEWorktrees(w http.ResponseWriter, r *http.Request) {
	worktrees, err := h.ade.ListWorktrees(r.Context(), h.ownerID, r.URL.Query().Get("task_id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]adeWorktreeResponse, 0, len(worktrees))
	for _, wt := range worktrees {
		out = append(out, adeWorktreeOf(wt))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) createADEWorktree(w http.ResponseWriter, r *http.Request) {
	var req adeWorktreeRequest
	if err := decodeADEBody(w, r, &req, false); err != nil {
		writeServiceError(w, err)
		return
	}
	wt, err := h.ade.CreateWorktree(r.Context(), h.ownerID, req.ProjectID, req.TaskID, req.Name, req.Base)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, adeWorktreeOf(wt))
}

func (h *handler) diffADEWorktree(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	changes, err := h.ade.Diff(r.Context(), h.ownerID, id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := adeDiffResponse{WorktreeID: id, Changes: make([]adeChange, 0, len(changes))}
	for _, c := range changes {
		out.Changes = append(out.Changes, adeChange{Path: c.Path, Index: c.Index, Worktree: c.Worktree, OriginalPath: c.OriginalPath})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) mergeADEWorktree(w http.ResponseWriter, r *http.Request) {
	wt, err := h.ade.Merge(r.Context(), h.ownerID, r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, adeWorktreeOf(wt))
}

func (h *handler) discardADEWorktree(w http.ResponseWriter, r *http.Request) {
	var req adeDiscardRequest
	if err := decodeADEBody(w, r, &req, true); err != nil {
		writeServiceError(w, err)
		return
	}
	if err := h.ade.Discard(r.Context(), h.ownerID, r.PathValue("id"), req.Confirm); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) listADEFiles(w http.ResponseWriter, r *http.Request) {
	entries, err := h.ade.ListTree(r.Context(), h.ownerID, r.PathValue("id"), 0)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := make([]adeTreeEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, adeTreeEntry{Path: e.Path, Dir: e.Dir, Size: e.Size})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) readADEFile(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	data, err := h.ade.ReadFile(r.Context(), h.ownerID, r.PathValue("id"), path)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, adeFileResponse{Path: path, Content: base64.StdEncoding.EncodeToString(data)})
}

func (h *handler) writeADEFile(w http.ResponseWriter, r *http.Request) {
	var req adeFileWriteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeServiceError(w, err)
		return
	}
	if err := h.ade.WriteFile(r.Context(), h.ownerID, r.PathValue("id"), req.Path, req.Expected, req.Content); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) diffADEFile(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	diff, err := h.ade.FileDiff(r.Context(), h.ownerID, r.PathValue("id"), path)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, adeFileDiffResponse{Path: path, Diff: diff})
}

// adeService is the surface the API needs; *ade.Service implements it.
type adeService interface {
	CreateProject(ctx context.Context, ownerID, name, repoPath, defaultBase string) (core.ADEProject, error)
	ListProjects(ctx context.Context, ownerID string) ([]core.ADEProject, error)
	GetProject(ctx context.Context, ownerID, id string) (core.ADEProject, error)
	DeleteProject(ctx context.Context, ownerID, id string) error
	CreateWorktree(ctx context.Context, ownerID, projectID, taskID, name, base string) (core.ADEWorktree, error)
	ListWorktrees(ctx context.Context, ownerID, taskID string) ([]core.ADEWorktree, error)
	Diff(ctx context.Context, ownerID, id string) ([]gitops.Change, error)
	Merge(ctx context.Context, ownerID, id string) (core.ADEWorktree, error)
	Discard(ctx context.Context, ownerID, id string, confirm bool) error
	ListTree(ctx context.Context, ownerID, id string, limit int) ([]ade.TreeEntry, error)
	ReadFile(ctx context.Context, ownerID, id, path string) ([]byte, error)
	WriteFile(ctx context.Context, ownerID, id, path, expectedBase64, contentBase64 string) error
	FileDiff(ctx context.Context, ownerID, id, path string) (string, error)
}

// Compile-time check that *ade.Service satisfies the API surface.
var _ adeService = (*ade.Service)(nil)
