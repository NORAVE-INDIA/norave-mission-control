package payouts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// ErrNotSetUp is no live Razorpay keys saved: payouts exist only for live keys, so there is nothing to read.
var ErrNotSetUp = errors.New("razorpay live keys are not saved")

// Keys reads the saved Razorpay key ID and secret (from the Vault, Integrations, Razorpay).
type Keys func(ctx context.Context) (keyID, secret string, err error)

// Service reads Razorpay's record into Mission Control.
type Service struct {
	db   auth.DB
	q    *dbq.Queries
	keys Keys
	now  func() time.Time
	// BaseURL and HTTP point the client elsewhere (tests).
	BaseURL string
	HTTP    *http.Client
	Wait    func(ctx context.Context, d time.Duration) error
	// One sync at a time in this process. The worker runs in its own process and may sync at the same moment: that is
	// safe, every write is an upsert.
	running sync.Mutex
}

// NewService builds the service.
func NewService(d auth.DB, keys Keys, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), keys: keys, now: now}
}

// Result is what a sync brought in, or the problem that stopped it (Razorpay refused the keys, or could not be reached).
type Result struct {
	Rows    int    `json:"rows"`
	Payouts int    `json:"payouts"`
	Problem string `json:"problem"`
}

// months are this month and the one before, in IST (Razorpay's months), newest first.
func months(now time.Time) [][2]int {
	t := now.In(gst.IST)
	this := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, gst.IST)
	prev := this.AddDate(0, -1, 0)
	return [][2]int{{this.Year(), int(this.Month())}, {prev.Year(), int(prev.Month())}}
}

func unix(s int64) time.Time { return time.Unix(s, 0).UTC() }

func text(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// clip keeps a value Razorpay sent inside the column's limit (in letters, never cutting one in half), so one odd value
// never stops a sync.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// problemOf is the plain sentence for a Razorpay problem.
func problemOf(err error) string {
	if errors.Is(err, ErrRefused) {
		return "Razorpay refused the saved keys. Check them in Integrations."
	}
	return "Razorpay could not be reached. It will be tried again on its own."
}

// Sync reads this month and last month from Razorpay and keeps every row and payout. A Razorpay problem is kept as
// the sync's last problem and returned in the result, not as an error: it is not Mission Control failing.
func (s *Service) Sync(ctx context.Context) (Result, error) {
	keyID, secret, err := s.keys(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("read razorpay keys: %w", err)
	}
	if keyID == "" || secret == "" || integrations.RazorpayMode(keyID) != "live" {
		// A problem from live keys that are gone is not one now.
		if err := s.q.RazorpaySyncClear(ctx); err != nil {
			return Result{}, fmt.Errorf("clear the old problem: %w", err)
		}
		return Result{}, ErrNotSetUp
	}
	if !s.running.TryLock() {
		return Result{}, errBusy
	}
	defer s.running.Unlock()
	c := &Client{BaseURL: s.BaseURL, KeyID: keyID, Secret: secret, HTTP: s.HTTP, Wait: s.Wait}
	now := s.now()
	var rows []Row
	for _, m := range months(now) {
		got, err := c.Recon(ctx, m[0], m[1])
		if err != nil {
			return s.failed(ctx, now, err)
		}
		rows = append(rows, got...)
	}
	start := time.Date(months(now)[1][0], time.Month(months(now)[1][1]), 1, 0, 0, 0, 0, gst.IST)
	pays, err := c.Payouts(ctx, start, now)
	if err != nil {
		return s.failed(ctx, now, err)
	}
	kept := 0
	for _, r := range rows {
		if r.EntityID == "" || r.Type == "" {
			continue
		}
		var setl *string
		if id := text(r.SettlementID); id != "" {
			id = clip(id, 64)
			setl = &id
		}
		var settledAt *time.Time
		if r.SettledAt != nil && *r.SettledAt > 0 {
			t := unix(*r.SettledAt)
			settledAt = &t
		}
		if err := s.q.UpsertRazorpayRow(ctx, dbq.UpsertRazorpayRowParams{Mode: "live", Type: clip(r.Type, 20), EntityID: clip(r.EntityID, 64),
			DebitPaise: r.Debit, CreditPaise: r.Credit, AmountPaise: r.Amount, FeePaise: r.Fee, TaxPaise: r.Tax, Settled: r.Settled,
			SettlementID: setl, SettlementUtr: clip(text(r.SettlementUTR), 64), OrderID: clip(text(r.OrderID), 64),
			PaymentID: clip(text(r.PaymentID), 64), Method: clip(text(r.Method), 32), CreatedAt: unix(r.CreatedAt), SettledAt: settledAt}); err != nil {
			return Result{}, fmt.Errorf("keep razorpay row: %w", err)
		}
		kept++
	}
	keptPays := 0
	for _, p := range pays {
		if !strings.HasPrefix(p.ID, "setl_") || len(p.ID) > 45 {
			continue
		}
		if err := s.q.UpsertRazorpayPayout(ctx, dbq.UpsertRazorpayPayoutParams{ID: p.ID, Mode: "live", AmountPaise: p.Amount,
			Status: clip(p.Status, 20), Utr: clip(text(p.UTR), 64), CreatedAt: unix(p.CreatedAt)}); err != nil {
			return Result{}, fmt.Errorf("keep razorpay payout: %w", err)
		}
		keptPays++
	}
	if err := s.q.RazorpaySyncWorked(ctx, dbq.RazorpaySyncWorkedParams{At: &now, Live: true}); err != nil {
		return Result{}, fmt.Errorf("note the sync: %w", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Razorpay settlements checked: %d payouts, %d rows", keptPays, kept))
	return Result{Rows: kept, Payouts: keptPays}, nil
}

func (s *Service) failed(ctx context.Context, now time.Time, err error) (Result, error) {
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	msg := problemOf(err)
	slog.WarnContext(ctx, "Razorpay settlements could not be checked", "problem", msg, "error", err)
	if derr := s.q.RazorpaySyncFailed(context.WithoutCancel(ctx), dbq.RazorpaySyncFailedParams{At: &now, Problem: msg}); derr != nil {
		return Result{}, fmt.Errorf("note the problem: %w", derr)
	}
	return Result{Problem: msg}, nil
}

var errBusy = &httpapi.Problem{Status: http.StatusConflict, Code: "BUSY", Message: "Razorpay is being checked already. Try again in a moment."}

// Check is "Check now" on the screen: a sync for whoever may see money.
func (s *Service) Check(ctx context.Context, role string) (Result, error) {
	if !auth.Can(role, auth.PermMoneyView) {
		return Result{}, &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Your role does not allow this."}
	}
	out, err := s.Sync(ctx)
	if errors.Is(err, ErrNotSetUp) {
		return Result{}, &httpapi.Problem{Status: http.StatusConflict, Code: "NOT_SET_UP",
			Message: "Payouts come from Razorpay's live keys. Save them in Integrations, Razorpay, first."}
	}
	return out, err
}

// VaultKeys reads Razorpay's key ID and secret from the Vault on each sync, so saving new keys takes effect at once.
func VaultKeys(db dbq.DBTX, master []byte) Keys {
	rzp, _ := integrations.Find(integrations.RazorpayKey)
	return func(ctx context.Context) (string, string, error) {
		vals, err := integrations.Values(ctx, db, master, rzp)
		if err != nil {
			return "", "", err
		}
		return vals["key_id"], vals["key_secret"], nil
	}
}
