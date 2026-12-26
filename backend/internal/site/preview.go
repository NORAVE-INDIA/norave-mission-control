package site

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// previewMintsPerMin is how many links one person can make in a minute.
const previewMintsPerMin = 10

// WithPreview sets what makes preview links: the keys that sign calls to the store (the first one signs), the
// store's public address and Mission Control's own (for the back link).
func (s *Service) WithPreview(keys []outbox.Key, storePublicURL, mcPublicURL string) *Service {
	s.previewKeys = keys
	s.storeBase = strings.TrimRight(storePublicURL, "/")
	s.mcBase = strings.TrimRight(mcPublicURL, "/")
	return s
}

// PreviewLink is what the editor opens in a new tab.
type PreviewLink struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

func nothingToPreview() *httpapi.Problem {
	return problem(http.StatusConflict, "NOTHING_TO_PREVIEW", "There is no draft to preview. Make a change first.")
}

func (s *Service) draftVersion(ctx context.Context) (int, int, bool, error) {
	if s.draftRef != nil {
		return s.draftRef(ctx)
	}
	d, ok, err := s.draft(ctx)
	if err != nil || !ok {
		return 0, 0, false, err
	}
	return int(d.row.Version), int(d.row.Revision), true, nil
}

// PreviewLink makes a link that shows the current draft on the store for a few minutes. Opening a link is not
// logged; making one is, once per person per draft revision. With orPublished and no draft it shows the published site
// (version 0, revision 0 in the link), so a season's look can be seen when nothing waits to be published.
func (s *Service) PreviewLink(ctx context.Context, actor Actor, orPublished bool) (*PreviewLink, error) {
	if len(s.previewKeys) == 0 || s.storeBase == "" {
		return nil, problem(http.StatusServiceUnavailable, "PREVIEW_NOT_SET_UP", "Previewing is not set up yet.")
	}
	version, revision, ok, err := s.draftVersion(ctx)
	if err != nil {
		return nil, err
	}
	claims := PreviewClaims{Version: version, Revision: revision, Back: s.mcBase + "/site"}
	if !ok {
		if !orPublished {
			return nil, nothingToPreview()
		}
		d, live, err := s.published(ctx)
		if err != nil {
			return nil, err
		}
		if !live {
			return nil, nothingToPreview()
		}
		version, revision = int(d.row.Version), int(d.row.Revision)
	}
	now := s.now()
	token, err := SignPreview(s.previewKeys[0], claims, now)
	if err != nil {
		return nil, fmt.Errorf("sign preview link: %w", err)
	}
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		// One at a time, so two quick clicks from the same person cannot both see "not logged yet".
		if err := q.LockSiteTable(ctx); err != nil {
			return err
		}
		seen, err := q.PreviewLinkAudited(ctx, dbq.PreviewLinkAuditedParams{ActorID: actor.ID, Version: int32(version), Revision: int32(revision)}) //nolint:gosec // both were read from the database as small numbers
		if err != nil || seen {
			return err
		}
		return record(ctx, q, actor, audit.ActionSitePreviewLinkCreated, "home", nil, map[string]any{"version": version, "revision": revision})
	})
	if err != nil {
		return nil, fmt.Errorf("log preview link: %w", err)
	}
	return &PreviewLink{URL: s.storeBase + "/preview?t=" + token, ExpiresAt: now.Add(PreviewTTL)}, nil
}

// limitPreviewMints allows previewMintsPerMin links a minute per signed in person, then answers 429.
func limitPreviewMints() func(http.Handler) http.Handler {
	return httprate.LimitBy(previewMintsPerMin, time.Minute,
		func(r *http.Request) (string, error) {
			if p, ok := auth.FromContext(r.Context()); ok {
				return p.StaffID, nil
			}
			return "", nil
		},
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", strconv.Itoa(60))
			httpapi.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many preview links. Please wait a moment and try again.", nil)
		}),
	)
}

func (h *handler) previewLink(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	l, err := h.s.PreviewLink(ctx, actorOf(r), r.URL.Query().Get("published") == "1")
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, l)
}
