package handler

import (
	"log/slog"
	"net/http"

	"taskservice/internal/middleware"
	"taskservice/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Deps — зависимости для сборки роутера.
type Deps struct {
	Auth      *AuthHandler
	Team      *TeamHandler
	Task      *TaskHandler
	Analytics *AnalyticsHandler
	Token     *service.TokenManager
	RateLimit *middleware.RateLimiter
	Logger    *slog.Logger
}

// NewRouter собирает chi-роутер со всеми эндпоинтами и middleware.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.Recoverer(d.Logger))
	r.Use(middleware.Logger(d.Logger))
	r.Use(middleware.Metrics)

	// Служебные эндпоинты.
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Handle("/metrics", promhttp.Handler())

	r.Route("/api/v1", func(r chi.Router) {
		// Публичные эндпоинты.
		r.Post("/register", d.Auth.Register)
		r.Post("/login", d.Auth.Login)

		// Защищённые эндпоинты (JWT + rate limit).
		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(d.Token))
			r.Use(d.RateLimit.Middleware)

			// Команды.
			r.Post("/teams", d.Team.Create)
			r.Get("/teams", d.Team.List)
			r.Post("/teams/{id}/invite", d.Team.Invite)

			// Задачи.
			r.Post("/tasks", d.Task.Create)
			r.Get("/tasks", d.Task.List)
			r.Put("/tasks/{id}", d.Task.Update)
			r.Get("/tasks/{id}/history", d.Task.History)

			// Аналитика (сложные SQL, п.4).
			r.Get("/analytics/team-stats", d.Analytics.TeamStats)
			r.Get("/analytics/top-creators", d.Analytics.TopCreators)
			r.Get("/analytics/integrity-violations", d.Analytics.IntegrityViolations)
		})
	})

	return r
}
