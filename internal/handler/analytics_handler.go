package handler

import (
	"context"
	"net/http"

	"taskservice/internal/domain"
)

// analyticsRepo — аналитические запросы.
type analyticsRepo interface {
	TeamStats(ctx context.Context) ([]domain.TeamStats, error)
	TopCreators(ctx context.Context) ([]domain.TopCreator, error)
	IntegrityViolations(ctx context.Context) ([]domain.IntegrityViolation, error)
}

type AnalyticsHandler struct {
	repo analyticsRepo
}

func NewAnalyticsHandler(repo analyticsRepo) *AnalyticsHandler {
	return &AnalyticsHandler{repo: repo}
}

// TeamStats — GET /api/v1/analytics/team-stats
func (h *AnalyticsHandler) TeamStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.repo.TeamStats(r.Context())
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"team_stats": stats})
}

// TopCreators — GET /api/v1/analytics/top-creators
func (h *AnalyticsHandler) TopCreators(w http.ResponseWriter, r *http.Request) {
	top, err := h.repo.TopCreators(r.Context())
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"top_creators": top})
}

// IntegrityViolations — GET /api/v1/analytics/integrity-violations
func (h *AnalyticsHandler) IntegrityViolations(w http.ResponseWriter, r *http.Request) {
	v, err := h.repo.IntegrityViolations(r.Context())
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"violations": v})
}
