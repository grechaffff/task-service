package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"taskservice/internal/cache"
	"taskservice/internal/config"
	"taskservice/internal/db"
	"taskservice/internal/handler"
	"taskservice/internal/middleware"
	"taskservice/internal/repository"
	"taskservice/internal/service"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	log.Info("config loaded")

	// MySQL + пул соединений.
	mysqlDB, err := db.NewMySQL(cfg.MySQL)
	if err != nil {
		return fmt.Errorf("mysql: %w", err)
	}
	defer mysqlDB.Close()
	log.Info("mysql connected")

	if err := db.RunMigrations(mysqlDB, "migrations"); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	log.Info("migrations applied")

	// Redis + кеш.
	redisClient, err := db.NewRedis(cfg.Redis)
	if err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	defer redisClient.Close()
	log.Info("redis connected")
	taskCache := cache.New(redisClient, cfg.Cache.TaskListTTL)

	// Репозитории.
	userRepo := repository.NewUserRepository(mysqlDB)
	teamRepo := repository.NewTeamRepository(mysqlDB)
	taskRepo := repository.NewTaskRepository(mysqlDB)
	historyRepo := repository.NewHistoryRepository(mysqlDB)
	analyticsRepo := repository.NewAnalyticsRepository(mysqlDB)

	// Сервисы.
	tokenManager := service.NewTokenManager(cfg.JWT.Secret, cfg.JWT.TTL)
	emailService := service.NewEmailService(cfg.Email, log)
	authService := service.NewAuthService(userRepo, tokenManager)
	teamService := service.NewTeamService(teamRepo, userRepo, emailService)
	taskService := service.NewTaskService(taskRepo, teamRepo, historyRepo, taskCache, log)

	// Хендлеры + роутер.
	deps := handler.Deps{
		Auth:      handler.NewAuthHandler(authService),
		Team:      handler.NewTeamHandler(teamService),
		Task:      handler.NewTaskHandler(taskService),
		Analytics: handler.NewAnalyticsHandler(analyticsRepo),
		Token:     tokenManager,
		RateLimit: middleware.NewRateLimiter(cfg.RateLimit.RequestsPerMinute),
		Logger:    log,
	}
	router := handler.NewRouter(deps)

	srv := &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Запуск сервера.
	serverErr := make(chan error, 1)
	go func() {
		log.Info("server listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		return fmt.Errorf("server: %w", err)
	case sig := <-stop:
		log.Info("shutdown signal received", "signal", sig.String())
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	log.Info("server stopped gracefully")

	// Дренаж: даём активным соединениям завершиться.
	time.Sleep(100 * time.Millisecond)
	return nil
}
