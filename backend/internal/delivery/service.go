// Package delivery keeps the delivery settings (S9c): the working days a Ready to ship piece takes to leave us and
// the couriers a parcel can go with. The store reads the window through content_public.delivery_v1 when a shopper
// checks out; a paid order keeps its own leave-by date, so a change applies to new orders only.
package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Limits of the form.
const (
	MaxDays = 30
	// Long on the road (13b-3a): a parcel on its way this many days without a delivery needs a look.
	MinRoadDays     = 3
	DefaultRoadDays = 7
	// Courier working days (19f3): the owner's figures given to Google Merchant Center, 3 Dec 2026.
	DefaultCourierMin = 3
	DefaultCourierMax = 7
	MaxCouriers       = 20
	maxName           = 40
	maxTrackURL       = 300
	NumberMarker      = "{number}"
)

// Courier is one courier a parcel can go with. TrackURL is empty or an https address with {number} where the
// tracking number goes.
type Courier struct {
	Name     string `json:"name"`
	TrackURL string `json:"track_url"`
}

// Input is the form as a person saves it.
type Input struct {
	ReadyMinDays int  `json:"ready_min_days"`
	ReadyMaxDays int  `json:"ready_max_days"`
	RoadDays     *int `json:"road_days"` // nil when not sent: the saved line stays as it is
	// The courier's working days once a piece leaves us; nil when not sent, so the saved days stay.
	CourierMinDays *int      `json:"courier_min_days"`
	CourierMaxDays *int      `json:"courier_max_days"`
	Couriers       []Courier `json:"couriers"`
}

// Version is one saved version in the history.
type Version struct {
	Version       int       `json:"version"`
	ReadyMinDays  int       `json:"ready_min_days"`
	ReadyMaxDays  int       `json:"ready_max_days"`
	RoadDays      int       `json:"road_days"`
	CourierMin    int       `json:"courier_min_days"`
	CourierMax    int       `json:"courier_max_days"`
	Couriers      int       `json:"couriers"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
}

// Settings is the page: the current version and the history.
type Settings struct {
	Version       int       `json:"version"`
	ReadyMinDays  int       `json:"ready_min_days"`
	ReadyMaxDays  int       `json:"ready_max_days"`
	RoadDays      int       `json:"road_days"`
	CourierMin    int       `json:"courier_min_days"`
	CourierMax    int       `json:"courier_max_days"`
	Couriers      []Courier `json:"couriers"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	Versions      []Version `json:"versions"`
}

// Actor is the person saving.
type Actor struct{ ID, Name string }

// Service reads and saves the delivery settings. It keeps no state.
type Service struct {
	db auth.DB
	q  *dbq.Queries
}

// NewService builds the service.
func NewService(d auth.DB) *Service { return &Service{db: d, q: dbq.New(d)} }

func invalid(fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: fields}
}

// Clean checks the form and returns it trimmed, or the fields to fix.
func (in Input) Clean() (Input, map[string]string) {
	bad := map[string]string{}
	if in.ReadyMinDays < 1 || in.ReadyMinDays > MaxDays {
		bad["ready_min_days"] = "Use 1 to 30 working days."
	}
	if in.ReadyMaxDays < 1 || in.ReadyMaxDays > MaxDays {
		bad["ready_max_days"] = "Use 1 to 30 working days."
	} else if in.ReadyMaxDays < in.ReadyMinDays {
		bad["ready_max_days"] = "Use the same number as the first one or more."
	}
	if in.RoadDays != nil && (*in.RoadDays < MinRoadDays || *in.RoadDays > MaxDays) {
		bad["road_days"] = "Use 3 to 30 days."
	}
	for key, n := range map[string]*int{"courier_min_days": in.CourierMinDays, "courier_max_days": in.CourierMaxDays} {
		if n != nil && (*n < 1 || *n > MaxDays) {
			bad[key] = "Use 1 to 30 working days."
		}
	}
	if in.CourierMinDays != nil && in.CourierMaxDays != nil && bad["courier_min_days"] == "" && bad["courier_max_days"] == "" && *in.CourierMaxDays < *in.CourierMinDays {
		bad["courier_max_days"] = "Use the same number as the first one or more."
	}
	out := Input{ReadyMinDays: in.ReadyMinDays, ReadyMaxDays: in.ReadyMaxDays, RoadDays: in.RoadDays, CourierMinDays: in.CourierMinDays, CourierMaxDays: in.CourierMaxDays,
		Couriers: make([]Courier, 0, len(in.Couriers))}
	switch {
	case len(in.Couriers) == 0:
		bad["couriers"] = "Add at least one courier."
	case len(in.Couriers) > MaxCouriers:
		bad["couriers"] = "Keep to 20 couriers or fewer."
	}
	seen := map[string]bool{}
	for i, c := range in.Couriers {
		key := "couriers." + strconv.Itoa(i)
		name, ok := catalog.CleanText(c.Name, false)
		switch {
		case !ok:
			bad[key+".name"] = "Remove the special characters."
		case name == "":
			bad[key+".name"] = "Write the courier's name."
		case len([]rune(name)) > maxName:
			bad[key+".name"] = "Keep the name to 40 characters or fewer."
		case seen[strings.ToLower(name)]:
			bad[key+".name"] = "This courier is already in the list."
		}
		seen[strings.ToLower(name)] = true
		track := strings.TrimSpace(c.TrackURL)
		if msg := checkTrackURL(track); msg != "" {
			bad[key+".track_url"] = msg
		}
		out.Couriers = append(out.Couriers, Courier{Name: name, TrackURL: track})
	}
	return out, bad
}

// checkTrackURL is empty when the tracking address is fine: none, or https with {number} once.
func checkTrackURL(s string) string {
	if s == "" {
		return ""
	}
	if len(s) > maxTrackURL {
		return "Keep the address to 300 characters or fewer."
	}
	if strings.Count(s, NumberMarker) != 1 {
		return "Put {number} once where the tracking number goes."
	}
	u, err := url.Parse(strings.Replace(s, NumberMarker, "0", 1))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "Use a full address that starts with https://"
	}
	return ""
}

// Couriers reads the couriers of the current settings, for dispatch.
func Couriers(ctx context.Context, q *dbq.Queries) ([]Courier, error) {
	row, err := q.CurrentDeliverySettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("read couriers: %w", err)
	}
	var out []Courier
	if err := json.Unmarshal(row.Couriers, &out); err != nil {
		return nil, fmt.Errorf("read couriers: %w", err)
	}
	return out, nil
}

// TrackLink is the courier's tracking page for one tracking number, or "" when the courier has no tracking address.
func TrackLink(c Courier, number string) string {
	if c.TrackURL == "" {
		return ""
	}
	return strings.Replace(c.TrackURL, NumberMarker, url.PathEscape(number), 1)
}

// Get reads the current settings and the history.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	row, err := s.q.CurrentDeliverySettings(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("read delivery settings: %w", err)
	}
	out := Settings{Version: int(row.Version), ReadyMinDays: int(row.ReadyMinDays), ReadyMaxDays: int(row.ReadyMaxDays), RoadDays: int(row.RoadDays),
		CourierMin: int(row.CourierMinDays), CourierMax: int(row.CourierMaxDays), CreatedByName: row.CreatedByName, CreatedAt: row.CreatedAt.UTC(), Couriers: []Courier{}, Versions: []Version{}}
	if err := json.Unmarshal(row.Couriers, &out.Couriers); err != nil {
		return Settings{}, fmt.Errorf("read couriers: %w", err)
	}
	vs, err := s.q.ListDeliveryVersions(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("list delivery versions: %w", err)
	}
	for _, v := range vs {
		out.Versions = append(out.Versions, Version{Version: int(v.Version), ReadyMinDays: int(v.ReadyMinDays), ReadyMaxDays: int(v.ReadyMaxDays), RoadDays: int(v.RoadDays),
			CourierMin: int(v.CourierMinDays), CourierMax: int(v.CourierMaxDays), Couriers: int(v.Couriers), CreatedByName: v.CreatedByName, CreatedAt: v.CreatedAt.UTC()})
	}
	return out, nil
}

// Save checks the form and adds a new version. Nothing changes when the form matches the current version.
func (s *Service) Save(ctx context.Context, actor Actor, in Input) (Settings, error) {
	in, bad := in.Clean()
	if len(bad) > 0 {
		return Settings{}, invalid(bad)
	}
	couriers, err := json.Marshal(in.Couriers)
	if err != nil {
		return Settings{}, err
	}
	var version, road, cMin, cMax int
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.LockDeliverySettings(ctx); err != nil {
			return err
		}
		before, err := q.CurrentDeliverySettings(ctx)
		hasBefore := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// A form that did not send the line keeps the saved one (the first version takes the default).
		road, cMin, cMax = DefaultRoadDays, DefaultCourierMin, DefaultCourierMax
		if hasBefore {
			road, cMin, cMax = int(before.RoadDays), int(before.CourierMinDays), int(before.CourierMaxDays)
		}
		if in.RoadDays != nil {
			road = *in.RoadDays
		}
		if in.CourierMinDays != nil {
			cMin = *in.CourierMinDays
		}
		if in.CourierMaxDays != nil {
			cMax = *in.CourierMaxDays
		}
		// Checked again once the saved days fill what was not sent, so sending only one side is checked too.
		if cMax < cMin {
			return invalid(map[string]string{"courier_max_days": "Use the same number as the first one or more."})
		}
		var prev []Courier
		if hasBefore {
			if err := json.Unmarshal(before.Couriers, &prev); err != nil {
				return err
			}
			if int(before.ReadyMinDays) == in.ReadyMinDays && int(before.ReadyMaxDays) == in.ReadyMaxDays && int(before.RoadDays) == road &&
				int(before.CourierMinDays) == cMin && int(before.CourierMaxDays) == cMax && sameCouriers(prev, in.Couriers) {
				version = int(before.Version)
				return nil
			}
		}
		var by *string
		if auth.IsUUID(actor.ID) {
			by = &actor.ID
		}
		row, err := q.InsertDeliverySettings(ctx, dbq.InsertDeliverySettingsParams{
			ReadyMinDays: int32(in.ReadyMinDays), ReadyMaxDays: int32(in.ReadyMaxDays), RoadDays: int32(road), //nolint:gosec // 1 to 30, checked above
			CourierMinDays: int32(cMin), CourierMaxDays: int32(cMax), //nolint:gosec // 1 to 30, checked above
			Couriers: couriers, CreatedBy: by, CreatedByName: actor.Name,
		})
		if err != nil {
			return err
		}
		version = int(row.Version)
		var was map[string]any
		if hasBefore {
			was = map[string]any{"name": "Delivery settings", "version": before.Version, "ready_min_days": before.ReadyMinDays,
				"ready_max_days": before.ReadyMaxDays, "road_days": before.RoadDays, "courier_min_days": before.CourierMinDays, "courier_max_days": before.CourierMaxDays, "couriers": names(prev)}
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionDeliverySaved, Entity: audit.EntityDelivery, EntityID: row.ID, Before: was,
			After: map[string]any{"name": "Delivery settings", "version": row.Version, "ready_min_days": in.ReadyMinDays,
				"ready_max_days": in.ReadyMaxDays, "road_days": road, "courier_min_days": cMin, "courier_max_days": cMax, "couriers": names(in.Couriers)},
		})
	})
	if err != nil {
		return Settings{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Delivery settings saved by %s, version %d", actor.Name, version),
		"ready_min_days", in.ReadyMinDays, "ready_max_days", in.ReadyMaxDays, "road_days", road, "courier_min_days", cMin, "courier_max_days", cMax, "couriers", len(in.Couriers))
	return s.Get(ctx)
}

func sameCouriers(a, b []Courier) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func names(cs []Courier) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}
