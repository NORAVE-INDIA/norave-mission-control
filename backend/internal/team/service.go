package team

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// InviteLife is how long an invite link works.
const InviteLife = 7 * 24 * time.Hour

// Service holds the team rules.
type Service struct {
	db      auth.DB
	q       *dbq.Queries
	baseURL string
	dev     bool
	now     func() time.Time
	// mailer emails invite links; nil means links are only shown to copy.
	mailer func(context.Context) (Mailer, error)
	// reset emails a password reset link to a member; nil means it is not wired.
	reset func(ctx context.Context, byID, byName, staffID string) error
	// setPassword sets a member's password directly; nil means it is not wired.
	setPassword func(ctx context.Context, byID, byName, staffID, password string) error
	// dropAvatar removes a deleted member's profile picture file; nil leaves it.
	dropAvatar func(ctx context.Context, key string)
}

// NewService builds the service. baseURL is PUBLIC_BASE_URL, used for invite
// links. In development every new link is also logged, so it can be opened
// without email.
func NewService(d auth.DB, baseURL string, dev bool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), baseURL: strings.TrimRight(baseURL, "/"), dev: dev, now: now}
}

// Member is one row of the team list.
type Member struct {
	ID          string     `json:"id"`
	FullName    string     `json:"full_name"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	TwoFactor   bool       `json:"two_factor"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func memberFromRow(r dbq.ListTeamRow) Member {
	return Member{
		ID: r.ID, FullName: r.FullName, Email: r.Email, Role: r.Role, Status: r.Status, TwoFactor: r.TwoFactor,
		LastLoginAt: utcPtr(r.LastLoginAt), CreatedAt: r.CreatedAt.UTC().Truncate(time.Second),
	}
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC().Truncate(time.Second)
	return &v
}

// List returns everyone, by name.
func (s *Service) List(ctx context.Context) ([]Member, error) {
	rows, err := s.q.ListTeam(ctx)
	if err != nil {
		return nil, fmt.Errorf("list team: %w", err)
	}
	out := make([]Member, 0, len(rows))
	for _, r := range rows {
		out = append(out, memberFromRow(r))
	}
	return out, nil
}

func (s *Service) member(ctx context.Context, q *dbq.Queries, id string) (Member, error) {
	r, err := q.GetTeamMember(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, notFound()
	}
	if err != nil {
		return Member{}, fmt.Errorf("read team member: %w", err)
	}
	return memberFromRow(dbq.ListTeamRow(r)), nil
}

func notFound() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "That team member was not found."}
}

// InviteLink is a fresh invite for someone.
type InviteLink struct {
	URL       string    `json:"invite_url"`
	ExpiresAt time.Time `json:"expires_at"`
	// Emailed says the link was sent to the person; EmailNote says why it was not, when it was not.
	Emailed   bool   `json:"emailed"`
	EmailNote string `json:"email_note,omitempty"`
}

// newInvite replaces any older invite of staffID with a new 7 day one inside
// q's transaction and returns the link.
func (s *Service) newInvite(ctx context.Context, q *dbq.Queries, actor Actor, staffID string) (InviteLink, error) {
	token, err := auth.NewToken()
	if err != nil {
		return InviteLink{}, err
	}
	now := s.now()
	expires := now.Add(InviteLife)
	if err := q.RevokeInvitesForStaff(ctx, dbq.RevokeInvitesForStaffParams{StaffID: staffID, At: now}); err != nil {
		return InviteLink{}, fmt.Errorf("revoke old invites: %w", err)
	}
	var createdBy *string
	if actor.ID != "" {
		id := actor.ID
		createdBy = &id
	}
	if _, err := q.CreateInvite(ctx, dbq.CreateInviteParams{StaffID: staffID, TokenHash: auth.HashToken(token), ExpiresAt: expires, CreatedBy: createdBy}); err != nil {
		return InviteLink{}, fmt.Errorf("create invite: %w", err)
	}
	return InviteLink{URL: inviteURL(s.baseURL, token), ExpiresAt: expires.UTC().Truncate(time.Second)}, nil
}

// logLink writes the link to the development log, and nowhere else.
func (s *Service) logLink(ctx context.Context, name, url string) {
	if s.dev {
		slog.InfoContext(ctx, "Invite link for "+name, "url", url)
	}
}

// InviteInput is a new team member.
type InviteInput struct {
	Email    string
	FullName string
	Role     string
}

// InviteResult is the member created and their link.
type InviteResult struct {
	Member Member `json:"member"`
	InviteLink
}

// Invite adds a member in the invited state and creates their link. Only an
// owner may invite an owner.
func (s *Service) Invite(ctx context.Context, actor Actor, in InviteInput) (InviteResult, error) {
	if err := checkInviteRole(actor, in.Role); err != nil {
		return InviteResult{}, err
	}
	email := strings.TrimSpace(in.Email)
	name := strings.TrimSpace(in.FullName)
	var res InviteResult
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if st, err := q.GetStaffByEmail(ctx, email); err == nil {
			return alreadyThere(st.FullName, st.Status)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check email: %w", err)
		}
		id, err := q.CreateStaff(ctx, dbq.CreateStaffParams{Email: email, FullName: name, Role: in.Role})
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return alreadyInTeam()
			}
			return fmt.Errorf("create member: %w", err)
		}
		link, err := s.newInvite(ctx, q, actor, id)
		if err != nil {
			return err
		}
		m, err := s.member(ctx, q, id)
		if err != nil {
			return err
		}
		res = InviteResult{Member: m, InviteLink: link}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInvited, Entity: audit.EntityStaffUser, EntityID: id,
			After: map[string]any{"full_name": name, "email": email, "role": in.Role},
		})
	})
	if err != nil {
		return InviteResult{}, err
	}
	s.logLink(ctx, name, res.URL)
	res.InviteLink = s.emailInvite(ctx, actor, res.Member.ID, name, email, res.InviteLink)
	return res, nil
}

// alreadyThere says what to do about an email that is already on the team, by where that person stands.
func alreadyThere(name, status string) *httpapi.Problem {
	if strings.TrimSpace(name) == "" {
		name = "This person"
	}
	switch status {
	case "invited":
		return &httpapi.Problem{Status: http.StatusConflict, Code: "ALREADY_INVITED",
			Message: name + " is already invited and has not joined yet. Send them a new link from the team list."}
	case "disabled":
		return &httpapi.Problem{Status: http.StatusConflict, Code: "MEMBER_DISABLED",
			Message: name + " is on the team but disabled. Enable them from the team list."}
	}
	return &httpapi.Problem{Status: http.StatusConflict, Code: "ALREADY_IN_TEAM", Message: name + " has already joined the team."}
}

func alreadyInTeam() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusConflict, Code: "ALREADY_IN_TEAM", Message: "That email is already on the team."}
}

// RenewInvite gives an invited member a new link and cancels the old ones.
func (s *Service) RenewInvite(ctx context.Context, actor Actor, id string) (InviteLink, error) {
	var link InviteLink
	var name, email string
	if st, err := s.q.GetStaffByID(ctx, id); err == nil {
		if err := s.tooSoon(ctx, id, st.FullName); err != nil {
			return InviteLink{}, err
		}
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		st, err := q.LockStaff(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("find member: %w", err)
		}
		if st.Status != "invited" {
			return &httpapi.Problem{Status: http.StatusConflict, Code: "NOT_INVITED", Message: "This person has already joined, so there is no invite to renew."}
		}
		if st.Role == auth.RoleOwner && !actor.isOwner() {
			return forbidden("Only an owner can renew an owner's invite.")
		}
		link, err = s.newInvite(ctx, q, actor, id)
		if err != nil {
			return err
		}
		name, email = st.FullName, st.Email
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInviteRenewed, Entity: audit.EntityStaffUser, EntityID: id,
			After: map[string]any{"email": st.Email, "expires_at": link.ExpiresAt.Format(time.RFC3339)},
		})
	})
	if err != nil {
		return InviteLink{}, err
	}
	s.logLink(ctx, name, link.URL)
	return s.emailInvite(ctx, actor, id, name, email, link), nil
}

// FindByEmail looks a member up for the command line.
func (s *Service) FindByEmail(ctx context.Context, email string) (dbq.AdminStaffUser, error) {
	st, err := s.q.GetStaffByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, pgx.ErrNoRows) {
		return dbq.AdminStaffUser{}, notFound()
	}
	if err != nil {
		return dbq.AdminStaffUser{}, fmt.Errorf("find member: %w", err)
	}
	return st, nil
}

// Update changes a member's role or status. Role changes and disabling end
// that member's sessions. Owner rules apply (see checkChange).
func (s *Service) Update(ctx context.Context, actor Actor, id string, role, status *string) (Member, error) {
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Lock order is always every owner row (by id) and then the target, so
		// two changes at once queue up instead of waiting on each other's rows.
		owners, err := q.LockOwners(ctx)
		if err != nil {
			return fmt.Errorf("count owners: %w", err)
		}
		st, err := q.LockStaff(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("find member: %w", err)
		}
		remaining := 0
		for _, o := range owners {
			if o != id {
				remaining++
			}
		}
		if err := checkChange(actor, Target{ID: st.ID, Role: st.Role, Status: st.Status}, role, status, remaining); err != nil {
			return err
		}
		now := s.now()

		if role != nil && *role != st.Role {
			if err := q.UpdateStaffRole(ctx, dbq.UpdateStaffRoleParams{ID: id, Role: *role}); err != nil {
				return fmt.Errorf("change role: %w", err)
			}
			if err := s.endSessions(ctx, q, actor, st, "role changed", now); err != nil {
				return err
			}
			if err := audit.Record(ctx, q, audit.Entry{
				ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionRoleChanged, Entity: audit.EntityStaffUser, EntityID: id,
				Before: map[string]any{"role": st.Role, "full_name": st.FullName}, After: map[string]any{"role": *role, "full_name": st.FullName},
			}); err != nil {
				return err
			}
		}
		if status == nil {
			return nil
		}
		switch {
		case *status == "disabled" && st.Status != "disabled":
			if err := q.UpdateStaffStatus(ctx, dbq.UpdateStaffStatusParams{ID: id, Status: "disabled", At: now}); err != nil {
				return fmt.Errorf("disable member: %w", err)
			}
			if err := auth.CloseSignInDoors(ctx, q, id, now); err != nil {
				return err
			}
			if err := q.RevokeInvitesForStaff(ctx, dbq.RevokeInvitesForStaffParams{StaffID: id, At: now}); err != nil {
				return fmt.Errorf("cancel invites: %w", err)
			}
			if err := s.endSessions(ctx, q, actor, st, "disabled", now); err != nil {
				return err
			}
			return audit.Record(ctx, q, audit.Entry{
				ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionDisabled, Entity: audit.EntityStaffUser, EntityID: id,
				Before: map[string]any{"status": st.Status, "full_name": st.FullName}, After: map[string]any{"status": "disabled", "full_name": st.FullName},
			})
		case *status == "active" && st.Status == "disabled":
			// Someone who never finished joining goes back to invited, because
			// without a password they could not sign in. (A person who skipped the
			// authenticator when joining has a password and signs in with it alone.)
			next := "active"
			if st.PasswordHash == nil {
				next = "invited"
			}
			if err := q.UpdateStaffStatus(ctx, dbq.UpdateStaffStatusParams{ID: id, Status: next, At: now}); err != nil {
				return fmt.Errorf("enable member: %w", err)
			}
			return audit.Record(ctx, q, audit.Entry{
				ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionEnabled, Entity: audit.EntityStaffUser, EntityID: id,
				Before: map[string]any{"status": "disabled", "full_name": st.FullName}, After: map[string]any{"status": next, "full_name": st.FullName},
			})
		}
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	return s.member(ctx, s.q, id)
}

// endSessions revokes every session of st and audits it when there were any.
func (s *Service) endSessions(ctx context.Context, q *dbq.Queries, actor Actor, st dbq.AdminStaffUser, reason string, now time.Time) error {
	n, err := q.RevokeSessionsForStaff(ctx, dbq.RevokeSessionsForStaffParams{StaffID: st.ID, At: now, Reason: reason})
	if err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}
	if n == 0 {
		return nil
	}
	return audit.Record(ctx, q, audit.Entry{
		ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionSessionRevoked, Entity: audit.EntityStaffUser, EntityID: st.ID,
		After: map[string]any{"reason": reason, "count": n, "full_name": st.FullName},
	})
}

// Reset2FA is the break glass reset: it clears the person's password, 2FA and
// recovery codes, ends their sessions, sets them back to invited and returns a
// new invite link. It works for any status except disabled.
func (s *Service) Reset2FA(ctx context.Context, actor Actor, id string) (InviteLink, error) {
	var link InviteLink
	var name, email string
	if st, err := s.q.GetStaffByID(ctx, id); err == nil {
		if err := s.tooSoon(ctx, id, st.FullName); err != nil {
			return InviteLink{}, err
		}
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		st, err := q.LockStaff(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("find member: %w", err)
		}
		if st.Status == "disabled" {
			return &httpapi.Problem{Status: http.StatusConflict, Code: "DISABLED", Message: "This person is disabled. Enable them first."}
		}
		now := s.now()
		if err := q.ClearStaffCredentials(ctx, id); err != nil {
			return fmt.Errorf("clear credentials: %w", err)
		}
		if err := auth.CloseSignInDoors(ctx, q, id, now); err != nil {
			return err
		}
		if err := q.DeleteRecoveryCodes(ctx, id); err != nil {
			return fmt.Errorf("clear recovery codes: %w", err)
		}
		// A reset is for a lost or stolen phone, so its Face ID must not sign in once they join again.
		passkeys, err := q.DeleteStaffPasskeys(ctx, id)
		if err != nil {
			return fmt.Errorf("clear passkeys: %w", err)
		}
		if err := s.endSessions(ctx, q, actor, st, "2fa reset", now); err != nil {
			return err
		}
		link, err = s.newInvite(ctx, q, actor, id)
		if err != nil {
			return err
		}
		name, email = st.FullName, st.Email
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionTwoFactorReset, Entity: audit.EntityStaffUser, EntityID: id,
			Before: map[string]any{"status": st.Status, "two_factor": st.TotpEnabledAt != nil, "full_name": st.FullName, "passkeys": passkeys},
			After:  map[string]any{"status": "invited", "two_factor": false, "full_name": st.FullName, "passkeys": 0},
		})
	})
	if err != nil {
		return InviteLink{}, err
	}
	s.logLink(ctx, name, link.URL)
	return s.emailInvite(ctx, actor, id, name, email, link), nil
}

// Unlock clears a person's failed sign in count and any lockout, for the
// command line when someone is locked out and cannot wait.
func (s *Service) Unlock(ctx context.Context, actor Actor, id string) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		st, err := q.LockStaff(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("find member: %w", err)
		}
		if err := q.UnlockStaff(ctx, id); err != nil {
			return fmt.Errorf("unlock member: %w", err)
		}
		before := map[string]any{"failed_logins": st.FailedLogins, "full_name": st.FullName}
		if st.LockedUntil != nil {
			before["locked_until"] = st.LockedUntil.UTC().Format(time.RFC3339)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionUnlocked, Entity: audit.EntityStaffUser, EntityID: id,
			Before: before, After: map[string]any{"failed_logins": 0, "full_name": st.FullName},
		})
	})
}
