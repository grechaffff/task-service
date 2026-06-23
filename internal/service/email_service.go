package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"taskservice/internal/config"
	"taskservice/internal/domain"

	"github.com/sony/gobreaker"
)

// EmailSender — абстракция внешнего email-сервиса (для подмены в тестах).
type EmailSender interface {
	SendInvite(ctx context.Context, to string, teamName string) error
}

// mockTransport имитирует сетевой вызов внешнего сервиса.
type mockTransport struct {
	failRate float64
	failAll  bool // для тестов: всегда падать
}

func (m *mockTransport) call(_ context.Context, _ string) error {
	if m.failAll || m.failRate >= 1.0 {
		return errors.New("email service: upstream error")
	}
	return nil
}

// EmailService оборачивает вызов внешнего сервиса circuit breaker'ом.
type EmailService struct {
	cb        *gobreaker.CircuitBreaker
	transport *mockTransport
	log       *slog.Logger
}

func NewEmailService(cfg config.EmailConfig, log *slog.Logger) *EmailService {
	transport := &mockTransport{failRate: cfg.FailRate}

	settings := gobreaker.Settings{
		Name:        "email-service",
		MaxRequests: 1,                // пробных запросов в half-open
		Interval:    60 * time.Second, // окно сброса счётчиков в closed
		Timeout:     30 * time.Second, // как долго держим open до half-open
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			// размыкаем после 3 последовательных сбоев
			return counts.ConsecutiveFailures >= 3
		},
		OnStateChange: func(name string, from, to gobreaker.State) {
			log.Warn("circuit breaker state changed",
				"name", name, "from", from.String(), "to", to.String())
		},
	}

	return &EmailService{
		cb:        gobreaker.NewCircuitBreaker(settings),
		transport: transport,
		log:       log,
	}
}

// SendInvite отправляет приглашение через circuit breaker.
// При разомкнутой цепи или ошибке upstream возвращает domain.ErrEmailService.
func (s *EmailService) SendInvite(ctx context.Context, to string, teamName string) error {
	_, err := s.cb.Execute(func() (any, error) {
		return nil, s.transport.call(ctx, to)
	})
	if err != nil {
		s.log.Warn("send invite failed", "to", to, "team", teamName, "err", err)
		return domain.ErrEmailService
	}
	s.log.Info("invite email sent", "to", to, "team", teamName)
	return nil
}

// State возвращает текущее состояние circuit breaker (для тестов/диагностики).
func (s *EmailService) State() gobreaker.State {
	return s.cb.State()
}
