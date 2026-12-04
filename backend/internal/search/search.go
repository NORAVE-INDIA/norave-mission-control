// Package search answers the search bar (Phase 1): one query, short lists of every kind of record the person may see,
// close spellings included. Pages and parts of pages are found by the screen itself from the menu; this package finds
// records. A new kind of record is one more Source in sources.go; the screen shows any kind without changes.
package search

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Hit is one record found: what it is called, a short line under it, where it opens, and the parts of it that matched
// (the sizes of a product found by SKU or barcode).
type Hit struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Href     string `json:"href"`
	Children []Hit  `json:"children"`
}

// Group is one kind's list, in the order the sources are registered.
type Group struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Hits  []Hit  `json:"hits"`
}

// Ask is what a source needs: the text as typed, the same text safe inside LIKE, the digits for a phone, and the role.
type Ask struct {
	Q       string
	Pattern string
	Digits  string
	Role    string
	Limit   int32
}

// Source is one kind of record the search bar finds. Its permission is checked before Find runs, so a person never
// receives a kind their role may not open.
type Source struct {
	Kind       string
	Label      string
	Permission auth.Permission
	Find       func(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error)
}

// MinLetters is the shortest text searched; one letter matches too much to help.
const MinLetters = 2

// maxLetters keeps a pasted paragraph from becoming a slow query.
const maxLetters = 80

// perKind is how many records each kind shows; the full list is one tap away on that kind's own page.
const perKind = 5

var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Service runs the search bar: every registered kind, checked against the person's role.
type Service struct {
	q       *dbq.Queries
	sources []Source
}

// NewService answers searches from the database with every kind in Sources.
func NewService(db dbq.DBTX) *Service {
	return &Service{q: dbq.New(db), sources: Sources()}
}

// Answer is what the search bar shows. Incomplete is true when a list the person may see could not be read in time,
// so the screen never says "nothing matches" for a record that only failed to load.
type Answer struct {
	Groups     []Group `json:"groups"`
	Incomplete bool    `json:"incomplete"`
}

// Find runs every source the role may use at the same time and answers the kinds that found something. A kind that
// fails is logged and left out, and the answer says so.
func (s *Service) Find(ctx context.Context, role, text string) Answer {
	return s.FindAs(ctx, role, false, text)
}

// FindAs is Find for a person who may be a partner (Phase 9): being a partner opens expenses whatever their role.
func (s *Service) FindAs(ctx context.Context, role string, partner bool, text string) Answer {
	a, ok := clean(text)
	if !ok {
		return Answer{Groups: []Group{}}
	}
	a.Role = role
	found := make([][]Hit, len(s.sources))
	failed := make([]bool, len(s.sources))
	var wg sync.WaitGroup
	for i, src := range s.sources {
		if !auth.Allowed(role, partner, src.Permission) {
			continue
		}
		wg.Add(1)
		go func(i int, src Source) {
			defer wg.Done()
			// A bug in one kind's list must never take the whole API down: this runs outside the request's recover.
			defer func() {
				if r := recover(); r != nil {
					failed[i] = true
					slog.ErrorContext(ctx, "A search list crashed", "kind", src.Kind, "panic", r)
				}
			}()
			hits, err := src.Find(ctx, s.q, a)
			if err != nil {
				failed[i] = true
				slog.WarnContext(ctx, "A search list could not be read", "kind", src.Kind, "err", err)
				return
			}
			found[i] = hits
		}(i, src)
	}
	wg.Wait()
	out := Answer{Groups: []Group{}}
	for i, src := range s.sources {
		out.Incomplete = out.Incomplete || failed[i]
		if len(found[i]) > 0 {
			out.Groups = append(out.Groups, Group{Kind: src.Kind, Label: src.Label, Hits: found[i]})
		}
	}
	return out
}

// clean trims the text, refuses one letter, cuts a pasted paragraph and keeps the digits for phone numbers.
func clean(text string) (Ask, bool) {
	q := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(q) < MinLetters {
		return Ask{}, false
	}
	if utf8.RuneCountInString(q) > maxLetters {
		q = string([]rune(q)[:maxLetters])
	}
	var digits strings.Builder
	for _, r := range q {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	d := digits.String()
	// A phone is searched by its digits only when the text is mostly a number, so "Hat 2" never matches every phone.
	if len(d) < 4 || len(d)*2 < len(q) {
		d = ""
	}
	return Ask{Q: q, Pattern: likeEscape.Replace(q), Digits: d, Limit: perKind}, true
}
