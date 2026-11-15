package analytics

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// Team devices: a partner opens a link made here on their phone or laptop, and the store stops counting that
// device. The link carries the device name and a signature made with a key only Mission Control and the store
// know. The key is the store secret analytics_team_key (32 random bytes, base64url), written here under
// STORE_SECRETS_KEY and read by the store. Changing it forgets every marked device. The key is never returned,
// logged or written to the audit log.

// TeamKeyName is the store secret that holds the key.
const TeamKeyName = "analytics_team_key"

var labelRe = regexp.MustCompile(`^[\p{L}\p{N} _-]{1,40}$`)

// Actor is the person doing it, for the audit log.
type Actor struct {
	ID   string
	Name string
}

func (s *Service) configured() error {
	if len(s.storeKey) == 0 {
		return &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "VAULT_NOT_CONFIGURED", Message: "The Vault is not set up yet."}
	}
	return nil
}

// sign is the signature of a device name: base64url without padding of HMAC-SHA256(key, "team-device:" + label).
func sign(key, label string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte("team-device:" + label))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// teamURL is the link a partner opens on the device to leave out.
func teamURL(storeURL, key, label string) string {
	return storeURL + "/api/team-device?label=" + url.QueryEscape(label) + "&sig=" + sign(key, label)
}

func newKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("make a team key: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// readKey returns the saved key, or "" when there is none yet.
func (s *Service) readKey(ctx context.Context, q *dbq.Queries) (string, error) {
	row, err := q.GetStoreSecret(ctx, TeamKeyName)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the team key: %w", err)
	}
	plain, err := crypto.OpenStoreSecret(s.storeKey, TeamKeyName, row.Ciphertext, row.Nonce)
	if err != nil {
		return "", fmt.Errorf("open the team key: %w", err)
	}
	return string(plain), nil
}

// TeamLink makes the link for a device. The key is created on first use.
func (s *Service) TeamLink(ctx context.Context, actor Actor, label string) (string, error) {
	if err := s.configured(); err != nil {
		return "", err
	}
	label = strings.TrimSpace(label)
	if !labelRe.MatchString(label) {
		return "", &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the device name.",
			Fields: map[string]string{"label": "Use 1 to 40 letters, numbers, spaces, dashes or underscores."}}
	}
	var link string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		key, err := s.readKey(ctx, q)
		if err != nil {
			return err
		}
		if key == "" {
			if key, err = s.createKey(ctx, q, actor); err != nil {
				return err
			}
		}
		link = teamURL(s.storeURL, key, label)
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionTeamLinkMade,
			Entity: audit.EntityAnalytics, EntityID: TeamKeyName, After: map[string]any{"label": label}})
	})
	if err != nil {
		return "", err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Team device link made by %s for %s", actor.Name, label))
	return link, nil
}

// createKey saves a first key unless another request just did, and returns the key that is saved.
func (s *Service) createKey(ctx context.Context, q *dbq.Queries, actor Actor) (string, error) {
	fresh, err := newKey()
	if err != nil {
		return "", err
	}
	ct, nonce, err := crypto.SealStoreSecret(s.storeKey, TeamKeyName, []byte(fresh))
	if err != nil {
		return "", fmt.Errorf("encrypt the team key: %w", err)
	}
	n, err := q.AnalyticsInsertStoreSecretIfMissing(ctx, dbq.AnalyticsInsertStoreSecretIfMissingParams{
		Name: TeamKeyName, Ciphertext: ct, Nonce: nonce, KeyVersion: crypto.KeyVersion, Actor: nilIfEmpty(actor.ID),
	})
	if err != nil {
		return "", fmt.Errorf("save the team key: %w", err)
	}
	if n == 0 { // someone else saved it first: use theirs
		key, err := s.readKey(ctx, q)
		if err != nil || key == "" {
			return "", fmt.Errorf("read the team key after a race: %w", err)
		}
		return key, nil
	}
	if err := audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionTeamKeyCreated,
		Entity: audit.EntityAnalytics, EntityID: TeamKeyName}); err != nil {
		return "", err
	}
	return fresh, nil
}

// RotateTeamKey makes a new key, so every marked device counts again until it is marked again.
func (s *Service) RotateTeamKey(ctx context.Context, actor Actor) error {
	if err := s.configured(); err != nil {
		return err
	}
	fresh, err := newKey()
	if err != nil {
		return err
	}
	ct, nonce, err := crypto.SealStoreSecret(s.storeKey, TeamKeyName, []byte(fresh))
	if err != nil {
		return fmt.Errorf("encrypt the team key: %w", err)
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.UpsertStoreSecret(ctx, dbq.UpsertStoreSecretParams{
			Name: TeamKeyName, Ciphertext: ct, Nonce: nonce, KeyVersion: crypto.KeyVersion, Actor: nilIfEmpty(actor.ID),
		}); err != nil {
			return fmt.Errorf("save the team key: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionTeamKeyChanged,
			Entity: audit.EntityAnalytics, EntityID: TeamKeyName})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Team device key changed by %s, every marked device counts again", actor.Name))
	return nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
