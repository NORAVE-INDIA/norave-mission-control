package integrations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// PaymentsEngineSecret is the store secret the store reads to pick its payment engine (S9a). Not set, or any
// value it does not know, means the simulator. The store also falls back to the simulator when the saved
// Razorpay key does not match the mode, never to live.
const PaymentsEngineSecret = "payments_engine"

// The three positions of the payments switch.
const (
	EngineSimulator    = "simulator"
	EngineRazorpayTest = "razorpay_test"
	EngineRazorpayLive = "razorpay_live"
)

// RazorpayLike is a copy of the Razorpay integration under another key, with its own Vault rows, store
// secrets and switch row. Tests register one so they never write the real keys or move the real switch.
func RazorpayLike(key string) Integration {
	in, _ := Find(RazorpayKey)
	in.Key, in.Name = key, "Test "+in.Name
	return in
}

// razorpay is the integration the switch reads keys from: the real one, or a test's copy.
func (s *Service) razorpay() Integration {
	if s.razorpayLike != nil {
		return *s.razorpayLike
	}
	in, _ := Find(RazorpayKey)
	return in
}

// isRazorpay reports whether the key is the Razorpay integration (or its test copy).
func (s *Service) isRazorpay(key string) bool { return key == s.razorpay().Key }

// engineSecret is the store secret row of the switch: the real one, or a test's own.
func (s *Service) engineSecret() string {
	if s.razorpayLike != nil {
		return s.razorpayLike.Key + "_" + PaymentsEngineSecret
	}
	return PaymentsEngineSecret
}

// razorpayModeOf is the key mode a position needs, "" for the simulator.
func razorpayModeOf(engine string) string {
	switch engine {
	case EngineRazorpayTest:
		return "test"
	case EngineRazorpayLive:
		return "live"
	}
	return ""
}

// validEngine reports whether the switch has this position.
func validEngine(engine string) bool {
	return engine == EngineSimulator || engine == EngineRazorpayTest || engine == EngineRazorpayLive
}

// PaymentsView is the switch as the Razorpay card shows it.
type PaymentsView struct {
	Engine string `json:"engine"`
	// KeyMode is "test" or "live" from the saved key ID, "" when no key is saved.
	KeyMode string `json:"key_mode"`
	// SecretSaved is true when the key secret is saved too, so Razorpay can be used.
	SecretSaved bool `json:"secret_saved"`
}

// PaymentsEngine reads the switch and what the saved Razorpay key allows.
func (s *Service) PaymentsEngine(ctx context.Context) (PaymentsView, error) {
	return s.paymentsView(ctx, s.db)
}

func (s *Service) paymentsView(ctx context.Context, d dbq.DBTX) (PaymentsView, error) {
	engine, err := s.readEngine(ctx, dbq.New(d))
	if err != nil {
		return PaymentsView{}, err
	}
	values, err := Values(ctx, d, s.keys.Master, s.razorpay())
	if errors.Is(err, errUndecryptable) {
		// Keys saved by another Mission Control are no keys here until they are saved again.
		values = map[string]string{}
	} else if err != nil {
		return PaymentsView{}, err
	}
	return PaymentsView{Engine: engine, KeyMode: RazorpayMode(values["key_id"]), SecretSaved: values["key_secret"] != ""}, nil
}

// readEngine is the saved position, the simulator when nothing is saved.
func (s *Service) readEngine(ctx context.Context, q *dbq.Queries) (string, error) {
	name := s.engineSecret()
	row, err := q.GetStoreSecret(ctx, name)
	if isNoRows(err) {
		return EngineSimulator, nil
	}
	if err != nil {
		return "", fmt.Errorf("read payments switch: %w", err)
	}
	plain, err := crypto.OpenStoreSecret(s.keys.Store, name, row.Ciphertext, row.Nonce)
	if errors.Is(err, crypto.ErrDecrypt) {
		// Saved by a Mission Control with another key (local and staging share the development database). Read as the
		// simulator, never as live, so the card loads and the next save or switch writes it again with this server's key.
		slog.ErrorContext(ctx, "The payments switch was saved with another key and is read as the test checkout until it is set again")
		return EngineSimulator, nil
	}
	if err != nil {
		return "", fmt.Errorf("open payments switch: %w", err)
	}
	if engine := string(plain); validEngine(engine) {
		return engine, nil
	}
	return EngineSimulator, nil
}

// SetPaymentsEngine moves the switch. The route has checked payments.switch and a fresh code; real payments
// also need payments.live, checked here again, and a saved live key. Nothing changes when the position is the same.
func (s *Service) SetPaymentsEngine(ctx context.Context, actor Actor, role, engine string) (PaymentsView, error) {
	if !validEngine(engine) {
		return PaymentsView{}, problem(http.StatusBadRequest, "VALIDATION", "Choose the simulator, Razorpay test or real payments.")
	}
	if !auth.Can(role, auth.PermPaymentsSwitch) {
		return PaymentsView{}, problem(http.StatusForbidden, "FORBIDDEN", "Only owners and admins switch payments.")
	}
	if engine == EngineRazorpayLive && !auth.Can(role, auth.PermPaymentsLive) {
		return PaymentsView{}, problem(http.StatusForbidden, "FORBIDDEN", "Only the owner turns on real payments.")
	}
	var out PaymentsView
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Two people switching at once take turns, so the check below sees the latest position.
		if err := q.LockPaymentsSwitch(ctx); err != nil {
			return fmt.Errorf("lock payments switch: %w", err)
		}
		now, err := s.paymentsView(ctx, tx)
		if err != nil {
			return err
		}
		if now.Engine == engine {
			out = now
			return nil
		}
		if err := needKeys(now, engine); err != nil {
			return err
		}
		if now.Engine == EngineRazorpayLive && !auth.Can(role, auth.PermPaymentsLive) {
			return problem(http.StatusForbidden, "FORBIDDEN", "Only the owner turns real payments off.")
		}
		ct, nonce, err := crypto.SealStoreSecret(s.keys.Store, s.engineSecret(), []byte(engine))
		if err != nil {
			return fmt.Errorf("encrypt payments switch: %w", err)
		}
		if err := q.UpsertStoreSecret(ctx, dbq.UpsertStoreSecretParams{
			Name: s.engineSecret(), Ciphertext: ct, Nonce: nonce, KeyVersion: crypto.KeyVersion, Actor: &actor.ID,
		}); err != nil {
			return fmt.Errorf("write payments switch: %w", err)
		}
		if err := audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionPaymentsSwitched,
			Entity: audit.EntityIntegration, EntityID: s.razorpay().Key,
			Before: map[string]any{"engine": now.Engine}, After: map[string]any{"engine": engine},
		}); err != nil {
			return err
		}
		now.Engine = engine
		out = now
		return nil
	})
	return out, err
}

// needKeys refuses a Razorpay position whose keys are not saved or are of the other kind.
func needKeys(now PaymentsView, engine string) error {
	want := razorpayModeOf(engine)
	switch {
	case want == "":
		return nil
	case now.KeyMode == "" || !now.SecretSaved:
		return problem(http.StatusConflict, "RAZORPAY_KEYS_MISSING", "Save the Razorpay key ID and key secret first.")
	case want == "live" && now.KeyMode != "live":
		return problem(http.StatusConflict, "RAZORPAY_KEYS_MISMATCH", "Real payments need live keys, starting with rzp_live_. The saved keys are test keys.")
	case want == "test" && now.KeyMode != "test":
		return problem(http.StatusConflict, "RAZORPAY_KEYS_MISMATCH", "Razorpay test needs test keys, starting with rzp_test_. The saved keys are live keys.")
	}
	return nil
}

// checkKeyAgainstSwitch refuses saving a key of the other kind while the switch uses Razorpay, which would
// quietly drop the store back to the simulator.
// It runs inside the save's transaction and takes the switch's lock, so a switch at the same moment waits.
func (s *Service) checkKeyAgainstSwitch(ctx context.Context, q *dbq.Queries, in Integration, changes map[string]string) error {
	id, ok := changes["key_id"]
	if !s.isRazorpay(in.Key) || !ok {
		return nil
	}
	if err := q.LockPaymentsSwitch(ctx); err != nil {
		return fmt.Errorf("lock payments switch: %w", err)
	}
	engine, err := s.readEngine(ctx, q)
	if err != nil {
		return err
	}
	if want := razorpayModeOf(engine); want != "" && RazorpayMode(id) != want {
		return problem(http.StatusConflict, "PAYMENTS_SWITCH_IN_USE", "Payments use these keys right now. Switch payments to the simulator first, then save the new keys.")
	}
	return nil
}
