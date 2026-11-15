package team

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
)

// WithAvatarDrop sets how a deleted member's profile picture file is removed
// from storage. Without it the file is left behind (nothing links to it).
func (s *Service) WithAvatarDrop(f func(ctx context.Context, key string)) *Service {
	s.dropAvatar = f
	return s
}

// checkDelete says whether actor may delete target for good: only an owner,
// never themselves, and only someone already disabled, so a slip cannot remove
// a person who is working.
func checkDelete(actor Actor, target Target) error {
	switch {
	case actor.System || actor.Role != auth.RoleOwner:
		return forbidden("Only an owner can delete a team member for good.")
	case actor.ID == target.ID:
		return forbidden("You cannot delete yourself.")
	case target.Status != "disabled":
		return &httpapi.Problem{Status: http.StatusConflict, Code: "NOT_DISABLED", Message: "Disable this person first, then delete them."}
	}
	return nil
}

func wrongPassword() *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusUnprocessableEntity, Code: "WRONG_PASSWORD", Message: "That password is not right.",
		Fields: map[string]string{"password": "That password is not right."},
	}
}

// Delete removes a disabled member for good once the owner has confirmed with
// their own password: the account, its password and 2FA secret, recovery codes,
// sessions, sign in challenges, invites and password resets, then the profile
// picture file. The audit log keeps every past entry under the name it was
// written with, and records the delete with the name and role only.
func (s *Service) Delete(ctx context.Context, actor Actor, id, password string) error {
	if actor.System || actor.Role != auth.RoleOwner {
		return checkDelete(actor, Target{ID: id})
	}
	var avatar *string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		me, err := q.GetStaffByID(ctx, actor.ID)
		if err != nil {
			return fmt.Errorf("find the owner: %w", err)
		}
		if me.PasswordHash == nil {
			return wrongPassword()
		}
		ok, err := auth.VerifyPassword(ctx, password, *me.PasswordHash)
		if err != nil {
			return fmt.Errorf("check password: %w", err)
		}
		if !ok {
			return wrongPassword()
		}
		st, err := q.LockStaff(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("find member: %w", err)
		}
		if err := checkDelete(actor, Target{ID: st.ID, Role: st.Role, Status: st.Status}); err != nil {
			return err
		}
		for _, del := range []func(context.Context, string) error{q.DeleteStaffSessions, q.DeleteStaffChallenges, q.DeleteStaffRecoveryCodes, q.DeleteStaffInvites} {
			if err := del(ctx, id); err != nil {
				return fmt.Errorf("remove sign in records: %w", err)
			}
		}
		if avatar, err = q.DeleteStaff(ctx, id); err != nil {
			return fmt.Errorf("delete member: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionDeleted, Entity: audit.EntityStaffUser, EntityID: id,
			Before: map[string]any{"full_name": st.FullName, "role": st.Role, "status": st.Status},
		})
	})
	if err != nil {
		return err
	}
	if avatar != nil && *avatar != "" && s.dropAvatar != nil {
		s.dropAvatar(ctx, *avatar)
	}
	return nil
}
