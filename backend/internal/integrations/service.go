package integrations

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
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// Actor is the signed in person behind a change.
type Actor struct {
	ID   string
	Name string
}

// Service saves integration settings into the Vault and the store secrets.
type Service struct {
	db      auth.DB
	q       *dbq.Queries
	keys    crypto.Keys
	now     func() time.Time
	secrets *TurnstileSecrets
	testers map[string]Tester // replaces a registry tester, for tests
	// extra is an integration only tests register (see TurnstileLike). When it
	// is set, it also takes the place of Turnstile for saving and reading keys.
	extra *Integration
	// razorpayLike is a test only copy of Razorpay (see RazorpayLike). When it is set, the payments switch
	// reads its keys and writes its own switch row, so tests never touch the real ones.
	razorpayLike *Integration
}

// NewService builds the service. secrets is refreshed when Turnstile keys are saved.
func NewService(d auth.DB, keys crypto.Keys, secrets *TurnstileSecrets, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), keys: keys, now: now, secrets: secrets}
}

// WithTester replaces the connection test of one integration. Tests use it so
// they never call the outside service.
func (s *Service) WithTester(key string, t Tester) *Service {
	if s.testers == nil {
		s.testers = map[string]Tester{}
	}
	s.testers[key] = t
	return s
}

// WithTurnstileLike adds a test only copy of Turnstile that is checked, cached and
// refreshed exactly like the real one.
func (s *Service) WithTurnstileLike(in Integration) *Service {
	s.extra = &in
	return s
}

// WithRazorpayLike adds a test only copy of Razorpay that the payments switch uses instead of the real one.
func (s *Service) WithRazorpayLike(in Integration) *Service {
	s.razorpayLike = &in
	return s
}

// all is the registry plus the test only integrations.
func (s *Service) all() []Integration {
	list := Registry()
	if s.extra != nil {
		list = append(list, *s.extra)
	}
	if s.razorpayLike != nil {
		list = append(list, *s.razorpayLike)
	}
	return list
}

func (s *Service) find(key string) (Integration, bool) {
	for _, in := range s.all() {
		if in.Key == key {
			return in, true
		}
	}
	return Integration{}, false
}

// isTurnstile reports whether the key is the Turnstile integration (or its test copy).
func (s *Service) isTurnstile(key string) bool {
	return key == TurnstileKey || s.extra != nil && key == s.extra.Key
}

// FieldView is one setting as the screen shows it. A secret's value is never
// included, only whether it is set and its last four characters.
type FieldView struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Secret bool    `json:"secret"`
	Set    bool    `json:"set"`
	Hint   *string `json:"hint"`
	Value  *string `json:"value,omitempty"`
	// Optional may stay empty; Email is an email address.
	Optional bool `json:"optional"`
	Email    bool `json:"email"`
}

// View is one integration as the screen shows it.
type View struct {
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Status      string      `json:"status"` // live or later
	AvailableIn *string     `json:"available_in_step"`
	Fields      []FieldView `json:"fields"`
	LastTested  *time.Time  `json:"last_tested_at"`
	LastTestOK  *bool       `json:"last_test_ok"`
	StoreUses   bool        `json:"store_uses"`
}

func sealedOf(it dbq.VaultItem) crypto.Sealed {
	return crypto.Sealed{
		ValueCiphertext: it.ValueCiphertext, ValueNonce: it.ValueNonce, WrappedKey: it.WrappedKey,
		WrappedKeyNonce: it.WrappedKeyNonce, NotesCiphertext: it.NotesCiphertext, NotesNonce: it.NotesNonce,
		KeyVersion: it.KeyVersion,
	}
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func problem(status int, code, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: message}
}

func notFound() *httpapi.Problem {
	return problem(http.StatusNotFound, "NOT_FOUND", "That integration does not exist.")
}

func notYet(in Integration) *httpapi.Problem {
	return problem(http.StatusConflict, "NOT_YET_AVAILABLE", fmt.Sprintf("%s switches on in step %s.", in.Name, in.AvailableIn))
}

// List returns every integration with what is set. Only settings that are not
// secret are decrypted.
func (s *Service) List(ctx context.Context) ([]View, error) {
	items, err := s.q.ListIntegrationItems(ctx)
	if err != nil {
		return nil, fmt.Errorf("list integration items: %w", err)
	}
	byKey := make(map[string]dbq.VaultItem, len(items))
	for _, it := range items {
		if it.IntegrationKey != nil {
			byKey[*it.IntegrationKey] = it
		}
	}
	tests, err := s.q.ListIntegrationTests(ctx)
	if err != nil {
		return nil, fmt.Errorf("list integration tests: %w", err)
	}
	testBy := make(map[string]dbq.VaultIntegrationTest, len(tests))
	for _, t := range tests {
		testBy[t.IntegrationKey] = t
	}
	out := make([]View, 0, len(s.all()))
	for _, in := range s.all() {
		v, err := s.view(in, byKey, testBy)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) view(in Integration, byKey map[string]dbq.VaultItem, testBy map[string]dbq.VaultIntegrationTest) (View, error) {
	v := View{Key: in.Key, Name: in.Name, Description: in.Description, Status: "live", Fields: []FieldView{}, StoreUses: in.StoreUses()}
	if !in.Live() {
		step := in.AvailableIn
		v.Status, v.AvailableIn = "later", &step
	}
	for _, f := range in.Fields {
		fv := FieldView{Key: f.Key, Label: f.Label, Secret: f.Secret, Optional: f.Optional, Email: f.Email}
		if it, ok := byKey[in.ItemKey(f)]; ok {
			fv.Set, fv.Hint = true, it.Hint
			if !f.Secret {
				plain, _, err := crypto.OpenItem(s.keys.Master, it.ID, it.Name, sealedOf(it))
				switch {
				case errors.Is(err, crypto.ErrDecrypt):
					// Saved by another copy of Mission Control that shares this database under its own Vault key
					// (local runs and staging share the development database). It shows as saved; its text is
					// readable only there, and saving it here replaces it.
					slog.Warn("An integration setting was saved under another Vault key and cannot be read here", "setting", in.ItemKey(f))
				case err != nil:
					return View{}, fmt.Errorf("open %s: %w", in.ItemKey(f), err)
				default:
					text := string(plain)
					fv.Value = &text
				}
			}
		}
		v.Fields = append(v.Fields, fv)
	}
	if t, ok := testBy[in.Key]; ok {
		at, good := t.TestedAt, t.Ok
		v.LastTested, v.LastTestOK = &at, &good
	}
	return v, nil
}

// One returns a single integration.
func (s *Service) One(ctx context.Context, key string) (View, error) {
	list, err := s.List(ctx)
	if err != nil {
		return View{}, err
	}
	for _, v := range list {
		if v.Key == key {
			return v, nil
		}
	}
	return View{}, notFound()
}

// cleanValue trims a typed setting and refuses line breaks and control characters inside it, and spaces too
// unless the field allows them.
func cleanValue(raw string, spaces bool) (string, string) {
	v := strings.TrimSpace(raw)
	if len(v) > crypto.MaxValueBytes {
		return "", "TOO_LARGE"
	}
	for _, r := range v {
		if r == ' ' && spaces {
			continue
		}
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			if spaces {
				return "", "Remove line breaks."
			}
			return "", "Remove spaces and line breaks."
		}
	}
	return v, ""
}

// hintOf is the last four characters (runes, not bytes) of a secret that is at
// least 16 characters long, shown as the mask tail. A shorter secret has no hint,
// so four characters never give away a large part of it.
func hintOf(value string) *string {
	runes := []rune(value)
	// A key file ends the same way for everyone, so its tail says nothing.
	if len(runes) < 16 || runes[0] == '{' {
		return nil
	}
	tail := string(runes[len(runes)-4:])
	return &tail
}

// Save writes the typed settings. An empty value keeps what is saved. Vault rows
// and store secrets change in one transaction, with the audit row.
func (s *Service) Save(ctx context.Context, actor Actor, key string, typed map[string]string) (View, error) {
	in, ok := s.find(key)
	if !ok {
		return View{}, notFound()
	}
	if !in.Live() {
		return View{}, notYet(in)
	}
	changes := map[string]string{}
	bad := map[string]string{}
	for k, raw := range typed {
		f, known := in.Field(k)
		if !known {
			bad[k] = "This setting does not exist."
			continue
		}
		if f.Squash {
			raw = strings.ReplaceAll(raw, " ", "")
		}
		if in.Key == GoogleSearchKey {
			raw = oneLine(raw)
		}
		v, why := cleanValue(raw, f.Spaces)
		switch {
		case why == "TOO_LARGE":
			return View{}, problem(http.StatusRequestEntityTooLarge, "VALUE_TOO_LARGE", "That value is too large. The most is 8 KB.")
		case why != "":
			bad[k] = why
		case (in.Key == RazorpayKey || s.isRazorpay(in.Key)) && k == "key_id" && v != "" && RazorpayMode(v) == "":
			bad[k] = "A Razorpay key ID starts with rzp_test_ or rzp_live_."
		case in.Key == GoogleSearchKey && v != "" && !isKeyFile(v):
			bad[k] = "This is not a service account key. Copy everything in the file Google downloaded, from the first { to the last }."
		case v != "":
			changes[k] = v
		}
	}
	if len(bad) > 0 {
		return View{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: bad}
	}
	if len(changes) == 0 {
		return s.One(ctx, key)
	}
	if err := s.checkNewSecret(ctx, in, changes); err != nil {
		return View{}, err
	}
	changed := []string{}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := s.checkKeyAgainstSwitch(ctx, q, in, changes); err != nil {
			return err
		}
		for _, f := range in.Fields { // registry order keeps the audit row stable
			v, ok := changes[f.Key]
			if !ok {
				continue
			}
			if err := s.writeField(ctx, q, actor, in, f, v); err != nil {
				return err
			}
			changed = append(changed, f.Key)
		}
		// New keys have not been checked yet.
		if err := q.ClearIntegrationTest(ctx, in.Key); err != nil {
			return fmt.Errorf("clear last test: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionIntegrationSaved,
			Entity: audit.EntityIntegration, EntityID: in.Key, After: map[string]any{"integration": in.Name, "changed": changed},
		})
	})
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return View{}, problem(http.StatusConflict, "CONFLICT", "Someone else saved these settings at the same moment. Please try again.")
		}
		return View{}, err
	}
	if s.isTurnstile(in.Key) && s.secrets != nil {
		s.secrets.Refresh()
	}
	return s.One(ctx, key)
}

// checkNewSecret asks Cloudflare about a new Turnstile secret before it is saved.
// A wrong secret would lock everyone out of sign in, so it is refused. No answer
// from Cloudflare is not a verdict, and the save goes ahead.
func (s *Service) checkNewSecret(ctx context.Context, in Integration, changes map[string]string) error {
	secret, ok := changes["secret_key"]
	if !s.isTurnstile(in.Key) || !ok {
		return nil
	}
	tester := s.testerFor(in)
	if tester == nil {
		return nil
	}
	out, err := tester.Test(ctx, map[string]string{"secret_key": secret})
	if err != nil {
		return err
	}
	if out.Conclusive && !out.OK {
		return problem(http.StatusUnprocessableEntity, "TURNSTILE_SECRET_REJECTED", "Cloudflare says this secret key is wrong, so it was not saved.")
	}
	return nil
}

// testerFor is the connection test of an integration, a test's fake first.
func (s *Service) testerFor(in Integration) Tester {
	if t, ok := s.testers[in.Key]; ok {
		return t
	}
	return in.Tester
}

func (s *Service) writeField(ctx context.Context, q *dbq.Queries, actor Actor, in Integration, f Field, value string) error {
	itemKey := in.ItemKey(f)
	var hint *string
	if f.Secret {
		hint = hintOf(value)
	}
	existing, err := q.GetIntegrationItemForUpdate(ctx, itemKey)
	switch {
	case err == nil:
		sealed, err := crypto.SealItem(s.keys.Master, existing.ID, existing.Name, []byte(value), nil)
		if err != nil {
			return fmt.Errorf("encrypt %s: %w", itemKey, err)
		}
		err = q.UpdateVaultItem(ctx, dbq.UpdateVaultItemParams{
			ID: existing.ID, Name: existing.Name, Category: existing.Category, Hint: hint,
			ValueCiphertext: sealed.ValueCiphertext, ValueNonce: sealed.ValueNonce,
			WrappedKey: sealed.WrappedKey, WrappedKeyNonce: sealed.WrappedKeyNonce, KeyVersion: sealed.KeyVersion, Actor: &actor.ID,
		})
		if err != nil {
			return fmt.Errorf("update %s: %w", itemKey, err)
		}
	case isNoRows(err):
		id, err := crypto.NewID()
		if err != nil {
			return err
		}
		name := in.ItemName(f)
		sealed, err := crypto.SealItem(s.keys.Master, id, name, []byte(value), nil)
		if err != nil {
			return fmt.Errorf("encrypt %s: %w", itemKey, err)
		}
		err = q.InsertVaultItem(ctx, dbq.InsertVaultItemParams{
			ID: id, Kind: "integration", Name: name, Category: Category, IntegrationKey: &itemKey, Hint: hint,
			ValueCiphertext: sealed.ValueCiphertext, ValueNonce: sealed.ValueNonce,
			WrappedKey: sealed.WrappedKey, WrappedKeyNonce: sealed.WrappedKeyNonce, KeyVersion: sealed.KeyVersion, Actor: &actor.ID,
		})
		if err != nil {
			return fmt.Errorf("insert %s: %w", itemKey, err)
		}
	default:
		return fmt.Errorf("find %s: %w", itemKey, err)
	}
	if !f.Store {
		return nil
	}
	ct, nonce, err := crypto.SealStoreSecret(s.keys.Store, in.StoreName(f), []byte(value))
	if err != nil {
		return fmt.Errorf("encrypt store secret %s: %w", in.StoreName(f), err)
	}
	if err := q.UpsertStoreSecret(ctx, dbq.UpsertStoreSecretParams{
		Name: in.StoreName(f), Ciphertext: ct, Nonce: nonce, KeyVersion: crypto.KeyVersion, Actor: &actor.ID,
	}); err != nil {
		return fmt.Errorf("write store secret %s: %w", in.StoreName(f), err)
	}
	return nil
}

// Test checks the saved settings with the outside service and records the
// result when it is conclusive. An unreachable service records nothing.
func (s *Service) Test(ctx context.Context, actor Actor, key string) (Outcome, error) {
	in, ok := s.find(key)
	if !ok {
		return Outcome{}, notFound()
	}
	tester := s.testerFor(in)
	if !in.Live() || tester == nil {
		return Outcome{}, notYet(in)
	}
	values := map[string]string{}
	for _, f := range in.Fields {
		it, err := s.q.GetIntegrationItem(ctx, in.ItemKey(f))
		if isNoRows(err) {
			continue
		}
		if err != nil {
			return Outcome{}, fmt.Errorf("find %s: %w", in.ItemKey(f), err)
		}
		plain, _, err := crypto.OpenItem(s.keys.Master, it.ID, it.Name, sealedOf(it))
		if err != nil {
			return Outcome{}, fmt.Errorf("open %s: %w", in.ItemKey(f), err)
		}
		values[f.Key] = string(plain)
	}
	out, err := tester.Test(ctx, values)
	if err != nil {
		return Outcome{}, err
	}
	if !out.Conclusive {
		return out, nil
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.SetIntegrationTest(ctx, dbq.SetIntegrationTestParams{
			IntegrationKey: in.Key, TestedAt: s.now(), Ok: out.OK, Actor: &actor.ID,
		}); err != nil {
			return fmt.Errorf("save test result: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionIntegrationTested,
			Entity: audit.EntityIntegration, EntityID: in.Key, After: map[string]any{"ok": out.OK},
		})
	})
	return out, err
}
