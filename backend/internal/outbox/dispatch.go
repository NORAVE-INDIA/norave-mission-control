package outbox

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Budget for sending the rows a request has just written, so the request stays quick.
const requestBudget = 3 * time.Second

// batchSize is how many due rows one tick sends.
const batchSize = 50

// Dispatcher sends outbox rows. It keeps no state, so two servers can run side by side: the lease on each row
// (a claim with SKIP LOCKED) means one row is never sent twice at once.
type Dispatcher struct {
	q      *dbq.Queries
	client *Client // nil when the store calls are not set up
	jitter func() float64
	// afterSent runs once per run with the rows the store confirmed (IndexNow on production). Nil does nothing.
	afterSent func(context.Context, []dbq.OpsOutbox)
}

// WithAfterSent sets what runs after a run, with the rows the store confirmed in it.
func (d *Dispatcher) WithAfterSent(f func(context.Context, []dbq.OpsOutbox)) *Dispatcher {
	d.afterSent = f
	return d
}

// NewDispatcher builds a dispatcher. A nil client leaves rows pending and logs a warning.
func NewDispatcher(db dbq.DBTX, client *Client) *Dispatcher {
	return &Dispatcher{q: dbq.New(db), client: client, jitter: rand.Float64}
}

// Dispatch sends the given rows right after the commit that wrote them, within a 3 second budget. A failure
// never fails the request: the change is already saved and the row stays pending for the tick.
func (d *Dispatcher) Dispatch(ctx context.Context, ids []string) {
	if d == nil || len(ids) == 0 {
		return
	}
	if d.client == nil {
		slog.WarnContext(ctx, "Store calls are not set up yet", "rows", len(ids))
		return
	}
	ctx, cancel := context.WithTimeout(ctx, requestBudget)
	defer cancel()
	rows, err := d.q.ClaimOutboxIDs(ctx, ids)
	if err != nil {
		slog.WarnContext(ctx, "Could not claim store calls", "error", err)
		return
	}
	d.deliverAll(ctx, rows)
}

// deliverAll sends the rows one by one. When the time is up it stops and gives the rest back without
// counting an attempt, so they are tried again on the next tick.
func (d *Dispatcher) deliverAll(ctx context.Context, rows []dbq.OpsOutbox) int {
	var confirmed []dbq.OpsOutbox
	defer func() {
		if d.afterSent != nil && len(confirmed) > 0 {
			d.afterSent(ctx, confirmed)
		}
	}()
	for i, r := range rows {
		if ctx.Err() != nil {
			release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			for _, left := range rows[i:] {
				if err := d.q.ReleaseOutbox(release, left.ID); err != nil {
					slog.WarnContext(ctx, "Could not give a store call back", "error", err)
				}
			}
			cancel()
			break
		}
		if d.deliver(ctx, r) == Sent {
			confirmed = append(confirmed, r)
		}
	}
	return len(confirmed)
}

// RunDue sends up to 50 pending rows that are due. It is the tick job. It returns how many it sent.
func (d *Dispatcher) RunDue(ctx context.Context) (int, error) {
	if d == nil || d.client == nil {
		return 0, ErrNotSetUp
	}
	rows, err := d.q.ClaimOutboxDue(ctx, batchSize)
	if err != nil {
		return 0, err
	}
	return d.deliverAll(ctx, rows), nil
}

// deliver makes one attempt and writes the outcome, even when the caller's time is up.
func (d *Dispatcher) deliver(ctx context.Context, row dbq.OpsOutbox) Verdict {
	start := time.Now()
	status, err := d.client.Send(ctx, row)
	verdict, reason := Classify(status, err)
	attempts := int(row.Attempts) + 1
	write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var last *int32
	if status > 0 {
		s := int32(status) //nolint:gosec // an HTTP status
		last = &s
	}
	var reasonPtr *string
	if reason != "" {
		reasonPtr = &reason
	}
	if verdict == Retry && attempts >= MaxAttempts {
		verdict = Dead
	}
	var werr error
	switch verdict {
	case Sent:
		werr = d.q.MarkOutboxSent(write, dbq.MarkOutboxSentParams{ID: row.ID, LastStatus: last})
		slog.InfoContext(ctx, "Store told about a change", "event", row.Event, "attempts", attempts, "duration_ms", time.Since(start).Milliseconds())
	case Dead:
		werr = d.q.MarkOutboxDead(write, dbq.MarkOutboxDeadParams{ID: row.ID, LastStatus: last, LastError: reasonPtr})
		slog.ErrorContext(ctx, "Store call gave up", "event", row.Event, "attempts", attempts, "status", status, "reason", reason)
	default:
		wait, _ := Wait(attempts, d.jitter())
		werr = d.q.MarkOutboxRetry(write, dbq.MarkOutboxRetryParams{ID: row.ID, NextAttemptAt: time.Now().Add(wait), LastStatus: last, LastError: reasonPtr})
		slog.WarnContext(ctx, "Store call failed, will retry", "event", row.Event, "attempts", attempts, "status", status, "reason", reason)
	}
	if werr != nil {
		slog.ErrorContext(ctx, "Could not save the result of a store call", "event", row.Event, "error", werr)
	}
	return verdict
}

// Purge removes sent rows older than 30 days. Dead rows are never removed.
func (d *Dispatcher) Purge(ctx context.Context) (int, error) {
	n, err := d.q.PurgeSentOutbox(ctx, pgtype.Interval{Days: 30, Valid: true})
	return int(n), err
}
