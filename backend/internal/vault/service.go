// Package vault is the owner only store of business records: logins, keys and
// private notes. Values are encrypted before they reach the database, listed
// without their values, and shown only after a fresh 2FA code, with every
// reveal on the audit log. See internal/vault/crypto for the formats.
package vault

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// Limits.
const (
	// DefaultCategory is used when a record has none.
	DefaultCategory = "General"
	// RevealsPerHour is how many values one person may reveal in an hour.
	RevealsPerHour = 30
	revealWindow   = time.Hour
	maxNameRunes   = 120
	maxCategory    = 60
	// nameIndex is the unique index that keeps record names apart.
	nameIndex = "vault_items_kind_name_live_key"
)

// Actor is the signed in person behind a change.
type Actor struct {
	ID   string
	Name string
}

// Service holds the Vault rules.
type Service struct {
	db     auth.DB
	q      *dbq.Queries
	master []byte
	now    func() time.Time
}

// NewService builds the service with the master key. now is time.Now outside tests.
func NewService(d auth.DB, master []byte, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), master: master, now: now}
}

// Item is a record as lists show it. The value is never part of it.
type Item struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Category           string     `json:"category"`
	Hint               *string    `json:"hint"`
	HasNotes           bool       `json:"has_notes"`
	UpdatedAt          time.Time  `json:"updated_at"`
	UpdatedByName      *string    `json:"updated_by_name"`
	LastRevealedAt     *time.Time `json:"last_revealed_at"`
	LastRevealedByName *string    `json:"last_revealed_by_name"`
}

// Revealed is a record's value and notes, sent once after step up.
type Revealed struct {
	Value string `json:"value"`
	Notes string `json:"notes"`
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func problem(status int, code, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: message}
}

func fieldProblem(field, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: map[string]string{field: message}}
}

func notFound() *httpapi.Problem {
	return problem(http.StatusNotFound, "NOT_FOUND", "That item was not found.")
}

func nameTaken() *httpapi.Problem {
	return fieldProblemCode(http.StatusConflict, "NAME_TAKEN", "name", "Something in the Vault already has this name.")
}

func fieldProblemCode(status int, code, field, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: message, Fields: map[string]string{field: message}}
}

func tooLarge() *httpapi.Problem {
	return problem(http.StatusRequestEntityTooLarge, "VALUE_TOO_LARGE", "That is too large. The most is 8 KB.")
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func isNameTaken(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == nameIndex
}

func sealedOf(it dbq.VaultItem) crypto.Sealed {
	return crypto.Sealed{
		ValueCiphertext: it.ValueCiphertext, ValueNonce: it.ValueNonce, WrappedKey: it.WrappedKey,
		WrappedKeyNonce: it.WrappedKeyNonce, NotesCiphertext: it.NotesCiphertext, NotesNonce: it.NotesNonce,
		KeyVersion: it.KeyVersion,
	}
}

// cleanName trims a name and checks its length and characters.
func cleanName(raw string) (string, *httpapi.Problem) {
	name := strings.TrimSpace(strings.ToValidUTF8(raw, ""))
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "", fieldProblem("name", "Enter a name.")
	case n > maxNameRunes:
		return "", fieldProblem("name", "Keep the name under 120 characters.")
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", fieldProblem("name", "Use letters, numbers and punctuation only.")
	}
	return name, nil
}

func cleanCategory(raw string) (string, *httpapi.Problem) {
	cat := strings.TrimSpace(strings.ToValidUTF8(raw, ""))
	switch n := utf8.RuneCountInString(cat); {
	case n == 0:
		return DefaultCategory, nil
	case n > maxCategory:
		return "", fieldProblem("category", "Keep the category under 60 characters.")
	}
	if strings.IndexFunc(cat, unicode.IsControl) >= 0 {
		return "", fieldProblem("category", "Use letters, numbers and punctuation only.")
	}
	return cat, nil
}

// List returns the records, filtered by a search word and a category, and the categories in use.
func (s *Service) List(ctx context.Context, search, category string) ([]Item, []string, error) {
	rows, err := s.q.ListVaultItems(ctx, dbq.ListVaultItemsParams{Category: category, Q: escapeLike(search)})
	if err != nil {
		return nil, nil, fmt.Errorf("list vault: %w", err)
	}
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, Item{
			ID: r.ID, Name: r.Name, Category: r.Category, Hint: r.Hint, HasNotes: r.HasNotes, UpdatedAt: r.UpdatedAt,
			UpdatedByName: orNil(r.UpdatedByName), LastRevealedAt: r.LastRevealedAt, LastRevealedByName: orNil(r.LastRevealedByName),
		})
	}
	cats, err := s.q.ListVaultCategories(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list vault categories: %w", err)
	}
	return items, append([]string{}, cats...), nil
}

// escapeLike makes a typed search word match literally inside ILIKE.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
}

func (s *Service) summary(ctx context.Context, q *dbq.Queries, id string) (Item, error) {
	r, err := q.GetVaultSummary(ctx, id)
	if isNoRows(err) {
		return Item{}, notFound()
	}
	if err != nil {
		return Item{}, fmt.Errorf("read vault item: %w", err)
	}
	return Item{
		ID: r.ID, Name: r.Name, Category: r.Category, Hint: r.Hint, HasNotes: r.HasNotes, UpdatedAt: r.UpdatedAt,
		UpdatedByName: orNil(r.UpdatedByName), LastRevealedAt: r.LastRevealedAt, LastRevealedByName: orNil(r.LastRevealedByName),
	}, nil
}

// CreateInput is a new record.
type CreateInput struct {
	Name     string
	Category string
	Value    string
	Notes    string
}

// Create encrypts and stores a new record.
func (s *Service) Create(ctx context.Context, actor Actor, in CreateInput) (Item, error) {
	name, prob := cleanName(in.Name)
	if prob != nil {
		return Item{}, prob
	}
	category, prob := cleanCategory(in.Category)
	if prob != nil {
		return Item{}, prob
	}
	if len(in.Value) > crypto.MaxValueBytes || len(in.Notes) > crypto.MaxValueBytes {
		return Item{}, tooLarge()
	}
	if strings.TrimSpace(in.Value) == "" {
		return Item{}, fieldProblem("value", "Enter the value to keep safe.")
	}
	logging.RegisterSecret(in.Value)
	id, err := crypto.NewID()
	if err != nil {
		return Item{}, err
	}
	sealed, err := crypto.SealItem(s.master, id, name, []byte(in.Value), []byte(in.Notes))
	if err != nil {
		return Item{}, fmt.Errorf("encrypt record: %w", err)
	}
	var out Item
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.InsertVaultItem(ctx, insertParams(id, name, category, sealed, actor.ID)); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionVaultCreated, Entity: audit.EntityVaultItem,
			EntityID: id, After: map[string]any{"name": name, "category": category},
		}); err != nil {
			return err
		}
		var err error
		out, err = s.summary(ctx, q, id)
		return err
	})
	if isNameTaken(err) {
		return Item{}, nameTaken()
	}
	return out, err
}

func insertParams(id, name, category string, sealed crypto.Sealed, actorID string) dbq.InsertVaultItemParams {
	return dbq.InsertVaultItemParams{
		ID: id, Kind: "record", Name: name, Category: category,
		NotesCiphertext: sealed.NotesCiphertext, NotesNonce: sealed.NotesNonce,
		ValueCiphertext: sealed.ValueCiphertext, ValueNonce: sealed.ValueNonce,
		WrappedKey: sealed.WrappedKey, WrappedKeyNonce: sealed.WrappedKeyNonce, KeyVersion: sealed.KeyVersion, Actor: &actorID,
	}
}

// Delete hides a record. Its encrypted row stays, marked deleted.
func (s *Service) Delete(ctx context.Context, actor Actor, id string) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetVaultRecordForUpdate(ctx, id)
		if isNoRows(err) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("find record: %w", err)
		}
		if _, err := q.SoftDeleteVaultRecord(ctx, dbq.SoftDeleteVaultRecordParams{ID: id, At: ptr(s.now()), Actor: &actor.ID}); err != nil {
			return fmt.Errorf("delete record: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionVaultDeleted, Entity: audit.EntityVaultItem,
			EntityID: id, Before: map[string]any{"name": cur.Name, "category": cur.Category},
		})
	})
}

// Reveal decrypts a record for its owner. The value goes in the response and
// nowhere else: the audit row holds the name only. At most 30 reveals an hour
// per person, counted from the audit log under a per person lock.
func (s *Service) Reveal(ctx context.Context, actor Actor, id string) (Revealed, error) {
	it, err := s.q.GetVaultRecord(ctx, id)
	if isNoRows(err) {
		return Revealed{}, notFound()
	}
	if err != nil {
		return Revealed{}, fmt.Errorf("find record: %w", err)
	}
	value, notes, err := crypto.OpenItem(s.master, it.ID, it.Name, sealedOf(it))
	if err != nil {
		return Revealed{}, fmt.Errorf("open record %s: %w", it.ID, err)
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockRevealQuota(ctx, actor.ID); err != nil {
			return fmt.Errorf("lock reveal quota: %w", err)
		}
		now := s.now()
		n, err := q.CountRecentReveals(ctx, dbq.CountRecentRevealsParams{Actor: &actor.ID, Since: now.Add(-revealWindow)})
		if err != nil {
			return fmt.Errorf("count reveals: %w", err)
		}
		if n >= RevealsPerHour {
			return &httpapi.Problem{
				Status: http.StatusTooManyRequests, Code: "RATE_LIMITED", RetryAfter: 10 * time.Minute,
				Message: "You have looked at 30 values in the last hour. Please wait a while and try again.",
			}
		}
		if err := q.MarkVaultRevealed(ctx, dbq.MarkVaultRevealedParams{ID: id, At: ptr(now), Actor: &actor.ID}); err != nil {
			return fmt.Errorf("mark revealed: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionVaultRevealed, Entity: audit.EntityVaultItem,
			EntityID: id, After: map[string]any{"name": it.Name},
		})
	})
	if err != nil {
		return Revealed{}, err
	}
	logging.RegisterSecret(string(value))
	return Revealed{Value: string(value), Notes: string(notes)}, nil
}

func ptr[T any](v T) *T { return &v }
