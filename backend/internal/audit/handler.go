package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// istZone is IST (UTC+5:30), which the Audit log page filters by.
var istZone = time.FixedZone("IST", 5*3600+30*60)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Middleware stores the caller's address on the request context so Record can write it.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(WithIP(r.Context(), logging.ClientIP(r))))
	})
}

// Lister is what the handler reads through.
type Lister interface {
	ListAuditLog(ctx context.Context, arg dbq.ListAuditLogParams) ([]dbq.ListAuditLogRow, error)
	CountAuditLog(ctx context.Context, arg dbq.CountAuditLogParams) (int64, error)
}

// Item is one row of the Audit log page.
type Item struct {
	ID         int64           `json:"id"`
	CreatedAt  time.Time       `json:"created_at"`
	ActorLabel string          `json:"actor_label"`
	Action     string          `json:"action"`
	Entity     string          `json:"entity"`
	EntityID   string          `json:"entity_id"`
	Before     json.RawMessage `json:"before"`
	After      json.RawMessage `json:"after"`
	IP         string          `json:"ip"`
	// Via is the app a change came through, for example "Claude Code"; empty for the screens.
	Via string `json:"via"`
}

// ListResponse is the body of GET /v1/audit.
type ListResponse struct {
	Items []Item `json:"items"`
	Total int64  `json:"total"`
	Page  int    `json:"page"`
	Size  int    `json:"size"`
}

// Routes registers GET /audit behind guard (the audit.view permission).
func Routes(r chi.Router, q Lister, guard func(http.Handler) http.Handler) {
	r.With(guard).Get("/audit", list(q))
}

// listQuery is the parsed, validated query string.
type listQuery struct {
	Page, Size     int
	ActorID        *string
	ActorLabel     *string
	Action, Entity *string
	From, To       time.Time // zero means open; To is exclusive
	hasFrom, hasTo bool
}

var allowedSizes = map[int]bool{10: true, 20: true, 50: true, 100: true}

const maxFilterLen = 100

func parseListQuery(r *http.Request) (listQuery, map[string]string) {
	v := r.URL.Query()
	q := listQuery{Page: 1, Size: 20}
	fields := map[string]string{}

	if s := v.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 1_000_000 {
			fields["page"] = "Page must be a number from 1."
		} else {
			q.Page = n
		}
	}
	if s := v.Get("size"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || !allowedSizes[n] {
			fields["size"] = "Choose 10, 20, 50 or 100."
		} else {
			q.Size = n
		}
	}
	if s := strings.TrimSpace(v.Get("actor")); s != "" {
		switch {
		case len(s) > maxFilterLen:
			fields["actor"] = "That is too long."
		case uuidPattern.MatchString(s):
			q.ActorID = &s
		default:
			esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
			q.ActorLabel = &esc
		}
	}
	for name, dst := range map[string]**string{"action": &q.Action, "entity": &q.Entity} {
		if s := strings.TrimSpace(v.Get(name)); s != "" {
			if len(s) > maxFilterLen {
				fields[name] = "That is too long."
				continue
			}
			s := s
			*dst = &s
		}
	}
	if s := v.Get("from"); s != "" {
		if d, err := time.ParseInLocation(time.DateOnly, s, istZone); err != nil {
			fields["from"] = "Use a date like 2026-11-12."
		} else {
			q.From, q.hasFrom = d, true
		}
	}
	if s := v.Get("to"); s != "" {
		if d, err := time.ParseInLocation(time.DateOnly, s, istZone); err != nil {
			fields["to"] = "Use a date like 2026-11-12."
		} else {
			q.To, q.hasTo = d.AddDate(0, 0, 1), true
		}
	}
	if q.hasFrom && q.hasTo && !q.To.After(q.From) {
		fields["to"] = "The end date must not be before the start date."
	}
	return q, fields
}

func list(q Lister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		lq, fields := parseListQuery(r)
		if len(fields) > 0 {
			httpapi.Error(w, r, http.StatusBadRequest, "VALIDATION", "Please check the filters.", fields)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		var from, to *time.Time
		if lq.hasFrom {
			from = &lq.From
		}
		if lq.hasTo {
			to = &lq.To
		}
		total, err := q.CountAuditLog(ctx, dbq.CountAuditLogParams{
			ActorID: lq.ActorID, ActorLabel: lq.ActorLabel, Action: lq.Action, Entity: lq.Entity, FromAt: from, ToAt: to,
		})
		if err != nil {
			httpapi.Internal(w, r, err)
			return
		}
		rows, err := q.ListAuditLog(ctx, dbq.ListAuditLogParams{
			ActorID: lq.ActorID, ActorLabel: lq.ActorLabel, Action: lq.Action, Entity: lq.Entity, FromAt: from, ToAt: to,
			PageSize: int32(lq.Size), PageOffset: int32((lq.Page - 1) * lq.Size), //nolint:gosec // both are bounded by the parser
		})
		if err != nil {
			httpapi.Internal(w, r, err)
			return
		}
		items := make([]Item, 0, len(rows))
		for _, row := range rows {
			items = append(items, Item{
				ID: row.ID, CreatedAt: row.CreatedAt.UTC(), ActorLabel: row.ActorLabel, Action: row.Action,
				Entity: row.Entity, EntityID: row.EntityID, Before: rawOrNull(row.Before), After: rawOrNull(row.After), IP: row.Ip, Via: row.Via,
			})
		}
		httpapi.JSON(w, http.StatusOK, ListResponse{Items: items, Total: total, Page: lq.Page, Size: lq.Size})
	}
}

func rawOrNull(b []byte) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("null")
	}
	return json.RawMessage(b)
}
