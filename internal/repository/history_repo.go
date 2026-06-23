package repository

import (
	"context"
	"database/sql"

	"taskservice/internal/domain"
)

type HistoryRepository struct {
	db *sql.DB
}

func NewHistoryRepository(db *sql.DB) *HistoryRepository {
	return &HistoryRepository{db: db}
}

// ListByTask возвращает историю изменений задачи в хронологическом порядке.
func (r *HistoryRepository) ListByTask(ctx context.Context, taskID int64) ([]domain.TaskHistory, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, task_id, changed_by, field_changed, old_value, new_value, changed_at
		FROM task_history
		WHERE task_id = ?
		ORDER BY changed_at, id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	history := make([]domain.TaskHistory, 0)
	for rows.Next() {
		var h domain.TaskHistory
		if err := rows.Scan(&h.ID, &h.TaskID, &h.ChangedBy, &h.FieldChanged,
			&h.OldValue, &h.NewValue, &h.ChangedAt); err != nil {
			return nil, err
		}
		history = append(history, h)
	}
	return history, rows.Err()
}
