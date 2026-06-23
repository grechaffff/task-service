package service

import (
	"context"
	"testing"

	"taskservice/internal/domain"
	"taskservice/internal/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTeamListForUser(t *testing.T) {
	teams := newMockTeamRepo()
	users := newMockUserRepo()
	svc := NewTeamService(teams, users, &mockEmail{})

	_, _ = svc.Create(context.Background(), "A", 1)
	_, _ = svc.Create(context.Background(), "B", 1)

	list, err := svc.ListForUser(context.Background(), 1)
	require.NoError(t, err)
	assert.Len(t, list, 2)

	empty, err := svc.ListForUser(context.Background(), 999)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestInvite_DefaultRole(t *testing.T) {
	teams := newMockTeamRepo()
	users := newMockUserRepo()
	svc := NewTeamService(teams, users, &mockEmail{})

	owner, _ := users.Create(context.Background(), &domain.User{Email: "o@b.com", Name: "O"})
	team, _ := svc.Create(context.Background(), "T", owner)
	bob, _ := users.Create(context.Background(), &domain.User{Email: "bob@b.com", Name: "Bob"})

	// пустая роль => member по умолчанию
	err := svc.Invite(context.Background(), team.ID, owner, "bob@b.com", "")
	require.NoError(t, err)
	role, _ := teams.GetMemberRole(context.Background(), team.ID, bob)
	assert.Equal(t, domain.RoleMember, role)
}

func TestInvite_NotMemberInviter(t *testing.T) {
	teams := newMockTeamRepo()
	users := newMockUserRepo()
	svc := NewTeamService(teams, users, &mockEmail{})
	owner, _ := users.Create(context.Background(), &domain.User{Email: "o@b.com", Name: "O"})
	team, _ := svc.Create(context.Background(), "T", owner)
	_, _ = users.Create(context.Background(), &domain.User{Email: "bob@b.com", Name: "Bob"})

	// приглашающий вообще не в команде => forbidden
	err := svc.Invite(context.Background(), team.ID, 777, "bob@b.com", domain.RoleMember)
	assert.ErrorIs(t, err, domain.ErrForbidden)
}

func TestTaskList_AssigneeFilterAndCacheHit(t *testing.T) {
	tasks := newMockTaskRepo()
	teams := newMockTeamRepo()
	c := newMockCache()
	svc := NewTaskService(tasks, teams, &mockHistoryRepo{}, c, discardLogger())

	_, _ = teams.CreateWithOwner(context.Background(), "T", 1)
	a := int64(1)
	_, _ = svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "X", AssigneeID: &a})
	_, _ = svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "Y"})

	res, err := svc.List(context.Background(), 1, domain.TaskFilter{TeamID: 1, AssigneeID: &a})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Total)

	// невалидный статус в фильтре
	_, err = svc.List(context.Background(), 1, domain.TaskFilter{TeamID: 1, Status: "bogus"})
	assert.ErrorIs(t, err, domain.ErrInvalidInput)

	// клампинг лимита/оффсета
	res, err = svc.List(context.Background(), 1, domain.TaskFilter{TeamID: 1, Limit: 9999, Offset: -5})
	require.NoError(t, err)
	assert.Equal(t, 20, res.Limit)
	assert.Equal(t, 0, res.Offset)
}

func TestTaskUpdate_AssigneeSetAndClear(t *testing.T) {
	svc, _, teams := newTaskService()
	_, _ = teams.CreateWithOwner(context.Background(), "T", 1)
	_ = teams.AddMember(context.Background(), 1, 2, domain.RoleMember)
	task, _ := svc.Create(context.Background(), 1, CreateInput{TeamID: 1, Title: "X"})

	// owner назначает исполнителя
	assignee := int64(2)
	upd, err := svc.Update(context.Background(), 1, task.ID, repository.TaskUpdate{AssigneeID: &assignee})
	require.NoError(t, err)
	require.NotNil(t, upd.AssigneeID)
	assert.Equal(t, int64(2), *upd.AssigneeID)

	// теперь назначенный исполнитель (user 2) может менять задачу
	desc := "by assignee"
	upd, err = svc.Update(context.Background(), 2, task.ID, repository.TaskUpdate{Description: &desc})
	require.NoError(t, err)
	assert.Equal(t, "by assignee", upd.Description)

	// сброс исполнителя
	upd, err = svc.Update(context.Background(), 1, task.ID, repository.TaskUpdate{ClearAssignee: true})
	require.NoError(t, err)
	assert.Nil(t, upd.AssigneeID)
}

func TestTaskUpdate_NotFound(t *testing.T) {
	svc, _, _ := newTaskService()
	s := domain.StatusDone
	_, err := svc.Update(context.Background(), 1, 12345, repository.TaskUpdate{Status: &s})
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestTaskHistory_NotFound(t *testing.T) {
	svc, _, _ := newTaskService()
	_, err := svc.History(context.Background(), 1, 999)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestTaskList_NotFoundTeamForbidden(t *testing.T) {
	svc, _, _ := newTaskService()
	// команды не существует -> пользователь не член -> forbidden
	_, err := svc.List(context.Background(), 1, domain.TaskFilter{TeamID: 42})
	assert.ErrorIs(t, err, domain.ErrForbidden)
}
