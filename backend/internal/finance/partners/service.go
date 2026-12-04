// Package partners keeps who the company's partners are and their shares (Phase 9, step 9a). Only the owner changes
// them, replacing them all at once under the partner set's lock, with a fresh 2FA code at the route. Every action is a
// service method with its permission and audit inside, so the MCP server (Phase 18) can call it as the screens do.
// Plan: norave-workspace/08-strategy/tech/PHASE-9-EXPENSES-PLAN.md.
package partners

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/split"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// MaxPartners is the most partners at once.
const MaxPartners = 12

// Actor is who is asking, with their role and whether they are a partner (rights follow auth.Allowed).
type Actor struct {
	ID      string
	Name    string
	Role    string
	Partner bool
}

// Partner is one partner, now or in the past.
type Partner struct {
	ID       string     `json:"id"`
	StaffID  string     `json:"staff_id"`
	Name     string     `json:"name"`
	ShareBP  int        `json:"share_bp"`
	Active   bool       `json:"active"`
	JoinedAt time.Time  `json:"joined_at"`
	LeftAt   *time.Time `json:"left_at"`
	// Role and Status are the team member's today, empty when they were removed from the team.
	Role   string `json:"role"`
	Status string `json:"status"`
}

// Person is a team member the owner may make a partner.
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	Status string `json:"status"`
}

// Set is the partners now, in their order, those who were partners before, the revision an expense saves against,
// and whether they share equally. People is filled only for the owner, who may change them.
type Set struct {
	Revision int       `json:"revision"`
	Equal    bool      `json:"equal"`
	Partners []Partner `json:"partners"`
	Past     []Partner `json:"past"`
	People   []Person  `json:"people,omitempty"`
}

// Want is one partner as the owner chose them: who, and their share when not equal.
type Want struct {
	StaffID string `json:"staff_id" validate:"max=40"`
	ShareBP int    `json:"share_bp"`
}

// Input is the whole new set: the revision the page read, equal or not, and the partners in order.
type Input struct {
	Revision int    `json:"revision" validate:"min=0"`
	Equal    bool   `json:"equal"`
	Partners []Want `json:"partners" validate:"max=50"`
}

// Service reads and changes the partners. It keeps no state.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
}

// NewService builds the service.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now}
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

// List answers the partners for anyone who may see expenses, and the team to choose from for the owner.
func (s *Service) List(ctx context.Context, actor Actor) (Set, error) {
	if !auth.Allowed(actor.Role, actor.Partner, auth.PermExpensesView) {
		return Set{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	out, err := read(ctx, s.q)
	if err != nil {
		return Set{}, err
	}
	if auth.Allowed(actor.Role, actor.Partner, auth.PermPartnersManage) {
		rows, err := s.q.PartnerChoices(ctx)
		if err != nil {
			return Set{}, fmt.Errorf("read the team: %w", err)
		}
		out.People = make([]Person, 0, len(rows))
		for _, r := range rows {
			out.People = append(out.People, Person{ID: r.ID, Name: r.FullName, Role: r.Role, Status: r.Status})
		}
	}
	return out, nil
}

func read(ctx context.Context, q *dbq.Queries) (Set, error) {
	set, err := q.PartnerSet(ctx)
	if err != nil {
		return Set{}, fmt.Errorf("read the partner set: %w", err)
	}
	rows, err := q.ListPartners(ctx)
	if err != nil {
		return Set{}, fmt.Errorf("list partners: %w", err)
	}
	out := Set{Revision: int(set.Revision), Equal: set.Equal, Partners: []Partner{}, Past: []Partner{}}
	for _, r := range rows {
		p := Partner{ID: r.ID, StaffID: r.StaffID, Name: r.Name, ShareBP: int(r.ShareBp), Active: r.Active, JoinedAt: r.JoinedAt,
			LeftAt: r.LeftAt, Role: r.Role, Status: r.Status}
		if p.Active {
			out.Partners = append(out.Partners, p)
		} else {
			out.Past = append(out.Past, p)
		}
	}
	return out, nil
}

// clean checks the owner's choice and works out the shares: equal shares for an equal set, or the owner's, which must
// add to 100 percent.
func clean(in Input) ([]int, map[string]string) {
	bad := map[string]string{}
	if len(in.Partners) > MaxPartners {
		bad["partners"] = fmt.Sprintf("Keep to %d partners.", MaxPartners)
		return nil, bad
	}
	seen := map[string]bool{}
	sum := 0
	for i, w := range in.Partners {
		f := fmt.Sprintf("partners.%d", i)
		switch {
		case !auth.IsUUID(w.StaffID):
			bad[f] = "Choose the person again from the team."
		case seen[w.StaffID]:
			bad[f] = "This person is already a partner above."
		case !in.Equal && (w.ShareBP < 1 || w.ShareBP > split.Whole):
			bad[f] = "Give a share above 0 and up to 100%."
		}
		seen[w.StaffID] = true
		sum += w.ShareBP
	}
	if len(bad) > 0 {
		return nil, bad
	}
	if in.Equal {
		return split.Equal(len(in.Partners)), nil
	}
	if len(in.Partners) > 0 && sum != split.Whole {
		return nil, map[string]string{"partners": "The shares must add to 100%."}
	}
	shares := make([]int, len(in.Partners))
	for i, w := range in.Partners {
		shares[i] = w.ShareBP
	}
	return shares, nil
}

// Save replaces every partner and share at once (the owner only). The page sends the revision it read: if anyone
// changed the partners since, nothing is saved and it says so, so a split is never saved over unseen.
func (s *Service) Save(ctx context.Context, actor Actor, in Input) (Set, error) {
	if !auth.Allowed(actor.Role, actor.Partner, auth.PermPartnersManage) {
		return Set{}, problem(http.StatusForbidden, "FORBIDDEN", "Only the owner chooses the partners and their shares.", nil)
	}
	shares, bad := clean(in)
	if len(bad) > 0 {
		return Set{}, problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", bad)
	}
	var revision int
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		rev, err := q.LockPartnerSet(ctx)
		if err != nil {
			return fmt.Errorf("lock the partners: %w", err)
		}
		if int(rev) != in.Revision {
			return problem(http.StatusConflict, "STALE_VERSION", "Someone changed the partners since this page opened. Look again, then save.", nil)
		}
		before, err := read(ctx, q)
		if err != nil {
			return err
		}
		keep := make([]string, 0, len(in.Partners))
		names := make([]string, len(in.Partners))
		already := map[string]bool{}
		for _, p := range before.Partners {
			already[p.StaffID] = true
		}
		for i, w := range in.Partners {
			p, err := q.PartnerCandidate(ctx, w.StaffID)
			// A partner whose sign in was disabled stays a partner (that ends their sign in, not the partnership); a
			// disabled person is only refused as a new partner.
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && p.Status == "disabled" && !already[w.StaffID]) {
				return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.",
					map[string]string{fmt.Sprintf("partners.%d", i): "This person is no longer in the team."})
			}
			if err != nil {
				return err
			}
			keep, names[i] = append(keep, w.StaffID), p.FullName
		}
		if _, err := q.EndOtherPartners(ctx, dbq.EndOtherPartnersParams{ByName: actor.Name, Keep: keep}); err != nil {
			return fmt.Errorf("end partners: %w", err)
		}
		for i, w := range in.Partners {
			if err := q.KeepPartner(ctx, dbq.KeepPartnerParams{StaffUserID: w.StaffID, Name: names[i], ShareBp: int32(shares[i]), //nolint:gosec // checked by clean
				Position: int32(i), ByName: actor.Name}); err != nil { //nolint:gosec // at most MaxPartners
				return fmt.Errorf("keep partner: %w", err)
			}
		}
		next, err := q.BumpPartnerSet(ctx, in.Equal)
		if err != nil {
			return err
		}
		revision = int(next)
		after := make([]map[string]any, len(in.Partners))
		for i := range in.Partners {
			after[i] = map[string]any{"name": names[i], "share_bp": shares[i]}
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionPartnersSet, Entity: audit.EntityPartners, EntityID: "partners",
			Before: auditOf(before), After: map[string]any{"equal": in.Equal, "partners": after},
		})
	})
	if err != nil {
		return Set{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Partners set by %s: %d partners, %s", actor.Name, len(in.Partners), map[bool]string{true: "equal shares", false: "set shares"}[in.Equal]),
		"revision", revision)
	return s.List(ctx, actor)
}

func auditOf(s Set) map[string]any {
	ps := make([]map[string]any, len(s.Partners))
	for i, p := range s.Partners {
		ps[i] = map[string]any{"name": p.Name, "share_bp": p.ShareBP}
	}
	return map[string]any{"equal": s.Equal, "partners": ps}
}
