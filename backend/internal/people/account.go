package people

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Audit actions on a shopper's account (S8b-4).
const (
	ActionSignedOut = "people.signed_out"
	ActionBlocked   = "people.sign_in_blocked"
	ActionUnblocked = "people.sign_in_unblocked"
)

// AccountBrief is the account of a person in the list: when they signed up, whether they use Google, and whether
// their sign in is blocked. Nil for someone who only joined Notify me.
type AccountBrief struct {
	SignedUpAt time.Time `json:"signed_up_at"`
	Google     bool      `json:"google"`
	Blocked    bool      `json:"blocked"`
}

// Device is a browser a person is signed in on now, by its short name ("iPhone, Safari"). Never the token.
type Device struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	SignedInAt time.Time `json:"signed_in_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

// AccountBag is what is in the account's bag now, at today's price.
type AccountBag struct {
	Pieces     int       `json:"pieces"`
	ValuePaise int64     `json:"value_paise"`
	UpdatedAt  time.Time `json:"updated_at"`
	Lines      []BagLine `json:"lines"`
}

// Account is the account part of a person's sheet. LastMethod is google, email_code, password or "" (no sign in
// recorded yet). An email code always works for an account, so it is not a flag.
type Account struct {
	SignedUpAt      time.Time   `json:"signed_up_at"`
	LastSignInAt    *time.Time  `json:"last_sign_in_at"`
	LastMethod      string      `json:"last_method"`
	Google          bool        `json:"google"`
	PasswordSetAt   *time.Time  `json:"password_set_at"`
	BlockedAt       *time.Time  `json:"blocked_at"`
	TermsAcceptedAt *time.Time  `json:"terms_accepted_at"`
	ContactOKAt     *time.Time  `json:"contact_ok_at"`
	PhotoURL        string      `json:"photo_url"`
	About           About       `json:"about"`
	Devices         []Device    `json:"devices"`
	Bag             *AccountBag `json:"bag"`
}

// About is what the person told the store's welcome (onboarding), every part optional: a birthday as day and month
// (0 when not given), an age range (18-24 to 55+), a gender (woman, man, another, rather_not_say) and their picture:
// "set:<name>" for a NORAVÉ picture, "upload" for their own photo (GET /people/{id}/photo), "initial", or "" for
// Google's photo when they have one.
type About struct {
	BirthDay   int    `json:"birth_day"`
	BirthMonth int    `json:"birth_month"`
	AgeRange   string `json:"age_range"`
	Gender     string `json:"gender"`
	Picture    string `json:"picture"`
}

// AccountCounts is the Accounts card on the dashboard.
type AccountCounts struct {
	Total int `json:"total"`
	Today int `json:"today"`
}

func conflict(code, msg string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusConflict, Code: code, Message: msg}
}

func timeOrNil(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	u := t.Time.UTC()
	return &u
}

// briefOf is the list's account summary, or nil without an account.
func briefOf(signedUp, blocked pgtype.Timestamptz, google bool) *AccountBrief {
	if !signedUp.Valid {
		return nil
	}
	return &AccountBrief{SignedUpAt: signedUp.Time.UTC(), Google: google, Blocked: blocked.Valid}
}

// googlePhoto keeps a photo address only when it is https on googleusercontent.com, as the store checks it, so
// Mission Control never loads an image from anywhere else.
func googlePhoto(raw string) string {
	u, err := url.Parse(raw)
	if raw == "" || err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host != "googleusercontent.com" && !strings.HasSuffix(host, ".googleusercontent.com") {
		return ""
	}
	return u.String()
}

// accountOf builds the account part of the sheet, or nil for a person without an account.
func (s *Service) accountOf(ctx context.Context, r dbq.PeopleGetRow) (*Account, error) {
	if !r.SignedUpAt.Valid {
		return nil, nil
	}
	a := &Account{
		SignedUpAt: r.SignedUpAt.Time.UTC(), LastSignInAt: timeOrNil(r.LastSignInAt), LastMethod: r.LastMethod,
		Google: r.HasGoogle, PasswordSetAt: timeOrNil(r.PasswordSetAt), BlockedAt: timeOrNil(r.SignInBlockedAt),
		TermsAcceptedAt: timeOrNil(r.TermsAcceptedAt), ContactOKAt: timeOrNil(r.ContactOkAt),
		PhotoURL: googlePhoto(r.PhotoUrl), Devices: []Device{},
		About:    About{BirthDay: int(r.BirthDay), BirthMonth: int(r.BirthMonth), AgeRange: r.AgeRange, Gender: r.Gender, Picture: r.Picture},
	}
	devices, err := s.q.PeopleDevices(ctx, r.ID)
	if err != nil {
		return nil, fmt.Errorf("read the devices of the person: %w", err)
	}
	for _, d := range devices {
		name := "A browser"
		if d.Device != nil && *d.Device != "" {
			name = *d.Device
		}
		a.Devices = append(a.Devices, Device{ID: d.ID, Name: name, SignedInAt: utcOf(d.CreatedAt), LastSeenAt: utcOf(d.LastSeenAt)})
	}
	bag, err := s.q.PeopleBag(ctx, r.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, fmt.Errorf("read the bag of the person: %w", err)
	default:
		a.Bag = &AccountBag{Pieces: int(bag.Pieces), ValuePaise: bag.ValuePaise, UpdatedAt: bag.UpdatedAt.UTC()}
		if a.Bag.Lines, err = bagLinesOf(ctx, s.q, r.ID); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Photo is the photo a person chose as their store account picture; PERSON_NOT_FOUND when there is none (they chose
// another picture, never gave one, or are not here).
func (s *Service) Photo(ctx context.Context, id string) ([]byte, error) {
	missing := notFound("PERSON_NOT_FOUND", "That person has no photo.")
	if !uuidRe.MatchString(id) {
		return nil, missing
	}
	b, err := s.q.PeoplePhoto(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, missing
	}
	if err != nil {
		return nil, fmt.Errorf("read the photo of the person: %w", err)
	}
	return b, nil
}

// needAccount checks, inside the transaction, that the person exists and has an account: 404 when there is no such
// person, 409 NO_ACCOUNT when they only joined Notify me.
func needAccount(ctx context.Context, q *dbq.Queries, id string) error {
	missing := notFound("PERSON_NOT_FOUND", "That person is not here.")
	if !uuidRe.MatchString(id) {
		return missing
	}
	r, err := q.PeopleGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return missing
	}
	if err != nil {
		return fmt.Errorf("read the person: %w", err)
	}
	if !r.SignedUpAt.Valid {
		return conflict("NO_ACCOUNT", "This person has no account, so there is nothing to sign out or block.")
	}
	return nil
}

// SignOutEverywhere ends every session of a person's account. Their bag stays with the account. Returns how many
// devices were signed out; the audit row is written even when none were (the action was still taken).
func (s *Service) SignOutEverywhere(ctx context.Context, actor Actor, id string) (int, error) {
	var ended int32
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := needAccount(ctx, q, id); err != nil {
			return err
		}
		var err error
		if ended, err = q.PeopleEndSessions(ctx, id); err != nil {
			return fmt.Errorf("sign the person out: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: ActionSignedOut, Entity: entityPeople,
			EntityID: id, After: map[string]any{"devices": ended}})
	})
	return int(ended), err
}

// SetSignInBlocked blocks a person's sign in (which also signs them out everywhere) or unblocks it. Blocking someone
// already blocked, or unblocking someone who is not, is 409 and writes nothing.
func (s *Service) SetSignInBlocked(ctx context.Context, actor Actor, id string, blocked bool) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := needAccount(ctx, q, id); err != nil {
			return err
		}
		devices, err := q.PeopleDevices(ctx, id)
		if err != nil {
			return fmt.Errorf("read the devices of the person: %w", err)
		}
		changed, err := q.PeopleSetSignInBlocked(ctx, dbq.PeopleSetSignInBlockedParams{ID: id, Blocked: blocked})
		if err != nil {
			return fmt.Errorf("change the sign in block: %w", err)
		}
		if !changed {
			if blocked {
				return conflict("ALREADY_BLOCKED", "This person's sign in is already blocked.")
			}
			return conflict("NOT_BLOCKED", "This person's sign in is not blocked.")
		}
		action, before, after := ActionUnblocked, map[string]any{"blocked": true}, map[string]any{"blocked": false}
		if blocked {
			action, before, after = ActionBlocked, map[string]any{"blocked": false}, map[string]any{"blocked": true, "devices_signed_out": len(devices)}
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: action, Entity: entityPeople,
			EntityID: id, Before: before, After: after})
	})
}

// AccountCounts is every account and the ones made today (IST), for the dashboard.
func (s *Service) AccountCounts(ctx context.Context) (AccountCounts, error) {
	r, err := s.q.PeopleAccountCounts(ctx, startOfDay(s.now(), 0))
	if err != nil {
		return AccountCounts{}, fmt.Errorf("count the accounts: %w", err)
	}
	return AccountCounts{Total: int(r.Total), Today: int(r.Today)}, nil
}
