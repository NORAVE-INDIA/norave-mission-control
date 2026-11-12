package vault

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// UpdateInput is a change to a record. A nil field keeps what is saved. An
// empty Value keeps the value, and so does an empty Notes. ClearNotes removes
// the saved notes.
type UpdateInput struct {
	Name       *string
	Category   *string
	Value      *string
	Notes      *string
	ClearNotes bool
}

// Update changes a record. Anything that touches the name, value or notes
// re-encrypts with a fresh data key and the new name bound, so a rename can
// never leave a ciphertext that is bound to the old name.
func (s *Service) Update(ctx context.Context, actor Actor, id string, in UpdateInput) (Item, error) {
	if in.Value != nil && len(*in.Value) > crypto.MaxValueBytes || in.Notes != nil && len(*in.Notes) > crypto.MaxValueBytes {
		return Item{}, tooLarge()
	}
	var out Item
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetVaultRecordForUpdate(ctx, id)
		if isNoRows(err) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("find record: %w", err)
		}
		next, changed, prob := s.plan(cur, in)
		if prob != nil {
			return prob
		}
		if len(changed) > 0 {
			if err := s.apply(ctx, q, actor, cur, next); err != nil {
				return err
			}
			before, after := map[string]any{}, map[string]any{"changed": changed}
			if next.name != cur.Name {
				before["name"], after["name"] = cur.Name, next.name
			}
			if next.category != cur.Category {
				before["category"], after["category"] = cur.Category, next.category
			}
			if err := audit.Record(ctx, q, audit.Entry{
				ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionVaultUpdated, Entity: audit.EntityVaultItem,
				EntityID: id, Before: before, After: after,
			}); err != nil {
				return err
			}
		}
		out, err = s.summary(ctx, q, id)
		return err
	})
	if isNameTaken(err) {
		return Item{}, nameTaken()
	}
	return out, err
}

// next is what a record will look like after an update.
type next struct {
	name, category string
	value, notes   []byte // nil when they are kept as saved
	reseal         bool   // the value and notes must be encrypted again
	notesCleared   bool
}

// plan works out the new state and the names of the fields that change.
func (s *Service) plan(cur dbq.VaultItem, in UpdateInput) (next, []string, *httpapi.Problem) {
	n := next{name: cur.Name, category: cur.Category}
	changed := []string{}
	if in.Name != nil {
		name, prob := cleanName(*in.Name)
		if prob != nil {
			return n, nil, prob
		}
		if name != cur.Name {
			n.name, n.reseal = name, true
			changed = append(changed, "name")
		}
	}
	if in.Category != nil {
		cat, prob := cleanCategory(*in.Category)
		if prob != nil {
			return n, nil, prob
		}
		if cat != cur.Category {
			n.category = cat
			changed = append(changed, "category")
		}
	}
	if in.Value != nil && *in.Value != "" {
		if isBlank(*in.Value) {
			return n, nil, fieldProblem("value", "Enter the value to keep safe.")
		}
		n.value, n.reseal = []byte(*in.Value), true
		changed = append(changed, "value")
		logging.RegisterSecret(*in.Value)
	}
	switch {
	case in.ClearNotes:
		if len(cur.NotesCiphertext) > 0 {
			n.notesCleared, n.reseal = true, true
			changed = append(changed, "notes")
		}
	case in.Notes != nil && *in.Notes != "":
		n.notes, n.reseal = []byte(*in.Notes), true
		changed = append(changed, "notes")
	}
	return n, changed, nil
}

func (s *Service) apply(ctx context.Context, q *dbq.Queries, actor Actor, cur dbq.VaultItem, n next) error {
	params := dbq.UpdateVaultItemParams{
		ID: cur.ID, Name: n.name, Category: n.category, Hint: cur.Hint, Actor: &actor.ID,
		NotesCiphertext: cur.NotesCiphertext, NotesNonce: cur.NotesNonce,
		ValueCiphertext: cur.ValueCiphertext, ValueNonce: cur.ValueNonce,
		WrappedKey: cur.WrappedKey, WrappedKeyNonce: cur.WrappedKeyNonce, KeyVersion: cur.KeyVersion,
	}
	if n.reseal {
		oldValue, oldNotes, err := crypto.OpenItem(s.master, cur.ID, cur.Name, sealedOf(cur))
		if err != nil {
			return fmt.Errorf("open record %s: %w", cur.ID, err)
		}
		value, notes := oldValue, oldNotes
		if n.value != nil {
			value = n.value
		}
		switch {
		case n.notes != nil:
			notes = n.notes
		case n.notesCleared:
			notes = nil
		}
		sealed, err := crypto.SealItem(s.master, cur.ID, n.name, value, notes)
		if err != nil {
			return fmt.Errorf("encrypt record: %w", err)
		}
		params.NotesCiphertext, params.NotesNonce = sealed.NotesCiphertext, sealed.NotesNonce
		params.ValueCiphertext, params.ValueNonce = sealed.ValueCiphertext, sealed.ValueNonce
		params.WrappedKey, params.WrappedKeyNonce, params.KeyVersion = sealed.WrappedKey, sealed.WrappedKeyNonce, sealed.KeyVersion
	}
	if err := q.UpdateVaultItem(ctx, params); err != nil {
		return fmt.Errorf("update record: %w", err)
	}
	return nil
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }
