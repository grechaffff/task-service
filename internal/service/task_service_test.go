package service

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"taskservice/internal/domain"
	"taskservice/internal/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTaskService() (*TaskService, *mockTaskRepo, *mockTeamRepo) {
	tasks := newMockTaskRepo()
	teams := newMockTeamRepo()
	hist := &mockHistoryRepo{}
	c := newMockCache()
	return NewTaskService(tasks, teams, hist, c, discardLogger()), tasks, teams
}

func TestTaskCreate_RequiresMembership(t *testing.T) {
	svc, _, teams := newTaskService()
	_, _ = teams.CreateWithOwner(context.Background(), "Team", 1) // team 1, owner=1

	// Не член команды.
	_, err := svc.Create(context.Background(), 99, CreateInput{TeamID: 1, Title: "X"})
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// Член команды.
	task, err := svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "X"})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusTodo, task.Status) // дефолтный статус
	assert.Equal(t, int64(1), task.CreatedBy)
}

func TestTaskCreate_Validation(t *testing.T) {
	svc, _, teams := newTaskService()
	_, _ = teams.CreateWithOwner(context.Background(), "Team", 1)

	_, err := svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "  "})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)

	_, err = svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "ok", Status: "bogus"})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
}

func TestTaskUpdate_Authorization(t *testing.T) {
	svc, _, teams := newTaskService()
	_, _ = teams.CreateWithOwner(context.Background(), "Team", 1) // owner=1
	_ = teams.AddMember(context.Background(), 1, 2, domain.RoleMember)
	_ = teams.AddMember(context.Background(), 1, 3, domain.RoleMember)

	// Задачу создал user 2.
	task, err := svc.Create(context.Background(), 2, CreateInput{TeamID: 1, Title: "X"})
	require.NoError(t, err)

	newStatus := domain.StatusDone

	// user 3 (просто member, не создатель/исполнитель) — нельзя.
	_, err = svc.Update(context.Background(), 3, task.ID, repository.TaskUpdate{Status: &newStatus})
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// создатель (user 2) — можно.
	updated, err := svc.Update(context.Background(), 2, task.ID, repository.TaskUpdate{Status: &newStatus})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusDone, updated.Status)

	// owner (user 1) — можно.
	back := domain.StatusTodo
	updated, err = svc.Update(context.Background(), 1, task.ID, repository.TaskUpdate{Status: &back})
	require.NoError(t, err)
	assert.Equal(t, domain.StatusTodo, updated.Status)
}

func TestTaskUpdate_InvalidStatus(t *testing.T) {
	svc, _, teams := newTaskService()
	_, _ = teams.CreateWithOwner(context.Background(), "Team", 1)
	task, _ := svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "X"})

	bad := "nonsense"
	_, err := svc.Update(context.Background(), 1, task.ID, repository.TaskUpdate{Status: &bad})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
}

func TestTaskList_FilterAndMembership(t *testing.T) {
	svc, _, teams := newTaskService()
	_, _ = teams.CreateWithOwner(context.Background(), "Team", 1)
	_, _ = svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "A", Status: domain.StatusTodo})
	_, _ = svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "B", Status: domain.StatusDone})

	// не член — forbidden
	_, err := svc.List(context.Background(), 77, domain.TaskFilter{TeamID: 1})
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// фильтр по статусу
	res, err := svc.List(context.Background(), 1, domain.TaskFilter{TeamID: 1, Status: domain.StatusDone})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Total)
	assert.Equal(t, 20, res.Limit) // дефолтный лимит
}

func TestTaskHistory_Membership(t *testing.T) {
	svc, _, teams := newTaskService()
	_, _ = teams.CreateWithOwner(context.Background(), "Team", 1)
	task, _ := svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "A"})

	_, err := svc.History(context.Background(), 5, task.ID)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	h, err := svc.History(context.Background(), 1, task.ID)
	require.NoError(t, err)
	assert.NotNil(t, h)
}
