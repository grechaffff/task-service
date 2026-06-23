package service

import (
	"context"
	"log/slog"
	"strings"

	"taskservice/internal/cache"
	"taskservice/internal/domain"
	"taskservice/internal/repository"
)

type taskRepo interface {
	Create(ctx context.Context, t *domain.Task) (int64, error)
	GetByID(ctx context.Context, id int64) (*domain.Task, error)
	List(ctx context.Context, f domain.TaskFilter) ([]domain.Task, int, error)
	Update(ctx context.Context, taskID, changedBy int64, upd repository.TaskUpdate) (*domain.Task, error)
}

type historyRepo interface {
	ListByTask(ctx context.Context, taskID int64) ([]domain.TaskHistory, error)
}

// taskCache — кеш списков задач (Redis). Интерфейс для подмены в тестах.
type taskCache interface {
	Get(ctx context.Context, key string, dst any) (bool, error)
	Set(ctx context.Context, key string, value any) error
	InvalidateTeam(ctx context.Context, teamID int64) error
}

type TaskService struct {
	tasks   taskRepo
	teams   teamRepo
	history historyRepo
	cache   taskCache
	log     *slog.Logger
}

func NewTaskService(tasks taskRepo, teams teamRepo, history historyRepo, c taskCache, log *slog.Logger) *TaskService {
	return &TaskService{tasks: tasks, teams: teams, history: history, cache: c, log: log}
}

// CreateInput — входные данные для создания задачи.
type CreateInput struct {
	TeamID      int64
	Title       string
	Description string
	Status      string
	AssigneeID  *int64
}

// TaskListResult — задачи + метаданные пагинации.
type TaskListResult struct {
	Tasks  []domain.Task `json:"tasks"`
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
}

// Create — создать задачу. Доступно только члену команды.
func (s *TaskService) Create(ctx context.Context, actorID int64, in CreateInput) (*domain.Task, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return nil, domain.ErrInvalidInput
	}
	if in.Status == "" {
		in.Status = domain.StatusTodo
	}
	if !domain.ValidStatus(in.Status) {
		return nil, domain.ErrInvalidInput
	}

	member, err := s.teams.IsMember(ctx, in.TeamID, actorID)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, domain.ErrForbidden
	}

	t := &domain.Task{
		TeamID:      in.TeamID,
		Title:       in.Title,
		Description: in.Description,
		Status:      in.Status,
		AssigneeID:  in.AssigneeID,
		CreatedBy:   actorID,
	}
	id, err := s.tasks.Create(ctx, t)
	if err != nil {
		return nil, err
	}

	if err := s.cache.InvalidateTeam(ctx, in.TeamID); err != nil {
		s.log.Warn("cache invalidate failed", "team_id", in.TeamID, "err", err)
	}
	return s.tasks.GetByID(ctx, id)
}

// List — фильтрация задач с пагинацией. Результат кешируется в Redis.
func (s *TaskService) List(ctx context.Context, actorID int64, f domain.TaskFilter) (*TaskListResult, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 20
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	if f.Status != "" && !domain.ValidStatus(f.Status) {
		return nil, domain.ErrInvalidInput
	}

	member, err := s.teams.IsMember(ctx, f.TeamID, actorID)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, domain.ErrForbidden
	}

	key := cache.TaskListKey(f.TeamID, f.Status, f.AssigneeID, f.Limit, f.Offset)

	var cached TaskListResult
	if ok, err := s.cache.Get(ctx, key, &cached); err != nil {
		s.log.Warn("cache get failed", "err", err)
	} else if ok {
		return &cached, nil
	}

	tasks, total, err := s.tasks.List(ctx, f)
	if err != nil {
		return nil, err
	}
	res := &TaskListResult{Tasks: tasks, Total: total, Limit: f.Limit, Offset: f.Offset}

	if err := s.cache.Set(ctx, key, res); err != nil {
		s.log.Warn("cache set failed", "err", err)
	}
	return res, nil
}

// Update — обновить задачу с проверкой прав: изменять может создатель,
// исполнитель, а также owner/admin команды.
func (s *TaskService) Update(ctx context.Context, actorID, taskID int64, upd repository.TaskUpdate) (*domain.Task, error) {
	if upd.Status != nil && !domain.ValidStatus(*upd.Status) {
		return nil, domain.ErrInvalidInput
	}

	task, err := s.tasks.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}

	if err := s.authorizeUpdate(ctx, actorID, task); err != nil {
		return nil, err
	}

	updated, err := s.tasks.Update(ctx, taskID, actorID, upd)
	if err != nil {
		return nil, err
	}

	if err := s.cache.InvalidateTeam(ctx, task.TeamID); err != nil {
		s.log.Warn("cache invalidate failed", "team_id", task.TeamID, "err", err)
	}
	return updated, nil
}

func (s *TaskService) authorizeUpdate(ctx context.Context, actorID int64, task *domain.Task) error {
	role, err := s.teams.GetMemberRole(ctx, task.TeamID, actorID)
	if err != nil {
		if err == domain.ErrNotFound {
			return domain.ErrForbidden
		}
		return err
	}
	if role == domain.RoleOwner || role == domain.RoleAdmin {
		return nil
	}
	if task.CreatedBy == actorID {
		return nil
	}
	if task.AssigneeID != nil && *task.AssigneeID == actorID {
		return nil
	}
	return domain.ErrForbidden
}

// History — история изменений задачи. Доступна членам команды.
func (s *TaskService) History(ctx context.Context, actorID, taskID int64) ([]domain.TaskHistory, error) {
	task, err := s.tasks.GetByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	member, err := s.teams.IsMember(ctx, task.TeamID, actorID)
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, domain.ErrForbidden
	}
	return s.history.ListByTask(ctx, taskID)
}
