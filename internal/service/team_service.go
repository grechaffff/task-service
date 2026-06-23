package service

import (
	"context"
	"strings"

	"taskservice/internal/domain"
)

type teamRepo interface {
	CreateWithOwner(ctx context.Context, name string, ownerID int64) (*domain.Team, error)
	GetByID(ctx context.Context, id int64) (*domain.Team, error)
	ListByUser(ctx context.Context, userID int64) ([]domain.Team, error)
	GetMemberRole(ctx context.Context, teamID, userID int64) (string, error)
	AddMember(ctx context.Context, teamID, userID int64, role string) error
	IsMember(ctx context.Context, teamID, userID int64) (bool, error)
}

type TeamService struct {
	teams teamRepo
	users userRepo
	email EmailSender
}

func NewTeamService(teams teamRepo, users userRepo, email EmailSender) *TeamService {
	return &TeamService{teams: teams, users: users, email: email}
}

func (s *TeamService) Create(ctx context.Context, name string, ownerID int64) (*domain.Team, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.ErrInvalidInput
	}
	return s.teams.CreateWithOwner(ctx, name, ownerID)
}

func (s *TeamService) ListForUser(ctx context.Context, userID int64) ([]domain.Team, error) {
	return s.teams.ListByUser(ctx, userID)
}

// Invite добавляет пользователя в команду. Право есть только у owner/admin.
// После добавления пытается отправить email через circuit breaker (best-effort).
func (s *TeamService) Invite(ctx context.Context, teamID, inviterID int64, inviteeEmail, role string) error {
	if role == "" {
		role = domain.RoleMember
	}
	if !domain.ValidRole(role) || role == domain.RoleOwner {
		// назначить нового owner через invite нельзя
		return domain.ErrInvalidInput
	}

	// Проверка прав приглашающего.
	inviterRole, err := s.teams.GetMemberRole(ctx, teamID, inviterID)
	if err != nil {
		if err == domain.ErrNotFound {
			return domain.ErrForbidden
		}
		return err
	}
	if inviterRole != domain.RoleOwner && inviterRole != domain.RoleAdmin {
		return domain.ErrForbidden
	}

	invitee, err := s.users.GetByEmail(ctx, strings.ToLower(strings.TrimSpace(inviteeEmail)))
	if err != nil {
		return err // ErrNotFound, если такого пользователя нет
	}

	if err := s.teams.AddMember(ctx, teamID, invitee.ID, role); err != nil {
		return err // ErrAlreadyExists, если уже в команде
	}

	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return err
	}

	// Отправка письма не должна ломать бизнес-операцию: ошибку логируем внутри сервиса.
	_ = s.email.SendInvite(ctx, invitee.Email, team.Name)
	return nil
}
