package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Passkeys (step P1, docs/PASSKEYS.md): Face ID, Touch ID or the device PIN unlocking a sign in kept on the person's
// own device. A passkey is both steps of sign in, and it counts as a fresh code for step up.
const (
	passkeyLife    = 5 * time.Minute
	maxPasskeys    = 10
	maxPasskeyName = 60
	passkeyAdd     = "add"
	passkeySignIn  = "sign_in"
	passkeyStepUp  = "step_up"
	methodPasskey  = "passkey"
)

// relyingParty is Mission Control's passkey setup. Its address is the passkeys' home, so staging and production each
// keep their own, and only a page on PUBLIC_BASE_URL may use them. Every passkey needs the device check.
func relyingParty(base string) (*webauthn.WebAuthn, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("passkeys need PUBLIC_BASE_URL to be the website's address, got %q", base)
	}
	return webauthn.New(&webauthn.Config{
		RPID: u.Hostname(), RPDisplayName: "NORAVÉ Mission Control", RPOrigins: []string{u.Scheme + "://" + u.Host},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification: protocol.VerificationRequired,
		},
		// The five minutes are kept by the database on the service clock; these only tell the browser.
		Timeouts: webauthn.TimeoutsConfig{Login: webauthn.TimeoutConfig{Timeout: passkeyLife}, Registration: webauthn.TimeoutConfig{Timeout: passkeyLife}},
	})
}

// passkeyUser is a team member as the passkey library sees them. The handle the device keeps is the member's id.
type passkeyUser struct {
	id, email, name string
	creds           []webauthn.Credential
}

func (u passkeyUser) WebAuthnID() []byte                         { return []byte(u.id) }
func (u passkeyUser) WebAuthnName() string                       { return u.email }
func (u passkeyUser) WebAuthnDisplayName() string                { return u.name }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func userOf(p *Principal, creds []webauthn.Credential) passkeyUser {
	return passkeyUser{id: p.StaffID, email: p.Email, name: p.FullName, creds: creds}
}

// PasskeyItem is one of the person's passkeys, as Account settings lists it.
type PasskeyItem struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

type storedPasskey struct {
	PasskeyItem
	cred webauthn.Credential
}

// passkeysOf reads a member's passkeys, oldest first.
func (s *Service) passkeysOf(ctx context.Context, staffID string) ([]storedPasskey, error) {
	rows, err := s.q.ListPasskeys(ctx, staffID)
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	out := make([]storedPasskey, 0, len(rows))
	for _, r := range rows {
		k := storedPasskey{PasskeyItem: PasskeyItem{ID: r.ID, Name: r.Name, CreatedAt: second(r.CreatedAt), LastUsedAt: secondPtr(r.LastUsedAt)}}
		if err := json.Unmarshal(r.Credential, &k.cred); err != nil {
			// One unreadable passkey must not hide the others, or the Remove button that clears it; it just cannot answer.
			slog.WarnContext(ctx, "A saved passkey could not be read, so it cannot be used", "passkey", r.Name, "error", err.Error())
			k.cred = webauthn.Credential{}
		}
		out = append(out, k)
	}
	return out, nil
}

func credentialsOf(keys []storedPasskey) []webauthn.Credential {
	out := make([]webauthn.Credential, 0, len(keys))
	for _, k := range keys {
		if len(k.cred.ID) > 0 {
			out = append(out, k.cred)
		}
	}
	return out
}

// ListPasskeys returns the person's own passkeys, oldest first.
func (s *Service) ListPasskeys(ctx context.Context, p *Principal) ([]PasskeyItem, error) {
	keys, err := s.passkeysOf(ctx, p.StaffID)
	if err != nil {
		return nil, err
	}
	out := make([]PasskeyItem, len(keys))
	for i, k := range keys {
		out[i] = k.PasskeyItem
	}
	return out, nil
}

// PasskeyStart is the question for the person's device, and the token for the cookie that pairs the answer with it.
type PasskeyStart struct {
	Purpose string
	Token   string
	Options any
}

// askDevice keeps the question for five minutes and returns it with its token. Questions past their time go first.
func (s *Service) askDevice(ctx context.Context, purpose string, staffID *string, sd *webauthn.SessionData, opts any) (PasskeyStart, error) {
	data, err := json.Marshal(sd)
	if err != nil {
		return PasskeyStart{}, fmt.Errorf("keep passkey question: %w", err)
	}
	token, err := NewToken()
	if err != nil {
		return PasskeyStart{}, err
	}
	now := s.now()
	if err := s.q.PrunePasskeyChallenges(ctx, now); err != nil {
		return PasskeyStart{}, fmt.Errorf("clear old passkey questions: %w", err)
	}
	if err := s.q.CreatePasskeyChallenge(ctx, dbq.CreatePasskeyChallengeParams{
		TokenHash: HashToken(token), Purpose: purpose, StaffID: staffID, Data: data, ExpiresAt: now.Add(passkeyLife),
	}); err != nil {
		return PasskeyStart{}, fmt.Errorf("keep passkey question: %w", err)
	}
	return PasskeyStart{Purpose: purpose, Token: token, Options: opts}, nil
}

// takeQuestion takes the question the cookie's token names. It is taken outside any transaction, so it works once
// even when the answer is then refused; and only the person it was asked for may answer it.
func (s *Service) takeQuestion(ctx context.Context, token, purpose string, staffID *string) (webauthn.SessionData, error) {
	var sd webauthn.SessionData
	if token == "" || len(token) > 128 {
		return sd, passkeyFailed()
	}
	row, err := s.q.TakePasskeyChallenge(ctx, dbq.TakePasskeyChallengeParams{TokenHash: HashToken(token), Purpose: purpose, Now: s.now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return sd, passkeyFailed()
	}
	if err != nil {
		return sd, fmt.Errorf("take passkey question: %w", err)
	}
	if staffID != nil && (row.StaffID == nil || *row.StaffID != *staffID) {
		return sd, passkeyFailed()
	}
	if err := json.Unmarshal(row.Data, &sd); err != nil {
		return sd, fmt.Errorf("read passkey question: %w", err)
	}
	return sd, nil
}

// StartAddPasskey asks the person's device to make a passkey for Mission Control. The route has already demanded a
// fresh confirmation, so a borrowed session cannot add its own way back in.
func (s *Service) StartAddPasskey(ctx context.Context, p *Principal) (PasskeyStart, error) {
	rp, err := relyingParty(s.set.PublicBaseURL)
	if err != nil {
		return PasskeyStart{}, err
	}
	keys, err := s.passkeysOf(ctx, p.StaffID)
	if err != nil {
		return PasskeyStart{}, err
	}
	if len(keys) >= maxPasskeys {
		return PasskeyStart{}, tooManyPasskeys()
	}
	creds := credentialsOf(keys)
	opts, sd, err := rp.BeginRegistration(userOf(p, creds), webauthn.WithExclusions(webauthn.Credentials(creds).CredentialDescriptors()))
	if err != nil {
		return PasskeyStart{}, fmt.Errorf("start adding a passkey: %w", err)
	}
	return s.askDevice(ctx, passkeyAdd, &p.StaffID, sd, opts)
}

// AddPasskey checks the device's answer and keeps the new passkey under name.
func (s *Service) AddPasskey(ctx context.Context, p *Principal, token, name string, answer []byte) (PasskeyItem, error) {
	sd, err := s.takeQuestion(ctx, token, passkeyAdd, &p.StaffID)
	if err != nil {
		return PasskeyItem{}, err
	}
	rp, err := relyingParty(s.set.PublicBaseURL)
	if err != nil {
		return PasskeyItem{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(answer)
	if err != nil {
		return PasskeyItem{}, passkeyRefused(ctx, "add", err)
	}
	cred, err := rp.CreateCredential(userOf(p, nil), sd, parsed)
	if err != nil {
		return PasskeyItem{}, passkeyRefused(ctx, "add", err)
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return PasskeyItem{}, fmt.Errorf("keep passkey: %w", err)
	}
	name = passkeyName(name)
	var item PasskeyItem
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// shortcut: two adds at the same moment can both pass this count and keep 11; harmless, the cap only keeps
		// the list short.
		n, err := q.CountPasskeys(ctx, p.StaffID)
		if err != nil {
			return fmt.Errorf("count passkeys: %w", err)
		}
		if n >= maxPasskeys {
			return tooManyPasskeys()
		}
		row, err := q.AddPasskey(ctx, dbq.AddPasskeyParams{StaffID: p.StaffID, CredentialID: cred.ID, Credential: raw, Name: name, Now: s.now()})
		if errors.Is(err, pgx.ErrNoRows) {
			return passkeyExists()
		}
		if err != nil {
			return fmt.Errorf("add passkey: %w", err)
		}
		item = PasskeyItem{ID: row.ID, Name: row.Name, CreatedAt: second(row.CreatedAt), LastUsedAt: secondPtr(row.LastUsedAt)}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionPasskeyAdded, Entity: audit.EntityStaffUser, EntityID: p.StaffID,
			After: map[string]any{"passkey": row.ID, "name": row.Name},
		})
	})
	return item, err
}

// RemovePasskey deletes one of the person's own passkeys. It reports false when the id is not one of theirs, so
// nobody can tell whether it exists.
func (s *Service) RemovePasskey(ctx context.Context, p *Principal, id string) (bool, error) {
	if !IsUUID(id) {
		return false, nil
	}
	found := false
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		name, err := q.RemovePasskey(ctx, dbq.RemovePasskeyParams{ID: id, StaffID: p.StaffID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("remove passkey: %w", err)
		}
		found = true
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionPasskeyRemoved, Entity: audit.EntityStaffUser, EntityID: p.StaffID,
			Before: map[string]any{"passkey": id, "name": name},
		})
	})
	return found, err
}

// StartPasskeySignIn asks the device for any Mission Control passkey it keeps: the person is not known yet.
func (s *Service) StartPasskeySignIn(ctx context.Context) (PasskeyStart, error) {
	rp, err := relyingParty(s.set.PublicBaseURL)
	if err != nil {
		return PasskeyStart{}, err
	}
	opts, sd, err := rp.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return PasskeyStart{}, fmt.Errorf("start a passkey sign in: %w", err)
	}
	return s.askDevice(ctx, passkeySignIn, nil, sd, opts)
}

// PasskeySignIn checks the device's answer and opens the session with no password or code: Face ID was both steps.
// It works while wrong passwords have locked the account (the lock stops guessing, and a passkey cannot be guessed),
// and clears that count like any good sign in. A removed passkey, or a member who is turned off, is unknown.
func (s *Service) PasskeySignIn(ctx context.Context, token string, answer []byte, c Client) (SessionResult, error) {
	sd, err := s.takeQuestion(ctx, token, passkeySignIn, nil)
	if err != nil {
		return SessionResult{}, err
	}
	rp, err := relyingParty(s.set.PublicBaseURL)
	if err != nil {
		return SessionResult{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return SessionResult{}, passkeyRefused(ctx, "sign in", err)
	}
	var (
		key     dbq.GetPasskeyByCredentialIDRow
		st      dbq.AdminStaffUser
		unknown bool
		fault   error
	)
	find := func(rawID, handle []byte) (webauthn.User, error) {
		var err error
		if key, err = s.q.GetPasskeyByCredentialID(ctx, rawID); err != nil {
			if unknown = errors.Is(err, pgx.ErrNoRows); !unknown {
				fault = fmt.Errorf("find passkey: %w", err)
			}
			return nil, err
		}
		if st, err = s.q.GetStaffByID(ctx, key.StaffID); err != nil {
			fault = fmt.Errorf("find account: %w", err)
			return nil, err
		}
		// The handle the device gives back must be the member's own, and a member turned off is nobody.
		if string(handle) != st.ID || st.Status != "active" || s.qaBlocked(st.Email) {
			unknown = true
			return nil, errors.New("not this member's passkey, or the member is not active")
		}
		var cred webauthn.Credential
		if err := json.Unmarshal(key.Credential, &cred); err != nil {
			fault = fmt.Errorf("read passkey %s: %w", key.ID, err)
			return nil, err
		}
		return passkeyUser{id: st.ID, email: st.Email, name: st.FullName, creds: []webauthn.Credential{cred}}, nil
	}
	_, cred, err := rp.ValidatePasskeyLogin(find, sd, parsed)
	switch {
	case fault != nil:
		return SessionResult{}, fault
	case unknown:
		return SessionResult{}, passkeyUnknown()
	case err != nil:
		return SessionResult{}, passkeyRefused(ctx, "sign in", err)
	case cred.Authenticator.CloneWarning:
		return SessionResult{}, passkeyRefused(ctx, "sign in", errCopiedPasskey)
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return SessionResult{}, fmt.Errorf("keep passkey: %w", err)
	}
	now := s.now()
	var result SessionResult
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if n, err := q.UsePasskey(ctx, dbq.UsePasskeyParams{ID: key.ID, StaffID: st.ID, Credential: raw, Now: now}); err != nil {
			return fmt.Errorf("save passkey use: %w", err)
		} else if n == 0 {
			return passkeyUnknown()
		}
		if err := q.RecordSuccessfulLogin(ctx, dbq.RecordSuccessfulLoginParams{ID: st.ID, At: now}); err != nil {
			return fmt.Errorf("record sign in: %w", err)
		}
		if err := q.ClearPair(ctx, dbq.ClearPairParams{StaffID: st.ID, AddrHash: s.fromAddress(c.IP)}); err != nil {
			return fmt.Errorf("clear sign in tries: %w", err)
		}
		var err error
		if result, err = s.newSession(ctx, q, st, c); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: st.ID, ActorLabel: st.FullName, Action: audit.ActionSignedIn, Entity: audit.EntitySession, EntityID: result.ID,
			After: map[string]any{"method": methodPasskey, "passkey": key.Name},
		})
	})
	return result, err
}

// StartPasskeyStepUp asks the device to confirm it is the signed in person, with one of their own passkeys.
func (s *Service) StartPasskeyStepUp(ctx context.Context, p *Principal) (PasskeyStart, error) {
	rp, err := relyingParty(s.set.PublicBaseURL)
	if err != nil {
		return PasskeyStart{}, err
	}
	keys, err := s.passkeysOf(ctx, p.StaffID)
	if err != nil {
		return PasskeyStart{}, err
	}
	creds := credentialsOf(keys) // an unreadable passkey cannot answer, so it does not count here
	if len(creds) == 0 {
		return PasskeyStart{}, noPasskey()
	}
	opts, sd, err := rp.BeginLogin(userOf(p, creds), webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return PasskeyStart{}, fmt.Errorf("start a passkey confirmation: %w", err)
	}
	return s.askDevice(ctx, passkeyStepUp, &p.StaffID, sd, opts)
}

// PasskeyStepUp checks the answer and opens the five minute window for sensitive actions, like a fresh code does.
func (s *Service) PasskeyStepUp(ctx context.Context, p *Principal, token string, answer []byte) (time.Time, error) {
	sd, err := s.takeQuestion(ctx, token, passkeyStepUp, &p.StaffID)
	if err != nil {
		return time.Time{}, err
	}
	rp, err := relyingParty(s.set.PublicBaseURL)
	if err != nil {
		return time.Time{}, err
	}
	keys, err := s.passkeysOf(ctx, p.StaffID)
	if err != nil {
		return time.Time{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return time.Time{}, passkeyRefused(ctx, "step up", err)
	}
	cred, err := rp.ValidateLogin(userOf(p, credentialsOf(keys)), sd, parsed)
	if err != nil {
		return time.Time{}, passkeyRefused(ctx, "step up", err)
	}
	if cred.Authenticator.CloneWarning {
		return time.Time{}, passkeyRefused(ctx, "step up", errCopiedPasskey)
	}
	var used storedPasskey
	for _, k := range keys {
		if bytes.Equal(k.cred.ID, cred.ID) {
			used = k
			break
		}
	}
	if used.ID == "" {
		return time.Time{}, passkeyUnknown()
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return time.Time{}, fmt.Errorf("keep passkey: %w", err)
	}
	now := s.now()
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if n, err := q.UsePasskey(ctx, dbq.UsePasskeyParams{ID: used.ID, StaffID: p.StaffID, Credential: raw, Now: now}); err != nil {
			return fmt.Errorf("save passkey use: %w", err)
		} else if n == 0 {
			return passkeyUnknown()
		}
		if err := q.SetSessionStepUp(ctx, dbq.SetSessionStepUpParams{ID: p.SessionID, At: now}); err != nil {
			return fmt.Errorf("open step up: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionStepUp, Entity: audit.EntitySession, EntityID: p.SessionID,
			After: map[string]any{"method": methodPasskey, "passkey": used.Name},
		})
	})
	if err != nil {
		return time.Time{}, err
	}
	return now.Add(StepUpWindow), nil
}

// passkeyName keeps a passkey's label plain and short: the device it was added on, as the screen named it.
func passkeyName(name string) string {
	name = strings.TrimSpace(cleanUserAgent(name))
	if r := []rune(name); len(r) > maxPasskeyName {
		name = strings.TrimSpace(string(r[:maxPasskeyName]))
	}
	if name == "" {
		return "Passkey"
	}
	return name
}

var errCopiedPasskey = errors.New("its counter went back, so the passkey may be a copy")

// passkeyRefused logs why the library turned an answer away and gives the person one plain message.
func passkeyRefused(ctx context.Context, step string, err error) error {
	slog.WarnContext(ctx, "A passkey answer was refused", "step", step, "reason", err.Error())
	return passkeyFailed()
}

func passkeyFailed() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnauthorized, Code: "PASSKEY_FAILED", Message: "That did not go through. Please try again."}
}

func passkeyUnknown() *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusUnauthorized, Code: "PASSKEY_UNKNOWN",
		Message: "This passkey is no longer set up for Mission Control. Sign in with your password, then add it again in Account settings.",
	}
}

func noPasskey() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusConflict, Code: "NO_PASSKEY", Message: "You have no passkey here yet. Add one in Account settings."}
}

func tooManyPasskeys() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusConflict, Code: "TOO_MANY_PASSKEYS", Message: "You can keep up to 10 passkeys. Remove one first."}
}

func passkeyExists() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusConflict, Code: "PASSKEY_EXISTS", Message: "This passkey is already added."}
}
