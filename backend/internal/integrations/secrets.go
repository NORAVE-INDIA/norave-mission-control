package integrations

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// cacheTTL is how long the Turnstile keys read from the Vault are reused: 60
// seconds, so another running instance picks up a saved key within a minute.
// The instance that saves refreshes its own copy at once.
const cacheTTL = 60 * time.Second

// failureTTL is how long a failed read is remembered, so a database hiccup is
// not retried on every sign in page load.
const failureTTL = 30 * time.Second

// ErrKeysUnreadable means a Turnstile key is saved in the Vault but could not be
// read or decrypted. Sign in must refuse, not fall back to the environment.
var ErrKeysUnreadable = errors.New("the saved Turnstile keys could not be read")

// TurnstileSecrets reads the Turnstile keys saved in the Vault for Mission
// Control's own sign in, with a memory cache. The Vault pair is used only when
// both the site key and the secret key are saved. Otherwise callers use the
// environment. A saved key that cannot be read is an error, never a fallback.
type TurnstileSecrets struct {
	q      *dbq.Queries
	master []byte
	now    func() time.Time
	// key is the integration whose rows are read: "turnstile", or a test's own.
	key string

	mu       sync.Mutex
	secret   string
	siteKey  string
	err      error
	loadedAt time.Time
	ttl      time.Duration
	loaded   bool
}

// NewTurnstileSecrets builds the reader. A nil master key (Vault off) makes it
// answer empty every time.
func NewTurnstileSecrets(d dbq.DBTX, master []byte, now func() time.Time) *TurnstileSecrets {
	if now == nil {
		now = time.Now
	}
	return &TurnstileSecrets{q: dbq.New(d), master: master, now: now, key: TurnstileKey}
}

// UseIntegration reads the keys of another integration with the same two fields
// instead of the real Turnstile one. Tests use it, so they never touch the saved keys.
func (t *TurnstileSecrets) UseIntegration(key string) *TurnstileSecrets {
	t.key = key
	return t
}

// Secret is the saved secret key when both keys are saved, or "" when the
// environment should be used. The error is ErrKeysUnreadable when a saved key
// cannot be read, and the caller must fail closed.
func (t *TurnstileSecrets) Secret(ctx context.Context) (string, error) {
	secret, site, err := t.get(ctx)
	if err != nil {
		return "", err
	}
	if secret == "" || site == "" {
		return "", nil
	}
	return secret, nil
}

// SiteKey is the saved site key when both keys are saved, or "" when the
// environment's site key should be used (so the page and the check always match).
func (t *TurnstileSecrets) SiteKey(ctx context.Context) string {
	secret, site, err := t.get(ctx)
	if err != nil || secret == "" || site == "" {
		return ""
	}
	return site
}

// Refresh forgets what was read, so the next call reads the Vault again.
func (t *TurnstileSecrets) Refresh() {
	t.mu.Lock()
	t.loaded = false
	t.mu.Unlock()
}

func (t *TurnstileSecrets) get(ctx context.Context) (secret, site string, err error) {
	if len(t.master) == 0 {
		return "", "", nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.loaded && t.now().Sub(t.loadedAt) < t.ttl {
		return t.secret, t.siteKey, t.err
	}
	// The read is shared by every sign in, so it must not die with the one request
	// that triggered it (a person closing the tab would otherwise lock others out).
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	secret, secretErr := t.read(ctx, t.key+".secret_key")
	site, siteErr := t.read(ctx, t.key+".site_key")
	if err := errors.Join(secretErr, siteErr); err != nil {
		// Refuse this sign in either way. Remember only a key that will not decrypt;
		// a passing database error is read again on the next sign in.
		t.loaded = errors.Is(err, errUndecryptable)
		t.secret, t.siteKey, t.err, t.loadedAt, t.ttl = "", "", ErrKeysUnreadable, t.now(), failureTTL
		return "", "", ErrKeysUnreadable
	}
	t.secret, t.siteKey, t.err, t.loadedAt, t.loaded, t.ttl = secret, site, nil, t.now(), true, cacheTTL
	return t.secret, t.siteKey, nil
}

// errUndecryptable marks a saved key that is there but cannot be opened.
var errUndecryptable = errors.New("saved key cannot be decrypted")

// read returns one saved value, "" with a nil error when it is not saved.
func (t *TurnstileSecrets) read(ctx context.Context, key string) (string, error) {
	item, err := t.q.GetIntegrationItem(ctx, key)
	if err != nil {
		if isNoRows(err) {
			return "", nil
		}
		slog.ErrorContext(ctx, "Could not read a Turnstile key from the Vault, sign in is refused until it can", "integration_key", key, "error", err)
		return "", err
	}
	value, _, err := crypto.OpenItem(t.master, item.ID, item.Name, sealedOf(item))
	if err != nil {
		slog.ErrorContext(ctx, "A Turnstile key in the Vault could not be decrypted, sign in is refused until it can", "integration_key", key)
		return "", errors.Join(errUndecryptable, err)
	}
	return string(value), nil
}
