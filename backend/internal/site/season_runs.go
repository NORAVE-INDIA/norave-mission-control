package site

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// When each look was on the store (W6), read back from the published versions: what is already kept, exact, and true
// for the days before anyone asked.

// SeasonRun is one stretch of a look on the store, up to but not including To.
type SeasonRun struct {
	Look     string
	From, To time.Time
}

type seasonVersion struct {
	at     time.Time
	season Season
}

// SeasonRuns is every stretch of a look between since and until, oldest first.
func SeasonRuns(ctx context.Context, q *dbq.Queries, since, until time.Time) ([]SeasonRun, error) {
	rows, err := q.SeasonVersions(ctx, since)
	if err != nil {
		return nil, fmt.Errorf("read the season's versions: %w", err)
	}
	versions := make([]seasonVersion, 0, len(rows))
	for _, r := range rows {
		versions = append(versions, seasonVersion{r.At, seasonOf(map[string]any{"season": json.RawMessage(r.Season)})})
	}
	return seasonRuns(versions, until), nil
}

func seasonRuns(versions []seasonVersion, until time.Time) []SeasonRun {
	runs := []SeasonRun{}
	for i, v := range versions {
		end := until
		if i+1 < len(versions) {
			end = versions[i+1].at
		}
		switch v.season.Look {
		case seasonChristmas, seasonNewYear:
			runs = appendRun(runs, v.season.Look, v.at, end)
		case seasonByDates:
			for _, d := range []struct {
				look  string
				dates SeasonDates
			}{{seasonChristmas, v.season.Christmas}, {seasonNewYear, v.season.NewYear}} {
				// The minute it ends is part of it.
				if s := seasonSpan(d.dates); s != nil {
					runs = appendRun(runs, d.look, later(v.at, s.from), earlier(end, s.to.Add(time.Minute)))
				}
			}
		}
	}
	return runs
}

func appendRun(runs []SeasonRun, look string, from, to time.Time) []SeasonRun {
	if !from.Before(to) {
		return runs
	}
	return append(runs, SeasonRun{look, from, to})
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// SeasonOverdue says a look put on by hand is still on the store past its time, since when, and its name: Christmas from
// 1 January, New Year from 11 January, until November, when hanging one is early and not late. By its dates a look
// leaves by itself.
func SeasonOverdue(ctx context.Context, q *dbq.Queries, now time.Time) (look string, since time.Time, over bool, err error) {
	d, ok, err := loadDoc(q.GetPublishedSite(ctx))
	if err != nil || !ok {
		return "", time.Time{}, false, err
	}
	look = seasonOf(d.payload).Look
	since, over = seasonOverdue(look, now)
	return seasonNames[look], since, over, nil
}

func seasonOverdue(look string, now time.Time) (time.Time, bool) {
	day, ends := map[string]int{seasonChristmas: 1, seasonNewYear: 11}[look]
	now = now.In(ist)
	since := time.Date(now.Year(), time.January, day, 0, 0, 0, 0, ist)
	if !ends || now.Month() >= time.November || now.Before(since) {
		return time.Time{}, false
	}
	return since, true
}
