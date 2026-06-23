package service

import (
	"context"
	"testing"

	"taskservice/internal/config"
	"taskservice/internal/domain"

	"github.com/sony/gobreaker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Circuit breaker размыкается после серии сбоев и начинает быстро отклонять вызовы.
func TestEmailService_CircuitBreakerOpens(t *testing.T) {
	svc := NewEmailService(config.EmailConfig{}, discardLogger())
	// Принудительно ломаем транспорт.
	svc.transport.failAll = true

	ctx := context.Background()

	// До размыкания: вызовы возвращают ErrEmailService, цепь closed.
	for i := 0; i < 3; i++ {
		err := svc.SendInvite(ctx, "a@b.com", "Team")
		assert.ErrorIs(t, err, domain.ErrEmailService)
	}

	// После 3 последовательных сбоев цепь должна разомкнуться.
	assert.Equal(t, gobreaker.StateOpen, svc.State())

	// В open-состоянии вызов сразу отклоняется (fail-fast).
	err := svc.SendInvite(ctx, "a@b.com", "Team")
	assert.ErrorIs(t, err, domain.ErrEmailService)
}

func TestEmailService_Success(t *testing.T) {
	svc := NewEmailService(config.EmailConfig{}, discardLogger())
	err := svc.SendInvite(context.Background(), "a@b.com", "Team")
	require.NoError(t, err)
	assert.Equal(t, gobreaker.StateClosed, svc.State())
}
