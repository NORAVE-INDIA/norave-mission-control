package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// CardTemplate contains only shared fields. Names always come from the current account.
type CardTemplate struct {
	Title     string `json:"title" validate:"max=200"`
	Subtext   string `json:"subtext" validate:"max=200"`
	Tagline   string `json:"tagline" validate:"max=200"`
	Phone     string `json:"phone" validate:"max=200"`
	Email     string `json:"email" validate:"max=200"`
	Shop      string `json:"shop" validate:"max=200"`
	Instagram string `json:"instagram" validate:"max=200"`
}

func templateOf(c CardInput) CardTemplate {
	return CardTemplate{c.Title, c.Subtext, c.Tagline, c.Phone, c.Email, c.Shop, c.Instagram}
}

func (c CardTemplate) forName(name string) CardInput {
	return CardInput{Name: name, Title: c.Title, Subtext: c.Subtext, Tagline: c.Tagline, Phone: c.Phone, Email: c.Email, Shop: c.Shop, Instagram: c.Instagram}
}

// CardState carries the saved template and the original defaults, both personalised for this account.
type CardState struct {
	Brand    string    `json:"brand"`
	Card     CardInput `json:"card"`
	Defaults CardInput `json:"defaults"`
	Version  int32     `json:"version"`
}

// CardDB supports both normal reads and transactional saves, including in rollback-only database tests.
type CardDB interface {
	dbq.DBTX
	db.TxBeginner
}

type cardService struct {
	db            CardDB
	productionURL string
}

func cardFacts(ctx context.Context, q *dbq.Queries) (site.CardFacts, error) {
	s, err := q.GetPublishedSite(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return site.CardFacts{}, fmt.Errorf("read the brand: %w", err)
	}
	return site.ReadCardFacts(s.Payload), nil
}

func (s *cardService) state(f site.CardFacts, p *auth.Principal, payload []byte, version int32) (CardState, error) {
	base := CardDefaults(f, p.FullName, s.productionURL)
	template := templateOf(base)
	if err := json.Unmarshal(payload, &template); err != nil {
		return CardState{}, fmt.Errorf("read visiting card defaults: %w", err)
	}
	return CardState{Brand: f.Brand, Card: template.forName(p.FullName), Defaults: base, Version: version}, nil
}

func (s *cardService) read(ctx context.Context, p *auth.Principal) (CardState, error) {
	if p == nil || !p.May(auth.PermCatalogView) {
		return CardState{}, cardForbidden()
	}
	q := dbq.New(s.db)
	f, err := cardFacts(ctx, q)
	if err != nil {
		return CardState{}, err
	}
	row, err := q.GetVisitingCardDefaults(ctx)
	if err != nil {
		return CardState{}, fmt.Errorf("read visiting card defaults: %w", err)
	}
	return s.state(f, p, row.Payload, row.Version)
}

func cardForbidden() error {
	return &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Only owners, admins and editors save shared card defaults."}
}

func (s *cardService) save(ctx context.Context, p *auth.Principal, template CardTemplate, version int32) (CardState, error) {
	if p == nil || !p.May(auth.PermContentEdit) || !p.May(auth.PermCatalogView) {
		return CardState{}, cardForbidden()
	}
	clean, err := CleanCard(template.forName("Team member"))
	if err != nil {
		return CardState{}, err
	}
	template = templateOf(clean)
	payload, err := json.Marshal(template)
	if err != nil {
		return CardState{}, err
	}
	var out CardState
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		row, err := q.LockVisitingCardDefaults(ctx)
		if err != nil {
			return fmt.Errorf("lock visiting card defaults: %w", err)
		}
		if row.Version != version {
			return &httpapi.Problem{Status: http.StatusConflict, Code: "CARD_DEFAULTS_CHANGED", Message: "Someone saved newer card defaults. Load the saved defaults before saving again."}
		}
		f, err := cardFacts(ctx, q)
		if err != nil {
			return err
		}
		before, err := s.state(f, p, row.Payload, row.Version)
		if err != nil {
			return err
		}
		if row.Version > 0 && template == templateOf(before.Card) {
			out = before
			return nil
		}
		nextVersion, err := q.SaveVisitingCardDefaults(ctx, payload)
		if err != nil {
			return fmt.Errorf("save visiting card defaults: %w", err)
		}
		if err := audit.Record(ctx, q, audit.Entry{ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionVisitingCardSaved, Entity: audit.EntityVisitingCard,
			Before: templateOf(before.Card), After: template}); err != nil {
			return err
		}
		out, err = s.state(f, p, payload, nextVersion)
		return err
	})
	return out, err
}
