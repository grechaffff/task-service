package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"taskservice/internal/domain"
)

type TaskRepository struct {
	db *sql.DB
}

func NewTaskRepository(db *sql.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

func (r *TaskRepository) Create(ctx context.Context, t *domain.Task) (int64, error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO tasks (team_id, title, description, status, assignee_id, created_by)
		VALUES (?, ?, ?, ?, ?, ?)`,
		t.TeamID, t.Title, t.Description, t.Status, t.AssigneeID, t.CreatedBy)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *TaskRepository) GetByID(ctx context.Context, id int64) (*domain.Task, error) {
	var t domain.Task
	err := r.db.QueryRowContext(ctx, `
		SELECT id, team_id, title, description, status, assignee_id, created_by, created_at, updated_at
		FROM tasks WHERE id = ?`, id).
		Scan(&t.ID, &t.TeamID, &t.Title, &t.Description, &t.Status,
			&t.AssigneeID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// List возвращает отфильтрованный срез задач и общее число записей.
// Пагинация выполняется на уровне БД через LIMIT/OFFSET.
func (r *TaskRepository) List(ctx context.Context, f domain.TaskFilter) ([]domain.Task, int, error) {
	where := "WHERE team_id = ?"
	args := []any{f.TeamID}

	if f.Status != "" {
		where += " AND status = ?"
		args = append(args, f.Status)
	}
	if f.AssigneeID != nil {
		where += " AND assignee_id = ?"
		args = append(args, *f.AssigneeID)
	}

	var total int
	if err := r.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM tasks "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT id, team_id, title, description, status, assignee_id, created_by, created_at, updated_at
		FROM tasks ` + where + " ORDER BY id DESC LIMIT ? OFFSET ?"
	args = append(args, f.Limit, f.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	tasks := make([]domain.Task, 0)
	for rows.Next() {
		var t domain.Task
		if err := rows.Scan(&t.ID, &t.TeamID, &t.Title, &t.Description, &t.Status,
			&t.AssigneeID, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, 0, err
		}
		tasks = append(tasks, t)
	}
	return tasks, total, rows.Err()
}

// TaskUpdate — изменяемые поля задачи (nil = не менять).
type TaskUpdate struct {
	Title         *string
	Description   *string
	Status        *string
	AssigneeID    *int64
	ClearAssignee bool // true => явно сбросить assignee в NULL
}

// Update применяет изменения и пишет аудит в task_history в одной транзакции.
// Возвращает обновлённую задачу.
func (r *TaskRepository) Update(ctx context.Context, taskID, changedBy int64, upd TaskUpdate) (*domain.Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Блокируем строку и читаем текущее состояние.
	var cur domain.Task
	err = tx.QueryRowContext(ctx, `
		SELECT id, team_id, title, description, status, assignee_id, created_by, created_at, updated_at
		FROM tasks WHERE id = ? FOR UPDATE`, taskID).
		Scan(&cur.ID, &cur.TeamID, &cur.Title, &cur.Description, &cur.Status,
			&cur.AssigneeID, &cur.CreatedBy, &cur.CreatedAt, &cur.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	set := []string{}
	args := []any{}
	type histEntry struct {
		field  string
		oldVal *string
		newVal *string
	}
	var hist []histEntry

	if upd.Title != nil && *upd.Title != cur.Title {
		set = append(set, "title = ?")
		args = append(args, *upd.Title)
		hist = append(hist, histEntry{"title", strPtr(cur.Title), strPtr(*upd.Title)})
	}
	if upd.Description != nil && *upd.Description != cur.Description {
		set = append(set, "description = ?")
		args = append(args, *upd.Description)
		hist = append(hist, histEntry{"description", strPtr(cur.Description), strPtr(*upd.Description)})
	}
	if upd.Status != nil && *upd.Status != cur.Status {
		set = append(set, "status = ?")
		args = append(args, *upd.Status)
		hist = append(hist, histEntry{"status", strPtr(cur.Status), strPtr(*upd.Status)})
	}

	// assignee: либо новое значение, либо явный сброс в NULL.
	switch {
	case upd.ClearAssignee:
		if cur.AssigneeID != nil {
			set = append(set, "assignee_id = NULL")
			hist = append(hist, histEntry{"assignee_id", int64Ptr(cur.AssigneeID), nil})
		}
	case upd.AssigneeID != nil:
		if cur.AssigneeID == nil || *cur.AssigneeID != *upd.AssigneeID {
			set = append(set, "assignee_id = ?")
			args = append(args, *upd.AssigneeID)
			hist = append(hist, histEntry{"assignee_id", int64Ptr(cur.AssigneeID), strPtr(strconv.FormatInt(*upd.AssigneeID, 10))})
		}
	}

	if len(set) == 0 {
		// Изменений нет — возвращаем текущее состояние.
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return &cur, nil
	}

	query := "UPDATE tasks SET " + join(set, ", ") + " WHERE id = ?"
	args = append(args, taskID)
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return nil, err
	}

	for _, h := range hist {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO task_history (task_id, changed_by, field_changed, old_value, new_value)
			VALUES (?, ?, ?, ?, ?)`,
			taskID, changedBy, h.field, h.oldVal, h.newVal); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, taskID)
}

func strPtr(s string) *string { return &s }

func int64Ptr(p *int64) *string {
	if p == nil {
		return nil
	}
	s := fmt.Sprintf("%d", *p)
	return &s
}

func join(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}
