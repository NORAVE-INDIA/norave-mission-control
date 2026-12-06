package catalog

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Share links (Phase 17, step 17a): the lookbook or a collection shared as a private link with an end date and an
// email gate, switched off at once, never deleted. The store reads only each key's hash (catalog_public.share_links_v1).
// Plan: norave-workspace/08-strategy/tech/PHASE-17-SHARE-TOOLS-PLAN.md.

// ShareLink is a link as Mission Control shows it. Key makes the address on the store: /s/<key>.
type ShareLink struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Kind           string     `json:"kind"` // lookbook or collection
	CollectionID   *string    `json:"collection_id"`
	CollectionName string     `json:"collection_name"`
	Key            string     `json:"key"`
	Gate           bool       `json:"gate"`
	EndsAt         *time.Time `json:"ends_at"`
	Active         bool       `json:"active"`
	// Live is what a visitor finds: switched on and not ended.
	Live          bool      `json:"live"`
	Version       int       `json:"version"`
	UpdatedByName string    `json:"updated_by_name"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ShareInput makes or saves a link. Kind and CollectionID are read only when it is made.
type ShareInput struct {
	Name         string     `json:"name" validate:"max=200"`
	Kind         string     `json:"kind" validate:"max=20"`
	CollectionID string     `json:"collection_id" validate:"max=40"`
	Gate         bool       `json:"gate"`
	EndsAt       *time.Time `json:"ends_at"`
	Version      int        `json:"version"`
}

func canShare(actor Actor) error {
	if !auth.Can(actor.Role, auth.PermCatalogManage) {
		return problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and editors share links.")
	}
	return nil
}

// newShareKey is 24 random bytes as 32 address safe letters, and its hash, the only part the store sees.
func newShareKey() (string, []byte, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("make a share key: %w", err)
	}
	key := base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(key))
	return key, h[:], nil
}

func shareView(r dbq.GetShareLinkRow, now time.Time) ShareLink {
	return ShareLink{ID: r.ID, Name: r.Name, Kind: r.Kind, CollectionID: r.CollectionID, CollectionName: r.CollectionName, Key: r.Key,
		Gate: r.Gate, EndsAt: utcPtr(r.EndsAt), Active: r.Active, Live: r.Active && (r.EndsAt == nil || r.EndsAt.After(now)),
		Version: int(r.Version), UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt.UTC()}
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// shareAudit is what the audit log keeps of a link: never its key.
func shareAudit(l ShareLink) map[string]any {
	return map[string]any{"name": l.Name, "kind": l.Kind, "collection": l.CollectionName, "gate": l.Gate, "ends_at": l.EndsAt, "active": l.Active}
}

// cleanShare checks a link's words and dates; making checks what it shares too.
func (s *Service) cleanShare(ctx context.Context, q *dbq.Queries, in ShareInput, making bool, oldEnds *time.Time) (ShareInput, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	fields := map[string]string{}
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 80 {
		fields["name"] = "Give the link a name, up to 80 letters, so the team knows who it is for."
	}
	// An end date already passed is refused, unless it is the one the link already had.
	if in.EndsAt != nil && !in.EndsAt.After(s.now()) && (oldEnds == nil || !in.EndsAt.Equal(*oldEnds)) {
		fields["ends_at"] = "Choose an end that is still to come, or no end."
	}
	if making {
		switch in.Kind {
		case "lookbook":
			in.CollectionID = ""
		case "collection":
			if !auth.IsUUID(in.CollectionID) {
				fields["collection_id"] = "Choose the collection to share."
			} else if found, err := q.ShareCollectionExists(ctx, in.CollectionID); err != nil {
				return in, err
			} else if !found {
				fields["collection_id"] = "Only a collection live on the store can be shared."
			}
		default:
			fields["kind"] = "Choose the lookbook or a collection."
		}
	}
	if len(fields) > 0 {
		return in, fieldsProblem(fields)
	}
	return in, nil
}

// ListShareLinks answers every link, those on first, newest first.
func (s *Service) ListShareLinks(ctx context.Context) ([]ShareLink, error) {
	rows, err := s.q.ListShareLinks(ctx)
	if err != nil {
		return nil, fmt.Errorf("list share links: %w", err)
	}
	now := s.now()
	out := make([]ShareLink, 0, len(rows))
	for _, r := range rows {
		out = append(out, shareView(dbq.GetShareLinkRow(r), now))
	}
	return out, nil
}

func (s *Service) shareByID(ctx context.Context, q *dbq.Queries, id string) (ShareLink, error) {
	r, err := q.GetShareLink(ctx, id)
	if noRows(err) {
		return ShareLink{}, notFound("link")
	}
	if err != nil {
		return ShareLink{}, err
	}
	return shareView(r, s.now()), nil
}

// SaveShareLink makes a link (id "") or saves its name, gate and end over the version the person saw.
func (s *Service) SaveShareLink(ctx context.Context, actor Actor, id string, in ShareInput) (ShareLink, error) {
	if err := canShare(actor); err != nil {
		return ShareLink{}, err
	}
	if id != "" && !auth.IsUUID(id) {
		return ShareLink{}, notFound("link")
	}
	var out ShareLink
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if id == "" {
			in, err := s.cleanShare(ctx, q, in, true, nil)
			if err != nil {
				return err
			}
			key, hash, err := newShareKey()
			if err != nil {
				return err
			}
			var coll *string
			if in.CollectionID != "" {
				coll = &in.CollectionID
			}
			newID, err := q.CreateShareLink(ctx, dbq.CreateShareLinkParams{Name: in.Name, Kind: in.Kind, CollectionID: coll, Key: key, KeyHash: hash,
				Gate: in.Gate, EndsAt: in.EndsAt, ByName: actor.Name})
			if err != nil {
				return fmt.Errorf("make share link: %w", err)
			}
			if out, err = s.shareByID(ctx, q, newID); err != nil {
				return err
			}
			return record(ctx, q, actor, audit.ActionShareLinkCreated, audit.EntityShareLink, newID, nil, shareAudit(out))
		}
		old, err := q.LockShareLink(ctx, id)
		if noRows(err) {
			return notFound("link")
		}
		if err != nil {
			return err
		}
		if in, err = s.cleanShare(ctx, q, in, false, old.EndsAt); err != nil {
			return err
		}
		before, err := s.shareByID(ctx, q, id)
		if err != nil {
			return err
		}
		n, err := q.UpdateShareLink(ctx, dbq.UpdateShareLinkParams{ID: id, Name: in.Name, Gate: in.Gate, EndsAt: in.EndsAt, ByName: actor.Name,
			Version: int32(min(max(in.Version, 0), 1<<30))}) //nolint:gosec // bounded just here
		if err != nil {
			return fmt.Errorf("save share link: %w", err)
		}
		if n == 0 {
			return problem(http.StatusConflict, "STALE_VERSION", "Someone else changed this link. Open it again to see the newest.")
		}
		if out, err = s.shareByID(ctx, q, id); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionShareLinkSaved, audit.EntityShareLink, id, shareAudit(before), shareAudit(out))
	})
	return out, err
}

// SetShareLinkActive switches a link on or off at once; a second tap writes no second audit row.
func (s *Service) SetShareLinkActive(ctx context.Context, actor Actor, id string, active bool) (ShareLink, error) {
	if err := canShare(actor); err != nil {
		return ShareLink{}, err
	}
	if !auth.IsUUID(id) {
		return ShareLink{}, notFound("link")
	}
	var out ShareLink
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		old, err := q.LockShareLink(ctx, id)
		if noRows(err) {
			return notFound("link")
		}
		if err != nil {
			return err
		}
		if old.Active != active {
			if err := q.SetShareLinkActive(ctx, dbq.SetShareLinkActiveParams{ID: id, Active: active, ByName: actor.Name}); err != nil {
				return fmt.Errorf("switch share link: %w", err)
			}
		}
		if out, err = s.shareByID(ctx, q, id); err != nil {
			return err
		}
		if old.Active == active {
			return nil
		}
		return record(ctx, q, actor, audit.ActionShareLinkSwitched, audit.EntityShareLink, id,
			map[string]any{"name": old.Name, "active": old.Active}, map[string]any{"name": out.Name, "active": out.Active})
	})
	return out, err
}

// ShareOpening is one visit to a link (Phase 17, step 17c), read from the store: the checked email ("" without a
// gate), when it opened, when it was last in view, seconds on the page and the looks seen.
type ShareOpening struct {
	ID         string    `json:"id"`
	Email      string    `json:"email"`
	OpenedAt   time.Time `json:"opened_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	Seconds    int       `json:"seconds"`
	Looks      []string  `json:"looks"`
}

// ShareLinkOpenings answers who opened a link, newest first. The emails are people's, so only those who make links
// read them.
func (s *Service) ShareLinkOpenings(ctx context.Context, actor Actor, id string) ([]ShareOpening, error) {
	if !auth.Can(actor.Role, auth.PermCatalogManage) {
		return nil, problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and editors see who opened a link.")
	}
	if _, err := s.shareByID(ctx, s.q, id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListShareOpenings(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list share openings: %w", err)
	}
	out := make([]ShareOpening, 0, len(rows))
	for _, r := range rows {
		out = append(out, ShareOpening{ID: r.ID, Email: r.Email, OpenedAt: r.OpenedAt.UTC(), LastSeenAt: r.LastSeenAt.UTC(), Seconds: int(r.Seconds), Looks: r.Looks})
	}
	return out, nil
}
