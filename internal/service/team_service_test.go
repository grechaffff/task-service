package service

import (
	"context"
	"testing"

	"taskservice/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTeamCreate(t *testing.T) {
	teams := newMockTeamRepo()
	users := newMockUserRepo()
	svc := NewTeamService(teams, users, &mockEmail{})

	team, err := svc.Create(context.Background(), "  My Team  ", 1)
	require.NoError(t, err)
	assert.Equal(t, "My Team", team.Name)

	// создатель — owner
	role, err := teams.GetMemberRole(context.Background(), team.ID, 1)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleOwner, role)

	_, err = svc.Create(context.Background(), "   ", 1)
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
}

func TestInvite_PermissionsAndEmail(t *testing.T) {
	teams := newMockTeamRepo()
	users := newMockUserRepo()
	email := &mockEmail{}
	svc := NewTeamService(teams, users, email)

	owner, _ := users.Create(context.Background(), &domain.User{Email: "owner@b.com", Name: "Owner"})
	team, _ := svc.Create(context.Background(), "Team", owner)
	// приглашаемый пользователь
	invitee, _ := users.Create(context.Background(), &domain.User{Email: "bob@b.com", Name: "Bob"})

	// member (user 5) не может приглашать
	_ = teams.AddMember(context.Background(), team.ID, 5, domain.RoleMember)
	err := svc.Invite(context.Background(), team.ID, 5, "bob@b.com", domain.RoleMember)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// owner может
	err = svc.Invite(context.Background(), team.ID, owner, "bob@b.com", domain.RoleMember)
	require.NoError(t, err)
	assert.Equal(t, 1, email.calls) // письмо отправлено

	role, err := teams.GetMemberRole(context.Background(), team.ID, invitee)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleMember, role)

	// повторное приглашение -> already exists
	err = svc.Invite(context.Background(), team.ID, owner, "bob@b.com", domain.RoleMember)
	assert.ErrorIs(t, err, domain.ErrAlreadyExists)
}

func TestInvite_UnknownUser(t *testing.T) {
	teams := newMockTeamRepo()
	users := newMockUserRepo()
	svc := NewTeamService(teams, users, &mockEmail{})
	team, _ := svc.Create(context.Background(), "Team", 1)

	err := svc.Invite(context.Background(), team.ID, 1, "ghost@b.com", domain.RoleMember)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestInvite_CannotAssignOwner(t *testing.T) {
	teams := newMockTeamRepo()
	users := newMockUserRepo()
	svc := NewTeamService(teams, users, &mockEmail{})
	team, _ := svc.Create(context.Background(), "Team", 1)
	_, _ = users.Create(context.Background(), &domain.User{Email: "bob@b.com", Name: "Bob"})

	err := svc.Invite(context.Background(), team.ID, 1, "bob@b.com", domain.RoleOwner)
	assert.ErrorIs(t, err, domain.ErrInvalidInput)
}

// Email-сбой не должен ломать приглашение (best-effort).
func TestInvite_EmailFailureNonFatal(t *testing.T) {
	teams := newMockTeamRepo()
	users := newMockUserRepo()
	email := &mockEmail{err: domain.ErrEmailService}
	svc := NewTeamService(teams, users, email)

	owner, _ := users.Create(context.Background(), &domain.User{Email: "owner@b.com", Name: "Owner"})
	team, _ := svc.Create(context.Background(), "Team", owner)
	_, _ = users.Create(context.Background(), &domain.User{Email: "bob@b.com", Name: "Bob"})

	err := svc.Invite(context.Background(), team.ID, owner, "bob@b.com", domain.RoleMember)
	require.NoError(t, err) // приглашение прошло, несмотря на сбой email
	assert.Equal(t, 1, email.calls)
}
