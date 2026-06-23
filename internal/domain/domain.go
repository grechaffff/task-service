package domain

import (
	"errors"
	"time"
)

// Доменные ошибки — сервисный слой возвращает их, handler мапит на HTTP-коды.
var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
	ErrInvalidInput  = errors.New("invalid input")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrForbidden     = errors.New("forbidden")
	ErrEmailService  = errors.New("email service unavailable")
)

// Роли участника команды.
const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// Статусы задачи.
const (
	StatusTodo       = "todo"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
)

func ValidStatus(s string) bool {
	switch s {
	case StatusTodo, StatusInProgress, StatusDone:
		return true
	}
	return false
}

func ValidRole(r string) bool {
	switch r {
	case RoleOwner, RoleAdmin, RoleMember:
		return true
	}
	return false
}

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Name         string    `json:"name"`
	CreatedAt    time.Time `json:"created_at"`
}

type Team struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedBy int64     `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

type TeamMember struct {
	ID        int64     `json:"id"`
	TeamID    int64     `json:"team_id"`
	UserID    int64     `json:"user_id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type Task struct {
	ID          int64     `json:"id"`
	TeamID      int64     `json:"team_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	AssigneeID  *int64    `json:"assignee_id"`
	CreatedBy   int64     `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type TaskHistory struct {
	ID           int64     `json:"id"`
	TaskID       int64     `json:"task_id"`
	ChangedBy    int64     `json:"changed_by"`
	FieldChanged string    `json:"field_changed"`
	OldValue     *string   `json:"old_value"`
	NewValue     *string   `json:"new_value"`
	ChangedAt    time.Time `json:"changed_at"`
}

type TaskComment struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	UserID    int64     `json:"user_id"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

// TaskFilter — параметры фильтрации/пагинации для GET /tasks.
type TaskFilter struct {
	TeamID     int64
	Status     string
	AssigneeID *int64
	Limit      int
	Offset     int
}

// --- Результаты аналитических запросов ---

// TeamStats — команда, число участников и число задач done за 7 дней.
type TeamStats struct {
	TeamID        int64  `json:"team_id"`
	TeamName      string `json:"team_name"`
	MembersCount  int    `json:"members_count"`
	DoneLast7Days int    `json:"done_last_7_days"`
}

// TopCreator — топ-N пользователей по числу созданных задач в команде.
type TopCreator struct {
	TeamID    int64  `json:"team_id"`
	TeamName  string `json:"team_name"`
	UserID    int64  `json:"user_id"`
	UserName  string `json:"user_name"`
	TaskCount int    `json:"task_count"`
	Rank      int    `json:"rank"`
}

// IntegrityViolation — задача, где assignee не состоит в её команде.
type IntegrityViolation struct {
	TaskID     int64  `json:"task_id"`
	Title      string `json:"title"`
	TeamID     int64  `json:"team_id"`
	AssigneeID int64  `json:"assignee_id"`
}
