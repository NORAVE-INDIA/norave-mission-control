package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// DB is the database handle the service needs: queries and transactions.
// *pgxpool.Pool satisfies it.
type DB interface {
	dbq.DBTX
	db.TxBeginner
}

// Settings are the values the service reads from config.
type Settings struct {
	PublicBaseURL string
	SessionSecret string
	TOTPKey       []byte
	Dev           bool
	// AllowQA lets @qa.invalid test accounts work: development and staging only, never production.
	// The zero value blocks them.
	AllowQA bool
	// DevSkip2FA: local development only (config refuses it elsewhere). The code step
	// is treated as passed and every session counts as freshly confirmed.
	DevSkip2FA bool
	// LooseSignInLimits: 100 sign in tries instead of 10, for local and staging only
	// (config sets it false in production, tests force it false).
	LooseSignInLimits bool
	// MediaBaseURL is the public address in front of media keys, for the profile
	// picture link. Empty means media storage is not set up: no picture is shown.
	MediaBaseURL string
}

// Service holds the sign in rules: passwords, 2FA, sessions, invites.
type Service struct {
	db        DB
	q         *dbq.Queries
	set       Settings
	turnstile Turnstile
	now       func() time.Time
	// mailer sends the forgot password links; nil means email is not set up.
	mailer func(context.Context) (Mailer, error)
}

// NewService builds the service. now is time.Now outside tests.
func NewService(d DB, set Settings, ts Turnstile, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), set: set, turnstile: ts, now: now}
}

// Now is the service clock, for the middleware that checks step up.
func (s *Service) Now() time.Time { return s.now() }

// DevSkip2FA reports the local development switch that skips authenticator codes.
func (s *Service) DevSkip2FA() bool { return s.set.DevSkip2FA }

// Client is where a request came from.
type Client struct {
	IP        string
	UserAgent string
}

const maxUserAgentLen = 300

// ClientFrom reads the address and browser of r. IP is "" when the request
// carries no valid address, which is stored as NULL. The browser text is made
// safe for a text column: invalid UTF-8 and control characters are dropped.
func ClientFrom(r *http.Request) Client {
	return Client{IP: logging.ClientIP(r), UserAgent: cleanUserAgent(r.UserAgent())}
}

func cleanUserAgent(ua string) string {
	ua = strings.ToValidUTF8(ua, "")
	ua = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, ua)
	if len(ua) > maxUserAgentLen {
		ua = strings.ToValidUTF8(ua[:maxUserAgentLen], "")
	}
	return ua
}

// SessionUser is the person block of the session body.
type SessionUser struct {
	ID       string `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	// AvatarURL is the person's profile picture, null when there is none.
	AvatarURL *string `json:"avatar_url"`
	// TwoFactor says whether the login code is on. Off means sensitive actions ask for the password.
	TwoFactor bool `json:"two_factor"`
}

// SessionBody is the body of GET /auth/session and of the sign in answers.
type SessionBody struct {
	User          SessionUser `json:"user"`
	Permissions   []string    `json:"permissions"`
	CSRFToken     string      `json:"csrf_token"`
	ExpiresAt     time.Time   `json:"expires_at"`
	IdleExpiresAt time.Time   `json:"idle_expires_at"`
	StepUpUntil   *time.Time  `json:"step_up_until"`
	// Pins are the person's pinned menu items, in order.
	Pins []string `json:"pins"`
}

// Body builds the session body for p.
func (s *Service) Body(p *Principal) SessionBody {
	idle := p.LastSeenAt.Add(SessionIdleTimeout)
	if idle.After(p.ExpiresAt) {
		idle = p.ExpiresAt
	}
	return SessionBody{
		User:          SessionUser{ID: p.StaffID, FullName: p.FullName, Email: p.Email, Role: p.Role, AvatarURL: AvatarURL(s.set.MediaBaseURL, p.AvatarKey), TwoFactor: p.TwoFactorOn},
		Permissions:   PermissionsOf(p.Role, p.Partner),
		CSRFToken:     CSRFToken(s.set.SessionSecret, p.SessionID),
		ExpiresAt:     second(p.ExpiresAt),
		IdleExpiresAt: second(idle),
		StepUpUntil:   secondPtr(p.StepUpUntil(s.now())),
		Pins:          pinsOrEmpty(p.Pins),
	}
}

// AvatarURL is the public address of a profile picture key, or nil when there
// is no picture or media storage is not set up.
func AvatarURL(base string, key *string) *string {
	base = strings.TrimRight(base, "/")
	if key == nil || *key == "" || base == "" {
		return nil
	}
	u := base + "/" + *key
	return &u
}

func second(t time.Time) time.Time { return t.UTC().Truncate(time.Second) }

func secondPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := second(*t)
	return &v
}

// SessionResult is a new session: its id, the raw token for the cookie and the body.
type SessionResult struct {
	ID    string
	Token string
	Body  SessionBody
}

// Lookup finds the person behind a raw session token. It returns nil, nil for
// a token that is unknown, revoked, past its 12 hours, idle for 30 minutes, or
// belongs to someone no longer active.
func (s *Service) Lookup(ctx context.Context, token string) (*Principal, error) {
	row, err := s.q.GetSessionByHash(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // anonymous is not an error
	}
	if err != nil {
		return nil, fmt.Errorf("look up session: %w", err)
	}
	now := s.now()
	// A QA account's session is no session outside a development run.
	if row.RevokedAt != nil || !now.Before(row.ExpiresAt) || now.Sub(row.LastSeenAt) >= SessionIdleTimeout || row.Status != "active" || s.qaBlocked(row.Email) {
		return nil, nil //nolint:nilnil // anonymous is not an error
	}
	if err := s.q.TouchSession(ctx, dbq.TouchSessionParams{ID: row.SessionID, Now: now, Cutoff: now.Add(-time.Minute)}); err != nil {
		// A failed touch must not sign the person out; the next request tries again.
		slog.WarnContext(ctx, "could not refresh session activity", "error", err)
	}
	seen := row.LastSeenAt
	if now.Sub(seen) >= time.Minute {
		seen = now
	}
	return &Principal{
		SessionID: row.SessionID, StaffID: row.StaffID, FullName: row.FullName, Email: row.Email, Role: row.Role,
		AvatarKey: row.AvatarKey, CreatedAt: row.CreatedAt, LastSeenAt: seen, ExpiresAt: row.ExpiresAt, StepUpAt: s.stepUpAt(row.StepUpAt),
		TwoFactorOn: row.TwoFactorOn, Partner: row.Partner, Pins: row.NavPins,
	}, nil
}

// newSession creates a session row for staff inside the caller's transaction.
func (s *Service) newSession(ctx context.Context, q *dbq.Queries, st dbq.AdminStaffUser, c Client) (SessionResult, error) {
	token, err := NewToken()
	if err != nil {
		return SessionResult{}, err
	}
	now := s.now()
	expires := now.Add(SessionMaxAge)
	id, err := q.CreateSession(ctx, dbq.CreateSessionParams{
		StaffID: st.ID, TokenHash: HashToken(token), ExpiresAt: expires, Now: now, Ip: c.IP, UserAgent: c.UserAgent,
	})
	if err != nil {
		return SessionResult{}, fmt.Errorf("create session: %w", err)
	}
	p := &Principal{
		SessionID: id, StaffID: st.ID, FullName: st.FullName, Email: st.Email, Role: st.Role,
		AvatarKey: st.AvatarKey, CreatedAt: now, LastSeenAt: now, ExpiresAt: expires, TwoFactorOn: st.TwoFactorOn, Pins: st.NavPins,
	}
	return SessionResult{ID: id, Token: token, Body: s.Body(p)}, nil
}

// SecondFactor is a code from the authenticator app or a recovery code, or the password for
// someone whose login code is off.
type SecondFactor struct {
	Code         string
	RecoveryCode string
	Password     string
}

// Empty reports whether nothing was entered.
func (f SecondFactor) Empty() bool {
	return strings.TrimSpace(f.Code) == "" && strings.TrimSpace(f.RecoveryCode) == "" && f.Password == ""
}

// errWrongCode rolls a transaction back when the second factor did not check out.
var errWrongCode = errors.New("wrong code")

// checkSecondFactor verifies a TOTP or recovery code for st in q's
// transaction. A TOTP step or recovery code is spent as it is accepted, so the
// same one never works twice. It returns false for a wrong code and an error
// only for a real fault.
func (s *Service) checkSecondFactor(ctx context.Context, q *dbq.Queries, st dbq.AdminStaffUser, in SecondFactor) (bool, error) {
	if s.set.DevSkip2FA {
		return true, nil // local development only, see Settings.DevSkip2FA
	}
	if !st.TwoFactorOn {
		// The login code is off, so the password confirms it is them.
		if in.Password == "" || st.PasswordHash == nil {
			return false, nil
		}
		return VerifyPassword(ctx, in.Password, *st.PasswordHash)
	}
	now := s.now()
	if rc := strings.TrimSpace(in.RecoveryCode); rc != "" {
		if !LooksLikeRecoveryCode(rc) {
			return false, nil
		}
		n, err := q.ConsumeRecoveryCode(ctx, dbq.ConsumeRecoveryCodeParams{At: now, StaffID: st.ID, CodeHash: HashRecoveryCode(rc)})
		if err != nil {
			return false, fmt.Errorf("use recovery code: %w", err)
		}
		return n == 1, nil
	}
	if strings.TrimSpace(in.Code) == "" || st.TotpSecretEnc == nil || st.TotpNonce == nil {
		return false, nil
	}
	secret, err := Open(s.set.TOTPKey, st.TotpSecretEnc, st.TotpNonce, st.ID)
	if err != nil {
		return false, fmt.Errorf("open 2fa secret for %s: %w", st.ID, err)
	}
	step, ok := MatchTOTP(string(secret), in.Code, now)
	if !ok {
		return false, nil
	}
	n, err := q.SetTOTPStep(ctx, dbq.SetTOTPStepParams{ID: st.ID, Step: step})
	if err != nil {
		return false, fmt.Errorf("remember 2fa step: %w", err)
	}
	return n == 1, nil
}

// recordUnknownFailure audits a failed sign in for an email nobody can use.
func (s *Service) recordUnknownFailure(ctx context.Context, email string) error {
	return audit.Record(ctx, s.q, audit.Entry{
		ActorLabel: audit.UnknownVisitor, Action: audit.ActionSignInFailed, Entity: audit.EntitySession,
		After: map[string]any{"email": MaskEmail(email), "step": "password"},
	})
}

var istZone = time.FixedZone("IST", 5*3600+30*60)

// lockedProblem is the 429 for a locked account, with the time to try again
// in 12 hour IST.
func lockedProblem(until, now time.Time) *httpapi.Problem {
	wait := until.Sub(now)
	if wait < time.Second {
		wait = time.Second
	}
	return &httpapi.Problem{
		Status: http.StatusTooManyRequests, Code: "ACCOUNT_LOCKED", RetryAfter: wait,
		Message: "Too many wrong attempts. Please try again after " + until.In(istZone).Format("3:04 PM") + ".",
	}
}

func invalidCredentials() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnauthorized, Code: "INVALID_CREDENTIALS", Message: "That email and password do not match."}
}

func invalidCode() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnauthorized, Code: "INVALID_CODE", Message: "That code is not right or has expired."}
}

func challengeExpired() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnauthorized, Code: "CHALLENGE_EXPIRED", Message: "Please sign in again."}
}

func validationProblem(field, message string) *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.",
		Fields: map[string]string{field: message},
	}
}

// stepUpAt is when the person last confirmed with a code. With the local
// development switch every request counts as just confirmed.
func (s *Service) stepUpAt(at *time.Time) *time.Time {
	if s.set.DevSkip2FA {
		now := s.now()
		return &now
	}
	return at
}
