package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Size charts (Phase 4, step 4a): a table built once (hats by head size, boots by UK size and foot length, belts by
// waist) and linked to many products, which show it beside the size picker. Like looks and stock, a chart is live when
// saved: one chart serves many products, so its change queues a store call for every live product showing it, in the
// same transaction. Plan: norave-workspace/08-strategy/tech/PHASE-4-SIZE-HELP-PLAN.md.

// Limits of a size chart. The database checks the list lengths too.
const (
	MaxChartName    = 60
	MaxChartColumns = 12
	MaxChartRows    = 30
	MaxChartCell    = 40
	MaxChartNote    = 400
)

// ChartKinds are the kinds a chart can be: a shopper keeps one size per kind in Your sizes (4b), and the store draws
// each kind's measuring figure. Full sleeve covers jackets and shirts; half sleeve jackets, shirts and t-shirts.
var ChartKinds = []string{"hats", "caps", "boots", "belts", "full_sleeve", "half_sleeve", "vests", "lowers", "other"}

// SizeChart is a chart as the screen shows it.
type SizeChart struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Kind    string     `json:"kind"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Note    string     `json:"note"`
	Version int        `json:"version"`
	// Products link to it (in the trash left out); LiveProducts of them are on the store.
	Products      int       `json:"products"`
	LiveProducts  int       `json:"live_products"`
	UpdatedByName string    `json:"updated_by_name"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ChartUser is a product that uses a chart, named so the screen can say what holds it.
type ChartUser struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// SizeChartInput is a chart as typed. Version is the one the editor read (0 for a new chart).
type SizeChartInput struct {
	Name    string     `json:"name" validate:"max=200"`
	Kind    string     `json:"kind" validate:"max=20"`
	Columns []string   `json:"columns" validate:"max=50"`
	Rows    [][]string `json:"rows" validate:"max=100"`
	Note    string     `json:"note" validate:"max=2000"`
	Version int        `json:"version" validate:"min=0"`
}

// cleanChart checks a typed chart and returns it cleaned, with the problem per field (rows.2.1).
func cleanChart(in SizeChartInput) (SizeChartInput, map[string]string) {
	bad := map[string]string{}
	out := SizeChartInput{Version: in.Version, Kind: in.Kind}
	if out.Name = storyLine(in.Name, MaxChartName, false, "name", bad); out.Name == "" && bad["name"] == "" {
		bad["name"] = "Name the chart, like Hats by head size."
	}
	if !oneOfKinds(in.Kind) {
		bad["kind"] = "Choose a kind from the list."
	}
	out.Note = storyLine(in.Note, MaxChartNote, true, "note", bad)
	if len(in.Columns) == 0 || len(in.Columns) > MaxChartColumns {
		bad["columns"] = fmt.Sprintf("Give the chart 1 to %d columns.", MaxChartColumns)
		return out, bad
	}
	seen := map[string]bool{}
	for i, c := range in.Columns {
		f := fmt.Sprintf("columns.%d", i)
		v := storyLine(c, MaxChartCell, false, f, bad)
		switch {
		case v == "" && bad[f] == "":
			bad[f] = "Name the column, like Head (cm)."
		case seen[strings.ToLower(v)]:
			bad[f] = v + " is a column twice."
		}
		seen[strings.ToLower(v)] = true
		out.Columns = append(out.Columns, v)
	}
	if len(in.Rows) > MaxChartRows {
		bad["rows"] = fmt.Sprintf("Keep to %d rows.", MaxChartRows)
		return out, bad
	}
	out.Rows = [][]string{}
	for i, r := range in.Rows {
		if len(r) != len(in.Columns) {
			bad[fmt.Sprintf("rows.%d", i)] = "Each row needs one cell per column."
			continue
		}
		row, empty := make([]string, len(r)), true
		for j, cell := range r {
			row[j] = storyLine(cell, MaxChartCell, false, fmt.Sprintf("rows.%d.%d", i, j), bad)
			empty = empty && row[j] == ""
		}
		if !empty { // an empty row is dropped, not refused
			out.Rows = append(out.Rows, row)
		}
	}
	return out, bad
}

func oneOfKinds(k string) bool {
	for _, x := range ChartKinds {
		if k == x {
			return true
		}
	}
	return false
}

func chartView(c dbq.CatalogSizeChart, products, live int32) SizeChart {
	out := SizeChart{ID: c.ID, Name: c.Name, Kind: c.Kind, Note: c.Note, Version: int(c.Version), Columns: []string{}, Rows: [][]string{},
		Products: int(products), LiveProducts: int(live), UpdatedByName: c.UpdatedByName, UpdatedAt: c.UpdatedAt.UTC()}
	_ = json.Unmarshal(c.Columns, &out.Columns)
	_ = json.Unmarshal(c.Rows, &out.Rows)
	return out
}

// chartAudit is what the audit row keeps of a chart: its words, never ids alone.
func chartAudit(c SizeChart) map[string]any {
	return map[string]any{"name": c.Name, "kind": c.Kind, "columns": c.Columns, "rows": c.Rows, "note": c.Note}
}

func canManageCharts(actor Actor) error {
	if !auth.Can(actor.Role, auth.PermCatalogManage) {
		return problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and editors change size charts.")
	}
	return nil
}

// ListSizeCharts answers every chart, by name.
func (s *Service) ListSizeCharts(ctx context.Context) ([]SizeChart, error) {
	rows, err := s.q.ListSizeCharts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list size charts: %w", err)
	}
	out := make([]SizeChart, 0, len(rows))
	for _, r := range rows {
		c := dbq.CatalogSizeChart{ID: r.ID, Name: r.Name, Kind: r.Kind, Columns: r.Columns, Rows: r.Rows, Note: r.Note, Version: r.Version,
			UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt}
		out = append(out, chartView(c, r.Products, r.LiveProducts))
	}
	return out, nil
}

// SizeChartUsers answers the products that use a chart, linked or in an unpublished draft.
func (s *Service) SizeChartUsers(ctx context.Context, id string) ([]ChartUser, error) {
	if !auth.IsUUID(id) {
		return nil, notFound("size chart")
	}
	if _, err := s.q.GetSizeChart(ctx, id); noRows(err) {
		return nil, notFound("size chart")
	} else if err != nil {
		return nil, err
	}
	return chartUsers(ctx, s.q, id)
}

func chartUsers(ctx context.Context, q *dbq.Queries, id string) ([]ChartUser, error) {
	rows, err := q.SizeChartUsers(ctx, &id)
	if err != nil {
		return nil, err
	}
	out := make([]ChartUser, 0, len(rows))
	for _, r := range rows {
		out = append(out, ChartUser{ID: r.ID, Name: r.Name, Status: r.Status})
	}
	return out, nil
}

// SaveSizeChart adds a chart (id empty) or changes one over the version its editor read. A change reaches the store
// pages of every live product showing the chart.
func (s *Service) SaveSizeChart(ctx context.Context, actor Actor, id string, in SizeChartInput) (SizeChart, error) {
	if err := canManageCharts(actor); err != nil {
		return SizeChart{}, err
	}
	in, bad := cleanChart(in)
	if len(bad) > 0 {
		return SizeChart{}, fieldsProblem(bad)
	}
	if id != "" && !auth.IsUUID(id) {
		return SizeChart{}, notFound("size chart")
	}
	var out SizeChart
	var queued []string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		self := id
		if self == "" {
			self = "00000000-0000-0000-0000-000000000000"
		}
		if taken, err := q.SizeChartNameTaken(ctx, dbq.SizeChartNameTakenParams{Name: in.Name, ID: self}); err != nil {
			return err
		} else if taken {
			return fieldProblem("name", "Another chart has that name.")
		}
		cols, rows := storyJSON(in.Columns), storyJSON(in.Rows)
		if id == "" {
			c, err := q.InsertSizeChart(ctx, dbq.InsertSizeChartParams{Name: in.Name, Kind: in.Kind, Columns: cols, Rows: rows, Note: in.Note, ByName: actor.Name})
			if uniqueOn(err, "size_charts_name_key") {
				return fieldProblem("name", "Another chart has that name.") // two saves of one name at once
			}
			if err != nil {
				return fmt.Errorf("add size chart: %w", err)
			}
			out = chartView(c, 0, 0)
			return record(ctx, q, actor, audit.ActionSizeChartCreated, audit.EntitySizeChart, c.ID, nil, chartAudit(out))
		}
		old, err := q.LockSizeChart(ctx, id)
		if noRows(err) {
			return notFound("size chart")
		}
		if err != nil {
			return err
		}
		c, err := q.UpdateSizeChart(ctx, dbq.UpdateSizeChartParams{ID: id, Version: int32(in.Version), Name: in.Name, Kind: in.Kind, //nolint:gosec // a version is small
			Columns: cols, Rows: rows, Note: in.Note, ByName: actor.Name})
		if noRows(err) {
			return stale(old.Version)
		}
		if uniqueOn(err, "size_charts_name_key") {
			return fieldProblem("name", "Another chart has that name.")
		}
		if err != nil {
			return fmt.Errorf("save size chart: %w", err)
		}
		live, err := q.LiveProductsWithSizeChart(ctx, &id)
		if err != nil {
			return err
		}
		for _, pid := range live {
			oid, err := enqueueProduct(ctx, q, outbox.ProductChanged, pid, actor.ID, 0)
			if err != nil {
				return fmt.Errorf("queue the store call: %w", err)
			}
			if oid != "" {
				queued = append(queued, oid)
			}
		}
		all, err := q.CountProductsWithSizeChart(ctx, &id)
		if err != nil {
			return fmt.Errorf("count the chart's products: %w", err)
		}
		out = chartView(c, all, int32(len(live))) //nolint:gosec // at most the number of products
		return record(ctx, q, actor, audit.ActionSizeChartUpdated, audit.EntitySizeChart, id, chartAudit(chartView(old, 0, 0)), chartAudit(out))
	})
	if err != nil {
		return SizeChart{}, err
	}
	s.dispatch(ctx, queued)
	slog.InfoContext(ctx, fmt.Sprintf("Size chart %s saved by %s", out.Name, actor.Name), "live_products", len(queued))
	return out, nil
}

// DeleteSizeChart removes a chart no product uses, linked or in an unpublished draft.
func (s *Service) DeleteSizeChart(ctx context.Context, actor Actor, id string) error {
	if err := canManageCharts(actor); err != nil {
		return err
	}
	if !auth.IsUUID(id) {
		return notFound("size chart")
	}
	var name string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		c, err := q.LockSizeChart(ctx, id)
		if noRows(err) {
			return notFound("size chart")
		}
		if err != nil {
			return err
		}
		users, err := chartUsers(ctx, q, id)
		if err != nil {
			return err
		}
		if len(users) > 0 {
			names := make([]string, 0, len(users))
			for _, u := range users {
				names = append(names, u.Name)
			}
			return problem(http.StatusConflict, "CHART_IN_USE", "Still used by "+strings.Join(names, ", ")+". Choose another chart on them first.")
		}
		if err := q.DeleteSizeChart(ctx, id); err != nil {
			return fmt.Errorf("delete size chart: %w", err)
		}
		name = c.Name
		return record(ctx, q, actor, audit.ActionSizeChartDeleted, audit.EntitySizeChart, id, chartAudit(chartView(c, 0, 0)), nil)
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Size chart %s deleted by %s", name, actor.Name))
	return nil
}
