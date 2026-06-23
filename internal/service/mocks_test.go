package service

import (
	"context"
	"sync"

	"taskservice/internal/domain"
	"taskservice/internal/repository"
)

// --- mock userRepo ---

type mockUserRepo struct {
	mu     sync.Mutex
	byID   map[int64]*domain.User
	byMail map[string]*domain.User
	nextID int64
}

func newMockUserRepo() *mockUserRepo {
	return &mockUserRepo{byID: map[int64]*domain.User{}, byMail: map[string]*domain.User{}}
}

func (m *mockUserRepo) Create(_ context.Context, u *domain.User) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byMail[u.Email]; ok {
		return 0, domain.ErrAlreadyExists
	}
	m.nextID++
	u.ID = m.nextID
	cp := *u
	m.byID[u.ID] = &cp
	m.byMail[u.Email] = &cp
	return u.ID, nil
}

func (m *mockUserRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u, ok := m.byMail[email]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}

func (m *mockUserRepo) GetByID(_ context.Context, id int64) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u, ok := m.byID[id]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}

// --- mock teamRepo ---

type mockTeamRepo struct {
	mu      sync.Mutex
	teams   map[int64]*domain.Team
	members map[int64]map[int64]string // teamID -> userID -> role
	nextID  int64
}

func newMockTeamRepo() *mockTeamRepo {
	return &mockTeamRepo{teams: map[int64]*domain.Team{}, members: map[int64]map[int64]string{}}
}

func (m *mockTeamRepo) CreateWithOwner(_ context.Context, name string, ownerID int64) (*domain.Team, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	t := &domain.Team{ID: m.nextID, Name: name, CreatedBy: ownerID}
	m.teams[t.ID] = t
	m.members[t.ID] = map[int64]string{ownerID: domain.RoleOwner}
	cp := *t
	return &cp, nil
}

func (m *mockTeamRepo) GetByID(_ context.Context, id int64) (*domain.Team, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.teams[id]; ok {
		cp := *t
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}

func (m *mockTeamRepo) ListByUser(_ context.Context, userID int64) ([]domain.Team, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Team
	for id, mem := range m.members {
		if _, ok := mem[userID]; ok {
			out = append(out, *m.teams[id])
		}
	}
	return out, nil
}

func (m *mockTeamRepo) GetMemberRole(_ context.Context, teamID, userID int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mem, ok := m.members[teamID]; ok {
		if role, ok := mem[userID]; ok {
			return role, nil
		}
	}
	return "", domain.ErrNotFound
}

func (m *mockTeamRepo) AddMember(_ context.Context, teamID, userID int64, role string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.members[teamID] == nil {
		m.members[teamID] = map[int64]string{}
	}
	if _, ok := m.members[teamID][userID]; ok {
		return domain.ErrAlreadyExists
	}
	m.members[teamID][userID] = role
	return nil
}

func (m *mockTeamRepo) IsMember(_ context.Context, teamID, userID int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mem, ok := m.members[teamID]; ok {
		_, ok := mem[userID]
		return ok, nil
	}
	return false, nil
}

// --- mock taskRepo ---

type mockTaskRepo struct {
	mu     sync.Mutex
	tasks  map[int64]*domain.Task
	nextID int64
}

func newMockTaskRepo() *mockTaskRepo {
	return &mockTaskRepo{tasks: map[int64]*domain.Task{}}
}

func (m *mockTaskRepo) Create(_ context.Context, t *domain.Task) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	t.ID = m.nextID
	cp := *t
	m.tasks[t.ID] = &cp
	return t.ID, nil
}

func (m *mockTaskRepo) GetByID(_ context.Context, id int64) (*domain.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.tasks[id]; ok {
		cp := *t
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}

func (m *mockTaskRepo) List(_ context.Context, f domain.TaskFilter) ([]domain.Task, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []domain.Task
	for _, t := range m.tasks {
		if t.TeamID != f.TeamID {
			continue
		}
		if f.Status != "" && t.Status != f.Status {
			continue
		}
		if f.AssigneeID != nil && (t.AssigneeID == nil || *t.AssigneeID != *f.AssigneeID) {
			continue
		}
		all = append(all, *t)
	}
	total := len(all)
	// простая пагинация
	start := f.Offset
	if start > len(all) {
		start = len(all)
	}
	end := start + f.Limit
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], total, nil
}

func (m *mockTaskRepo) Update(_ context.Context, taskID, _ int64, upd repository.TaskUpdate) (*domain.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if upd.Title != nil {
		t.Title = *upd.Title
	}
	if upd.Description != nil {
		t.Description = *upd.Description
	}
	if upd.Status != nil {
		t.Status = *upd.Status
	}
	if upd.ClearAssignee {
		t.AssigneeID = nil
	} else if upd.AssigneeID != nil {
		t.AssigneeID = upd.AssigneeID
	}
	cp := *t
	return &cp, nil
}

// --- mock historyRepo ---

type mockHistoryRepo struct{}

func (m *mockHistoryRepo) ListByTask(_ context.Context, _ int64) ([]domain.TaskHistory, error) {
	return []domain.TaskHistory{}, nil
}

// --- mock cache (no-op) ---

type mockCache struct {
	store map[string][]byte
}

func newMockCache() *mockCache { return &mockCache{store: map[string][]byte{}} }

func (m *mockCache) Get(_ context.Context, _ string, _ any) (bool, error) { return false, nil }
func (m *mockCache) Set(_ context.Context, _ string, _ any) error         { return nil }
func (m *mockCache) InvalidateTeam(_ context.Context, _ int64) error      { return nil }

// --- mock email sender ---

type mockEmail struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (m *mockEmail) SendInvite(_ context.Context, _, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	return m.err
}
