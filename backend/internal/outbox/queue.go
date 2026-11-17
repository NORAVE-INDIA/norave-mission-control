package outbox

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Queue is the Publishing queue of the System page: counts, a list and the dead letter retries.
type Queue struct {
	db    auth.DB
	q     *dbq.Queries
	out   *Dispatcher
	staff func(r *http.Request) (id, name string)
}

// NewQueue builds the queue. out may be nil (a retry then waits for the tick).
func NewQueue(d auth.DB, out *Dispatcher) *Queue {
	return &Queue{db: d, q: dbq.New(d), out: out, staff: func(r *http.Request) (string, string) {
		p, _ := auth.FromContext(r.Context())
		return p.StaffID, p.FullName
	}}
}

// Summary is the small card on the System page. NeedsAttention is true for a dead row, or a pending row that
// has failed three times, and raises the health status to "Needs attention".
type Summary struct {
	Pending        int        `json:"pending"`
	Dead           int        `json:"dead"`
	OldestPending  *time.Time `json:"oldest_pending_at"`
	NeedsAttention bool       `json:"needs_attention"`
}

// Item is one row of the queue list.
type Item struct {
	ID            string    `json:"id"`
	Event         string    `json:"event"`
	About         string    `json:"about"`
	Status        string    `json:"status"`
	Attempts      int       `json:"attempts"`
	LastStatus    *int      `json:"last_status"`
	LastError     string    `json:"last_error"`
	CreatedAt     time.Time `json:"created_at"`
	NextAttemptAt time.Time `json:"next_attempt_at"`
}

// Summary reads the counts.
func (qu *Queue) Summary(ctx context.Context) (Summary, error) {
	r, err := qu.q.OutboxSummary(ctx)
	if err != nil {
		return Summary{}, err
	}
	return Summary{Pending: int(r.Pending), Dead: int(r.Dead), OldestPending: oldest(r.OldestPendingAt), NeedsAttention: r.Dead > 0 || r.Struggling > 0}, nil
}

// oldest reads the min() answer, which is a time or nothing.
func oldest(v any) *time.Time {
	t, ok := v.(time.Time)
	if !ok {
		return nil
	}
	t = t.UTC()
	return &t
}

// List reads one page of rows with the given status (pending, dead, sent or all).
func (qu *Queue) List(ctx context.Context, status string, page, size int) ([]Item, int64, error) {
	rows, err := qu.q.ListOutbox(ctx, dbq.ListOutboxParams{Status: status, PageSize: int32(size), PageOffset: int32((page - 1) * size)}) //nolint:gosec // bounded by the handler
	if err != nil {
		return nil, 0, err
	}
	var total int64
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		total = r.TotalRows
		it := Item{
			ID: r.ID, Event: r.Event, About: r.About, Status: r.Status, Attempts: int(r.Attempts),
			CreatedAt: r.CreatedAt.UTC(), NextAttemptAt: r.NextAttemptAt.UTC(),
		}
		if r.LastStatus != nil {
			n := int(*r.LastStatus)
			it.LastStatus = &n
		}
		if r.LastError != nil {
			it.LastError = *r.LastError
		}
		items = append(items, it)
	}
	return items, total, nil
}

func notDead() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusConflict, Code: "NOT_DEAD", Message: "Only a call that gave up can be retried."}
}

// Retry makes a dead row pending again, with its tries counted from zero.
func (qu *Queue) Retry(ctx context.Context, actorID, actorName, id string) error {
	err := db.InTx(ctx, qu.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		n, err := q.RetryOutboxRow(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return notDead()
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actorID, ActorLabel: actorName, Action: audit.ActionOutboxRetried, Entity: audit.EntityOutbox, EntityID: id,
			After: map[string]any{"rows": 1},
		})
	})
	if err != nil {
		return err
	}
	qu.out.Dispatch(ctx, []string{id})
	return nil
}

// RetryAll makes every dead row pending again and returns how many there were.
func (qu *Queue) RetryAll(ctx context.Context, actorID, actorName string) (int, error) {
	var count int64
	err := db.InTx(ctx, qu.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		n, err := q.RetryAllDeadOutbox(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return notDead()
		}
		count = n
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actorID, ActorLabel: actorName, Action: audit.ActionOutboxRetried, Entity: audit.EntityOutbox, EntityID: "all",
			After: map[string]any{"rows": n},
		})
	})
	if err == nil {
		slog.InfoContext(ctx, "Dead store calls queued again", "rows", count)
	}
	return int(count), err
}

// Routes registers the queue routes. A nil queue registers nothing.
func Routes(r chi.Router, qu *Queue) {
	if qu == nil {
		return
	}
	view := r.With(auth.Require(auth.PermContentView))
	manage := r.With(auth.Require(auth.PermOutboxManage))

	view.Get("/outbox/summary", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		s, err := qu.Summary(ctx)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, s)
	})
	manage.Get("/outbox", func(w http.ResponseWriter, r *http.Request) {
		status := r.URL.Query().Get("status")
		switch status {
		case "":
			status = "all"
		case "pending", "dead", "sent", "all":
		default:
			httpapi.Fail(w, r, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{"status": "Choose pending, dead, sent or all."}})
			return
		}
		page, size := 1, 10
		if v := r.URL.Query().Get("page"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 100000 {
				httpapi.Fail(w, r, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{"page": "Use a page number from 1."}})
				return
			}
			page = n
		}
		if v := r.URL.Query().Get("size"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || (n != 10 && n != 20 && n != 50) {
				httpapi.Fail(w, r, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: map[string]string{"size": "Choose one of the offered page sizes."}})
				return
			}
			size = n
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		items, total, err := qu.List(ctx, status, page, size)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
	})
	manage.Post("/outbox/retry-all", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		id, name := qu.staff(r)
		n, err := qu.RetryAll(ctx, id, name)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, map[string]any{"retried": n})
	})
	manage.Post("/outbox/{id}/retry", func(w http.ResponseWriter, r *http.Request) {
		rowID := chi.URLParam(r, "id")
		if !auth.IsUUID(rowID) {
			httpapi.Fail(w, r, &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "That call was not found."})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		id, name := qu.staff(r)
		if err := qu.Retry(ctx, id, name, rowID); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, map[string]any{"retried": 1})
	})
}
