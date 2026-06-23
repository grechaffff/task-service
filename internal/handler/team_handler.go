package handler

import (
	"net/http"
	"strconv"

	"taskservice/internal/middleware"
	"taskservice/internal/service"

	"github.com/go-chi/chi/v5"
)

type TeamHandler struct {
	teams *service.TeamService
}

func NewTeamHandler(teams *service.TeamService) *TeamHandler {
	return &TeamHandler{teams: teams}
}

type createTeamRequest struct {
	Name string `json:"name"`
}

type inviteRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

// Create — POST /api/v1/teams (создатель становится owner)
func (h *TeamHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())
	var req createTeamRequest
	if err := decodeJSON(r, &req); err != nil {
		mapError(w, err)
		return
	}
	team, err := h.teams.Create(r.Context(), req.Name, userID)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, team)
}

// List — GET /api/v1/teams (команды пользователя)
func (h *TeamHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())
	teams, err := h.teams.ListForUser(r.Context(), userID)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"teams": teams})
}

// Invite — POST /api/v1/teams/{id}/invite (только owner/admin)
func (h *TeamHandler) Invite(w http.ResponseWriter, r *http.Request) {
	userID, _ := middleware.UserID(r.Context())
	teamID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid team id")
		return
	}
	var req inviteRequest
	if err := decodeJSON(r, &req); err != nil {
		mapError(w, err)
		return
	}
	if err := h.teams.Invite(r.Context(), teamID, userID, req.Email, req.Role); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "invited"})
}
