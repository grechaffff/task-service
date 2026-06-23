package repository

import (
	"context"
	"database/sql"

	"taskservice/internal/domain"
)

type AnalyticsRepository struct {
	db *sql.DB
}

func NewAnalyticsRepository(db *sql.DB) *AnalyticsRepository {
	return &AnalyticsRepository{db: db}
}

// TeamStats возвращает по каждой команде её название, число участников
// и число задач в статусе done за последние 7 дней.
func (r *AnalyticsRepository) TeamStats(ctx context.Context) ([]domain.TeamStats, error) {
	const q = `
		SELECT
			t.id,
			t.name,
			COUNT(DISTINCT tm.user_id) AS members_count,
			COUNT(DISTINCT CASE
				WHEN tk.status = 'done' AND tk.updated_at >= (NOW() - INTERVAL 7 DAY)
				THEN tk.id
			END) AS done_last_7_days
		FROM teams t
		LEFT JOIN team_members tm ON tm.team_id = t.id
		LEFT JOIN tasks tk        ON tk.team_id = t.id
		GROUP BY t.id, t.name
		ORDER BY t.id`

	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.TeamStats, 0)
	for rows.Next() {
		var s domain.TeamStats
		if err := rows.Scan(&s.TeamID, &s.TeamName, &s.MembersCount, &s.DoneLast7Days); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// TopCreators возвращает топ-3 пользователей по числу созданных задач
// в каждой команде за последний месяц.
func (r *AnalyticsRepository) TopCreators(ctx context.Context) ([]domain.TopCreator, error) {
	const q = `
		WITH creator_counts AS (
			SELECT
				tk.team_id,
				tk.created_by AS user_id,
				COUNT(*)      AS task_count
			FROM tasks tk
			WHERE tk.created_at >= (NOW() - INTERVAL 1 MONTH)
			GROUP BY tk.team_id, tk.created_by
		),
		ranked AS (
			SELECT
				cc.team_id,
				cc.user_id,
				cc.task_count,
				ROW_NUMBER() OVER (
					PARTITION BY cc.team_id
					ORDER BY cc.task_count DESC, cc.user_id ASC
				) AS rnk
			FROM creator_counts cc
		)
		SELECT
			r.team_id,
			t.name,
			r.user_id,
			u.name,
			r.task_count,
			r.rnk
		FROM ranked r
		JOIN teams t ON t.id = r.team_id
		JOIN users u ON u.id = r.user_id
		WHERE r.rnk <= 3
		ORDER BY r.team_id, r.rnk`

	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.TopCreator, 0)
	for rows.Next() {
		var c domain.TopCreator
		if err := rows.Scan(&c.TeamID, &c.TeamName, &c.UserID, &c.UserName, &c.TaskCount, &c.Rank); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// IntegrityViolations находит задачи, где assignee не состоит в команде задачи.
func (r *AnalyticsRepository) IntegrityViolations(ctx context.Context) ([]domain.IntegrityViolation, error) {
	const q = `
		SELECT
			tk.id,
			tk.title,
			tk.team_id,
			tk.assignee_id
		FROM tasks tk
		LEFT JOIN team_members tm
			ON tm.team_id = tk.team_id
			AND tm.user_id = tk.assignee_id
		WHERE tk.assignee_id IS NOT NULL
		  AND tm.user_id IS NULL
		ORDER BY tk.id`

	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.IntegrityViolation, 0)
	for rows.Next() {
		var v domain.IntegrityViolation
		var assignee sql.NullInt64
		if err := rows.Scan(&v.TaskID, &v.Title, &v.TeamID, &assignee); err != nil {
			return nil, err
		}
		v.AssigneeID = assignee.Int64
		out = append(out, v)
	}
	return out, rows.Err()
}
