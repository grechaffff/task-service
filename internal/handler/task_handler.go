package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"

	"taskservice/internal/domain"
	"taskservice/internal/middleware"
	"taskservice/internal/repository"
	"taskservice/internal/service"

	"github.com/go-chi/chi/v5"
)

type TaskHandler struct {
	tasks *service.TaskService
}

func NewTaskHandler(tasks *service.TaskService) *TaskHandler {
	return &TaskHandler{tasks: tasks}
}

type createTaskRequest struct {
	TeamID      int64  `json:"team_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	AssigneeID  *int64 `json:"assignee_id"`
}

type updateTaskRequest struct {
	Title       *string         `json:"title"`
	Description *string         `json:"description"`
	Status      *string         `json:"status"`
	AssigneeID  json.RawMessage `json:"assignee_id"`
}

// Create — POST /api/v1/tasks
func (h *TaskHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())
	var req createTaskRequest
	if err := decodeJSON(r, &req); err != nil {
		mapError(w, err)
		return
	}
	task, err := h.tasks.Create(r.Context(), userID, service.CreateInput{
		TeamID:      req.TeamID,
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
		AssigneeID:  req.AssigneeID,
	})
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

// List — GET /api/v1/tasks?team_id=1&status=todo&assignee_id=5&limit=20&offset=0
func (h *TaskHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())

	q := r.URL.Query()
	teamID, err := strconv.ParseInt(q.Get("team_id"), 10, 64)
	if err != nil || teamID <= 0 {
		writeError(w, http.StatusBadRequest, "team_id is required")
		return
	}

	f := domain.TaskFilter{
		TeamID: teamID,
		Status: q.Get("status"),
		Limit:  atoiDefault(q.Get("limit"), 20),
		Offset: atoiDefault(q.Get("offset"), 0),
	}
	if a := q.Get("assignee_id"); a != "" {
		id, err := strconv.ParseInt(a, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid assignee_id")
			return
		}
		f.AssigneeID = &id
	}

	res, err := h.tasks.List(r.Context(), userID, f)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// Update — PUT /api/v1/tasks/{id}
func (h *TaskHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())
	taskID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}

	var req updateTaskRequest
	if err := decodeJSON(r, &req); err != nil {
		mapError(w, err)
		return
	}

	upd := repository.TaskUpdate{
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
	}
	// assignee_id: отсутствует => не менять; null => сбросить; число => назначить.
	if req.AssigneeID != nil {
		if bytes.Equal(bytes.TrimSpace(req.AssigneeID), []byte("null")) {
			upd.ClearAssignee = true
		} else {
			var id int64
			if err := json.Unmarshal(req.AssigneeID, &id); err != nil {
				writeError(w, http.StatusBadRequest, "invalid assignee_id")
				return
			}
			upd.AssigneeID = &id
		}
	}

	task, err := h.tasks.Update(r.Context(), userID, taskID, upd)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

// History — GET /api/v1/tasks/{id}/history
func (h *TaskHandler) History(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())
	taskID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	history, err := h.tasks.History(r.Context(), userID, taskID)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": history})
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
