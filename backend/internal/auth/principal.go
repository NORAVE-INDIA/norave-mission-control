package auth

import (
	"context"
	"time"
)

// StepUpWindow is how long a fresh 2FA code keeps sensitive actions open.
const StepUpWindow = 5 * time.Minute

// Principal is the signed in person behind a request.
type Principal struct {
	SessionID string
	StaffID   string
	FullName  string
	Email     string
	Role      string
	// AvatarKey is the storage key of the person's profile picture, nil when there is none.
	AvatarKey  *string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	StepUpAt   *time.Time
	// TwoFactorOn is false when the person turned their login code off: then the password alone
	// signs them in and confirms sensitive actions.
	TwoFactorOn bool
	// Partner is true while the person is one of the company's partners (Phase 9): read with the session on every
	// request, it adds the rights to expenses whatever their role (Allowed).
	Partner bool
	// Pins are the menu items the person pinned, in order (Pinned pages): how their own menu looks.
	Pins []string
}

// May reports whether the person may do perm, by their role or as a partner.
func (p *Principal) May(perm Permission) bool { return Allowed(p.Role, p.Partner, perm) }

// StepUpUntil is when the person's step up lapses, or nil when it already has
// (or never happened).
func (p *Principal) StepUpUntil(now time.Time) *time.Time {
	if p.StepUpAt == nil {
		return nil
	}
	until := p.StepUpAt.Add(StepUpWindow)
	if !now.Before(until) {
		return nil
	}
	return &until
}

type principalKey struct{}

// WithPrincipal returns ctx carrying p.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// FromContext returns the signed in person, or false for an anonymous request.
func FromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok && p != nil
}
