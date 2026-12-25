package googlesearch

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
	_ "time/tzdata" // Google's days are Pacific days; the small server image has no time zones of its own

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const (
	firstDays  = 120 // how far back the first read goes
	settleDays = 3   // Google's numbers are final 2 to 3 days late
	againDays  = 7   // days read again each time, so one that settled late is right

	goodFor  = 20 * time.Hour // after a read that worked
	retryIn  = 2 * time.Hour  // after one that did not
	keyRunes = 500

	dayForm = "2006-01-02"
)

// Saved is the key as it sits in the Vault: when it was last changed, and how to open it.
type Saved struct {
	ChangedAt time.Time
	Open      func(ctx context.Context) (string, error)
}

// Service reads Google's numbers into Mission Control.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
	// TokenURL and BaseURL point at a fake Google in tests.
	TokenURL, BaseURL string
}

// NewService builds the service. A nil now uses time.Now.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now}
}

// due says whether to ask Google now: a day after the last good read, sooner after a failed one, and at once after a
// new key.
func due(now time.Time, lastOK, lastTry *time.Time, keyChanged time.Time) bool {
	if lastTry == nil || keyChanged.After(*lastTry) {
		return true
	}
	return now.Sub(*lastTry) >= retryIn && (lastOK == nil || now.Sub(*lastOK) >= goodFor)
}

// Sync reads the days Google has settled, when a read is due. A problem on Google's side is kept for the screen and
// returned as words, not as an error: it is not Mission Control failing.
func (s *Service) Sync(ctx context.Context, saved Saved) (problem string, err error) {
	state, err := s.q.GoogleSearchSync(ctx)
	if err != nil {
		return "", fmt.Errorf("read the google search state: %w", err)
	}
	now := s.now()
	if !due(now, state.LastOkAt, state.LastTryAt, saved.ChangedAt) {
		return "", nil
	}
	file, err := saved.Open(ctx)
	if err != nil {
		return "", fmt.Errorf("open the google search key: %w", err)
	}
	key, err := ParseKey(file)
	if err == nil {
		err = s.read(ctx, &Client{Key: key, TokenURL: s.TokenURL, BaseURL: s.BaseURL, Now: s.now}, now, state.Through)
	}
	if err == nil {
		return "", nil
	}
	words, ok := Explain(err, key.Email)
	if !ok {
		return "", err
	}
	if r := []rune(words); len(r) > 400 {
		words = string(r[:400])
	}
	if err := s.q.GoogleSearchFailed(ctx, dbq.GoogleSearchFailedParams{At: &now, Problem: words}); err != nil {
		return "", fmt.Errorf("keep the google search problem: %w", err)
	}
	return words, nil
}

// span is the days to read: from the first day not yet settled when last read (or firstDays back) to yesterday, and the
// day Google should have settled by now. Google counts Pacific days.
func span(now time.Time, through string) (from, to, settled string, err error) {
	pacific, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		return "", "", "", fmt.Errorf("load google's time zone: %w", err)
	}
	today := now.In(pacific)
	start := today.AddDate(0, 0, -firstDays)
	if t, perr := time.Parse(dayForm, through); perr == nil {
		start = t.AddDate(0, 0, 1-againDays)
	}
	return start.Format(dayForm), today.AddDate(0, 0, -1).Format(dayForm), today.AddDate(0, 0, -settleDays).Format(dayForm), nil
}

func (s *Service) read(ctx context.Context, c *Client, now time.Time, through string) error {
	from, to, settled, err := span(now, through)
	if err != nil {
		return err
	}
	days, err := c.Query(ctx, from, to, "", "date")
	if err != nil {
		return err
	}
	// A new kind of question: Google saying it does not know it leaves the AI line out, and nothing else fails.
	ai, err := c.Query(ctx, from, to, "generativeAi", "date")
	hasAI := err == nil
	if err != nil && !errors.Is(err, errBadRequest) {
		return err
	}
	searches, err := c.Query(ctx, from, to, "", "date", "query")
	if err != nil {
		return err
	}
	pages, err := c.Query(ctx, from, to, "", "date", "page")
	if err != nil {
		return err
	}
	aiOf := map[string]int32{}
	for _, r := range ai {
		aiOf[r.Keys[0]] = whole(r.Shown)
	}
	last := max(settled, through)
	for _, r := range days {
		last = max(last, r.Keys[0])
	}
	// Days are written the same way (2026-12-24), so comparing them as text compares them as days.
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := errors.Join(q.GoogleSearchClearDays(ctx, from), q.GoogleSearchClearRows(ctx, from)); err != nil {
			return fmt.Errorf("clear the days read again: %w", err)
		}
		for _, r := range days {
			var shownInAI *int32
			if hasAI {
				n := aiOf[r.Keys[0]]
				shownInAI = &n
			}
			if err := q.GoogleSearchAddDay(ctx, dbq.GoogleSearchAddDayParams{Day: r.Keys[0], Clicks: whole(r.Clicks), Shown: whole(r.Shown), Place: r.Place, AiShown: shownInAI}); err != nil {
				return fmt.Errorf("keep a google day: %w", err)
			}
		}
		if err := q.GoogleSearchAddRows(ctx, rowsOf("search", searches, strings.TrimSpace)); err != nil {
			return fmt.Errorf("keep google searches: %w", err)
		}
		if err := q.GoogleSearchAddRows(ctx, rowsOf("page", pages, pageKey)); err != nil {
			return fmt.Errorf("keep google pages: %w", err)
		}
		return q.GoogleSearchWorked(ctx, dbq.GoogleSearchWorkedParams{Through: last, At: &now})
	})
}

func whole(f float64) int32 { return int32(min(max(math.Round(f), 0), math.MaxInt32)) }

// pageKey is a page of the store as its path, so the address with and without www is one page. Anything else on the
// domain keeps its address.
func pageKey(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return address
	}
	path := "/" + strings.Trim(u.Path, "/")
	if u.Host == "norave.in" || u.Host == "www.norave.in" {
		return path
	}
	return u.Host + path
}

// rowsOf folds rows that end up with one name (www and not, or cut at the same letter) into one, the place averaged by
// how often each was shown.
func rowsOf(kind string, rows []Row, name func(string) string) dbq.GoogleSearchAddRowsParams {
	type id struct{ day, key string }
	at := map[id]int{}
	out := dbq.GoogleSearchAddRowsParams{Kind: kind, Days: []string{}, Keys: []string{}, Clicks: []int32{}, Shown: []int32{}, Places: []float64{}}
	for _, r := range rows {
		key := strings.ReplaceAll(strings.ToValidUTF8(name(r.Keys[1]), ""), "\x00", "")
		if k := []rune(key); len(k) > keyRunes {
			key = string(k[:keyRunes])
		}
		if key == "" {
			continue
		}
		i, seen := at[id{r.Keys[0], key}]
		if !seen {
			at[id{r.Keys[0], key}] = len(out.Keys)
			out.Days, out.Keys = append(out.Days, r.Keys[0]), append(out.Keys, key)
			out.Clicks, out.Shown, out.Places = append(out.Clicks, whole(r.Clicks)), append(out.Shown, whole(r.Shown)), append(out.Places, r.Place)
			continue
		}
		was, more := float64(out.Shown[i]), float64(whole(r.Shown))
		if was+more > 0 {
			out.Places[i] = (out.Places[i]*was + r.Place*more) / (was + more)
		}
		out.Clicks[i] += whole(r.Clicks)
		out.Shown[i] += whole(r.Shown)
	}
	return out
}
