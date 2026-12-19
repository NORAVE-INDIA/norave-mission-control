// Package news is Blinking Dot (S10a1-4): what is new in Mission Control for each team member. News is read from the
// facts already stored (orders, requests to cancel, tickets), filtered by the person's role, minus what that person
// has seen. Seen is kept per person, so one partner opening something never clears it for the others.
package news

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Window is how far back news reaches; a new member's news starts the day they joined.
const Window = 30 * 24 * time.Hour

// MaxKeys is how many items one "seen" call may mark.
const MaxKeys = 200

// Item is one piece of news: where its dot sits (tab, the row in that tab's list, the part inside the row's sheet)
// and a short line for the menu and screen readers.
type Item struct {
	Kind string    `json:"kind"`
	Key  string    `json:"key"`
	Tab  string    `json:"tab"`
	Row  string    `json:"row"`
	Part string    `json:"part"`
	Line string    `json:"line"`
	Loud bool      `json:"loud"` // waits on us, often with a clock
	At   time.Time `json:"at"`
}

// Feed is one person's news, newest first, and when they last looked at each tab's list.
type Feed struct {
	Items  []Item               `json:"items"`
	Looked map[string]time.Time `json:"looked"`
}

// kind is one kind of news: the permission its screen needs, its tab, part and loudness, and how to read it.
type kind struct {
	name string
	perm auth.Permission
	tab  string
	part string
	loud bool
	read func(ctx context.Context, q *dbq.Queries, a ask) ([]Item, error)
}

// ask is what every news query takes.
type ask struct {
	staffID  string
	since    time.Time
	withTest bool
	now      time.Time
	// allExpenses is a money role (owners, admins, finance): every expense is theirs to watch, not only a partner's share.
	allExpenses bool
	// scheduled is true where a scheduler starts the worker's tick (staging and production), for scheduler_stopped.
	scheduled bool
	// backups is true where the database backup runs (production), for a backup gone missing (14d).
	backups bool
}

// Service reads and marks news.
type Service struct {
	q         *dbq.Queries
	withTest  bool
	now       func() time.Time
	scheduled bool
	backups   bool
}

// WithScheduler says a scheduler starts the worker's tick here (staging and production), so a stopped one is news.
func (s *Service) WithScheduler(on bool) *Service { s.scheduled = on; return s }

// WithBackups says the database backup runs against this database (production), for a backup gone missing (14d).
func (s *Service) WithBackups(on bool) *Service { s.backups = on; return s }

// NewService answers news from the database. withTest counts test orders, everywhere but production, so the dots
// can be checked before a real order exists.
func NewService(d auth.DB, withTest bool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{q: dbq.New(d), withTest: withTest, now: now}
}

// Person is who asks: their staff id and current role.
type Person struct {
	StaffID string
	Role    string
	// Partner adds the expenses permissions whatever the role (Phase 9), as the menu and search read them.
	Partner bool
}

// feedReaders is how many kinds the feed reads at once.
const feedReaders = 3

// Feed answers the person's unseen news for every kind their role may open, newest first.
func (s *Service) Feed(ctx context.Context, p Person) (Feed, error) {
	since, err := s.since(ctx, p.StaffID)
	if err != nil {
		return Feed{}, err
	}
	out := Feed{Items: []Item{}, Looked: map[string]time.Time{}}
	a := ask{staffID: p.StaffID, since: since, withTest: s.withTest, now: s.now(), allExpenses: auth.Can(p.Role, auth.PermExpensesManage), scheduled: s.scheduled, backups: s.backups}
	// The kinds are read a few at a time: one after another they took up to ten seconds where the database is far
	// away (a laptop against the cloud database). Three leaves most of the pool (ten) to other requests while two or
	// three members' feeds refresh together.
	found := make([][]Item, len(kinds))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(feedReaders)
	for i, k := range kinds {
		if !auth.Allowed(p.Role, p.Partner, k.perm) {
			continue
		}
		g.Go(func() error {
			items, err := k.read(gctx, s.q, a)
			if err != nil {
				return fmt.Errorf("read %s news: %w", k.name, err)
			}
			for j := range items {
				items[j].Kind, items[j].Tab, items[j].Loud = k.name, k.tab, k.loud
				if items[j].Part == "" { // a kind may place one item elsewhere: a return's failed pickup sits on its return
					items[j].Part = k.part
				}
			}
			found[i] = items
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return Feed{}, err
	}
	for _, items := range found {
		out.Items = append(out.Items, items...)
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].At.After(out.Items[j].At) })
	looked, err := s.q.NewsLooked(ctx, p.StaffID)
	if err != nil {
		return Feed{}, fmt.Errorf("read looked: %w", err)
	}
	for _, l := range looked {
		out.Looked[l.Tab] = l.LookedAt
	}
	return out, nil
}

// since is the start of the person's news: the later of Window ago and the day they joined.
func (s *Service) since(ctx context.Context, staffID string) (time.Time, error) {
	joined, err := s.q.StaffJoinedAt(ctx, staffID)
	if err != nil {
		return time.Time{}, fmt.Errorf("read when the person joined: %w", err)
	}
	from := s.now().Add(-Window)
	if joined.After(from) {
		from = joined
	}
	return from, nil
}

var keyRe = regexp.MustCompile(`^[0-9a-zA-Z-]{1,64}$`)

// Seen marks items of one kind seen by this person only. The kind must be one their role may open.
func (s *Service) Seen(ctx context.Context, p Person, kindName string, keys []string) error {
	k, err := kindFor(kindName, p.Role, p.Partner)
	if err != nil {
		return err
	}
	if len(keys) == 0 || len(keys) > MaxKeys {
		return field("keys", fmt.Sprintf("Send between 1 and %d items.", MaxKeys))
	}
	for _, key := range keys {
		if !keyRe.MatchString(key) {
			return field("keys", "One of the items is not one Mission Control knows.")
		}
	}
	if err := s.q.MarkNewsSeen(ctx, dbq.MarkNewsSeenParams{StaffID: p.StaffID, Kind: k.name, ItemKeys: keys}); err != nil {
		return fmt.Errorf("mark news seen: %w", err)
	}
	return nil
}

// Looked notes that the person looked at a tab's list, so its dots stop blinking and stay until opened.
func (s *Service) Looked(ctx context.Context, p Person, tab string) error {
	if !tabFor(tab, p.Role, p.Partner) {
		return field("tab", "That list has no news for your role.")
	}
	if err := s.q.MarkNewsLooked(ctx, dbq.MarkNewsLookedParams{StaffID: p.StaffID, Tab: tab}); err != nil {
		return fmt.Errorf("mark news looked: %w", err)
	}
	return nil
}

// SeenAll marks everything new on one tab seen by this person (Mark all seen). Answers how many.
func (s *Service) SeenAll(ctx context.Context, p Person, tab string) (int, error) {
	if !tabFor(tab, p.Role, p.Partner) {
		return 0, field("tab", "That list has no news for your role.")
	}
	// Each kind answers its newest 100, so after days away the next 100 surface once these are seen: go round until
	// the tab is empty, at most seenAllRounds times.
	n := 0
	for range seenAllRounds {
		f, err := s.Feed(ctx, p)
		if err != nil {
			return n, err
		}
		byKind := map[string][]string{}
		for _, it := range f.Items {
			if it.Tab == tab {
				byKind[it.Kind] = append(byKind[it.Kind], it.Key)
			}
		}
		if len(byKind) == 0 {
			return n, nil
		}
		for name, keys := range byKind {
			for start := 0; start < len(keys); start += MaxKeys {
				end := min(start+MaxKeys, len(keys))
				if err := s.Seen(ctx, p, name, keys[start:end]); err != nil {
					return n, err
				}
				n += end - start
			}
		}
	}
	return n, nil
}

// seenAllRounds bounds Mark all seen: 20 rounds of 100 per kind covers a month of a busy store.
const seenAllRounds = 20

// Forget clears this person's own seen and looked marks, so every dot comes back (development only, to try Blinking
// Dot again; the route is not registered anywhere else).
func (s *Service) Forget(ctx context.Context, p Person) error {
	if err := s.q.ForgetMySeenNews(ctx, p.StaffID); err != nil {
		return fmt.Errorf("forget seen news: %w", err)
	}
	if err := s.q.ForgetMyLookedNews(ctx, p.StaffID); err != nil {
		return fmt.Errorf("forget looked news: %w", err)
	}
	return nil
}

// Purge removes seen rows older than twice the window (the daily clean up).
func (s *Service) Purge(ctx context.Context) (int64, error) {
	return s.q.PurgeNewsSeen(ctx)
}

func kindFor(name, role string, partner bool) (kind, error) {
	for _, k := range kinds {
		if k.name == name {
			if !auth.Allowed(role, partner, k.perm) {
				return kind{}, &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Your role cannot open this."}
			}
			return k, nil
		}
	}
	return kind{}, field("kind", "That kind of news is not one Mission Control knows.")
}

func tabFor(tab, role string, partner bool) bool {
	for _, k := range kinds {
		if k.tab == tab && auth.Allowed(role, partner, k.perm) {
			return true
		}
	}
	return false
}

func field(name, msg string) error {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the request.", Fields: map[string]string{name: msg}}
}
