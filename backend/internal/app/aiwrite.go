package app

import (
	"context"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/billread"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// aiWriter reads the Groq key from Integrations on each draft (the local .env key only on a development run), and
// the title room from the published site's title pattern.
func aiWriter(db dbq.DBTX, cfg config.Config) aiwrite.Writer {
	return aiwrite.Writer{
		DB:  db,
		Key: groqKey(db, cfg),
		TitleRoom: func(ctx context.Context) int {
			published, _ := dbq.New(db).GetPublishedSite(ctx)
			return site.TitleRoom(published.Payload)
		},
	}
}

// groqKey reads the Groq key from Integrations (the local .env key only on a development run).
func groqKey(db dbq.DBTX, cfg config.Config) func(ctx context.Context) (string, error) {
	groq, _ := integrations.Find(integrations.GroqKey)
	return func(ctx context.Context) (string, error) {
		vals, err := integrations.Values(ctx, db, cfg.VaultMasterKey, groq)
		if err != nil {
			return "", err
		}
		if k := vals["api_key"]; k != "" {
			return k, nil
		}
		return cfg.DevGroqKey, nil
	}
}

// billReader reads bill photos for Scan a bill (9e2) with the same key and the model chosen in Settings, AI bots.
func billReader(db dbq.DBTX, cfg config.Config) billread.Reader {
	return billread.Reader{Key: groqKey(db, cfg), Model: func(ctx context.Context) string {
		return aiwrite.ModelFor(ctx, db, aiwrite.PurposeBillReading)
	}}
}

// productFacts is what the writer may know about a product: its words and facts, never its price.
func productFacts(p *catalog.Product) aiwrite.Facts {
	f := aiwrite.Facts{
		Kind: "product", Name: p.Name, Description: p.Description, Sizes: p.Options.Sizes, Colours: p.Options.Colours,
		SEOTitle: p.SEOTitle, SEODescription: p.SEODescription,
	}
	if p.SubBrand != nil {
		f.SubBrand = p.SubBrand.DisplayName
	}
	if len(p.Details) > 0 {
		f.Details = map[string]string{}
		for _, d := range p.Details {
			f.Details[d.Label] = d.Value
		}
	}
	for _, c := range p.Collections {
		f.Collections = append(f.Collections, c.Name)
	}
	return f
}

// maxPieces is how many piece names a collection draft is given: enough to say what is inside, small enough to keep
// the call quick.
const maxPieces = 30

// collectionFacts is what the writer may know about a collection: its words and the names of its live pieces. A
// piece not on the store yet is never named, so its name cannot reach public text before it is published.
func collectionFacts(c *catalog.Collection) aiwrite.Facts {
	f := aiwrite.Facts{Kind: "collection", Name: c.Name, Description: c.Description, SEOTitle: c.SEOTitle, SEODescription: c.SEODescription}
	for _, p := range c.Products {
		if p.Status == "active" && len(f.Pieces) < maxPieces {
			f.Pieces = append(f.Pieces, p.Name)
		}
	}
	return f
}
