//go:build integration

package repository

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"taskservice/internal/db"
	"taskservice/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcmysql "github.com/testcontainers/testcontainers-go/modules/mysql"
)

// setupDB поднимает MySQL в контейнере и применяет схему.
func setupDB(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()

	container, err := tcmysql.Run(ctx,
		"mysql:8.0",
		tcmysql.WithDatabase("taskdb"),
		tcmysql.WithUsername("test"),
		tcmysql.WithPassword("test"),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = testcontainers.TerminateContainer(container) })

	dsn, err := container.ConnectionString(ctx, "parseTime=true", "multiStatements=true")
	require.NoError(t, err)

	conn, err := sql.Open("mysql", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	// Ждём готовности.
	require.Eventually(t, func() bool {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return conn.PingContext(c) == nil
	}, 60*time.Second, time.Second)

	schema, err := os.ReadFile("../../migrations/001_init.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.ExecStatements(ctx, conn, string(schema)))

	return conn
}

func seedUser(t *testing.T, r *UserRepository, email, name string) int64 {
	t.Helper()
	id, err := r.Create(context.Background(), &domain.User{Email: email, PasswordHash: "x", Name: name})
	require.NoError(t, err)
	return id
}

func TestIntegration_UserAndTeam(t *testing.T) {
	conn := setupDB(t)
	ctx := context.Background()

	users := NewUserRepository(conn)
	teams := NewTeamRepository(conn)

	uid := seedUser(t, users, "owner@b.com", "Owner")

	// дубликат email -> ErrAlreadyExists
	_, err := users.Create(ctx, &domain.User{Email: "owner@b.com", PasswordHash: "x", Name: "Dup"})
	assert.ErrorIs(t, err, domain.ErrAlreadyExists)

	team, err := teams.CreateWithOwner(ctx, "Alpha", uid)
	require.NoError(t, err)

	role, err := teams.GetMemberRole(ctx, team.ID, uid)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleOwner, role)

	list, err := teams.ListByUser(ctx, uid)
	require.NoError(t, err)
	assert.Len(t, list, 1)
}

func TestIntegration_TaskUpdateWritesHistory(t *testing.T) {
	conn := setupDB(t)
	ctx := context.Background()

	users := NewUserRepository(conn)
	teams := NewTeamRepository(conn)
	tasks := NewTaskRepository(conn)
	hist := NewHistoryRepository(conn)

	uid := seedUser(t, users, "owner@b.com", "Owner")
	team, _ := teams.CreateWithOwner(ctx, "Alpha", uid)

	tid, err := tasks.Create(ctx, &domain.Task{
		TeamID: team.ID, Title: "Initial", Status: domain.StatusTodo, CreatedBy: uid,
	})
	require.NoError(t, err)

	newTitle := "Updated"
	newStatus := domain.StatusDone
	updated, err := tasks.Update(ctx, tid, uid, TaskUpdate{Title: &newTitle, Status: &newStatus})
	require.NoError(t, err)
	assert.Equal(t, "Updated", updated.Title)
	assert.Equal(t, domain.StatusDone, updated.Status)

	// История должна содержать 2 записи (title + status).
	h, err := hist.ListByTask(ctx, tid)
	require.NoError(t, err)
	assert.Len(t, h, 2)
}

func TestIntegration_Pagination(t *testing.T) {
	conn := setupDB(t)
	ctx := context.Background()

	users := NewUserRepository(conn)
	teams := NewTeamRepository(conn)
	tasks := NewTaskRepository(conn)

	uid := seedUser(t, users, "o@b.com", "O")
	team, _ := teams.CreateWithOwner(ctx, "Alpha", uid)
	for i := 0; i < 5; i++ {
		_, err := tasks.Create(ctx, &domain.Task{TeamID: team.ID, Title: "T", Status: domain.StatusTodo, CreatedBy: uid})
		require.NoError(t, err)
	}

	page, total, err := tasks.List(ctx, domain.TaskFilter{TeamID: team.ID, Limit: 2, Offset: 0})
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Len(t, page, 2)
}

// Проверяем все три аналитических запроса.
func TestIntegration_AnalyticsQueries(t *testing.T) {
	conn := setupDB(t)
	ctx := context.Background()

	users := NewUserRepository(conn)
	teams := NewTeamRepository(conn)
	tasks := NewTaskRepository(conn)
	analytics := NewAnalyticsRepository(conn)

	owner := seedUser(t, users, "owner@b.com", "Owner")
	member := seedUser(t, users, "member@b.com", "Member")
	outsider := seedUser(t, users, "outsider@b.com", "Outsider")

	team, _ := teams.CreateWithOwner(ctx, "Alpha", owner)
	require.NoError(t, teams.AddMember(ctx, team.ID, member, domain.RoleMember))

	// Owner создаёт 3 задачи, member — 1. Две из них done.
	for i := 0; i < 3; i++ {
		_, err := tasks.Create(ctx, &domain.Task{TeamID: team.ID, Title: "O", Status: domain.StatusTodo, CreatedBy: owner})
		require.NoError(t, err)
	}
	doneTask, err := tasks.Create(ctx, &domain.Task{TeamID: team.ID, Title: "M", Status: domain.StatusTodo, CreatedBy: member})
	require.NoError(t, err)
	done := domain.StatusDone
	_, err = tasks.Update(ctx, doneTask, member, TaskUpdate{Status: &done})
	require.NoError(t, err)

	// (а) TeamStats: 2 участника, 1 done за 7 дней.
	stats, err := analytics.TeamStats(ctx)
	require.NoError(t, err)
	require.Len(t, stats, 1)
	assert.Equal(t, 2, stats[0].MembersCount)
	assert.Equal(t, 1, stats[0].DoneLast7Days)

	// (б) TopCreators: owner на 1 месте (3 задачи), member на 2 (1 задача).
	top, err := analytics.TopCreators(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(top), 2)
	assert.Equal(t, owner, top[0].UserID)
	assert.Equal(t, 3, top[0].TaskCount)
	assert.Equal(t, 1, top[0].Rank)

	// (в) IntegrityViolations: назначим задачу на outsider (не члена команды).
	assignTask, err := tasks.Create(ctx, &domain.Task{TeamID: team.ID, Title: "Bad", Status: domain.StatusTodo, CreatedBy: owner})
	require.NoError(t, err)
	_, err = tasks.Update(ctx, assignTask, owner, TaskUpdate{AssigneeID: &outsider})
	require.NoError(t, err)

	violations, err := analytics.IntegrityViolations(ctx)
	require.NoError(t, err)
	require.Len(t, violations, 1)
	assert.Equal(t, assignTask, violations[0].TaskID)
	assert.Equal(t, outsider, violations[0].AssigneeID)
}
