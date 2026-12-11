package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

func TestCardStateKeepsNamesPersonal(t *testing.T) {
	s := &cardService{productionURL: "https://www.norave.in"}
	payload := []byte(`{"title":"Partner","email":"hello@norave.in","shop":"shop.example.com"}`)
	for _, name := range []string{"Harman", "Akash"} {
		state, err := s.state(site.CardFacts{Brand: "NORAVÉ"}, &auth.Principal{FullName: name}, payload, 3)
		if err != nil || state.Card.Name != name || state.Card.Shop != "shop.example.com" || state.Defaults.Shop != "norave.in" || state.Defaults.Name != name || state.Version != 3 {
			t.Fatalf("personalised defaults: %+v, %v", state, err)
		}
	}
}

func TestSharedCardDefaultsPermissions(t *testing.T) {
	s := &cardService{}
	for _, role := range []string{auth.RoleViewer, auth.RoleOperations, auth.RoleFinance} {
		_, err := s.save(context.Background(), &auth.Principal{Role: role}, CardTemplate{}, 0)
		var problem *httpapi.Problem
		if !errors.As(err, &problem) || problem.Status != 403 {
			t.Errorf("%s save: %v", role, err)
		}
	}
}

// Every database mutation, including the audit rows, stays inside an outer transaction that is rolled back.
func TestSharedCardDefaultsDatabase(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 for the development database")
	}
	if err := config.LoadDotEnv("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil || !cfg.IsDev() || os.Getenv("APP_ENV") != config.EnvDevelopment {
		t.Fatal("card database tests require development")
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-card-test")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	s := &cardService{db: tx, productionURL: "https://norave.in"}
	var actor string
	if err := tx.QueryRow(ctx, "SELECT uuidv7()::text").Scan(&actor); err != nil {
		t.Fatal(err)
	}
	p := &auth.Principal{StaffID: actor, FullName: "test-Card editor", Role: auth.RoleEditor}
	original, err := s.read(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	template := templateOf(original.Card)
	template.Title = "test-Partner"
	template.Shop = "test.example.com"
	saved, err := s.save(ctx, p, template, original.Version)
	if err != nil || saved.Version != original.Version+1 {
		t.Fatalf("save: %+v, %v", saved, err)
	}
	var before, after []byte
	if err := tx.QueryRow(ctx, "SELECT before, after FROM admin.audit_log WHERE actor_id = $1::uuid AND action = $2", actor, audit.ActionVisitingCardSaved).Scan(&before, &after); err != nil {
		t.Fatal(err)
	}
	var recorded map[string]any
	if err := json.Unmarshal(after, &recorded); err != nil {
		t.Fatal(err)
	}
	if _, ok := recorded["name"]; ok || recorded["title"] != template.Title || recorded["shop"] != template.Shop {
		t.Fatalf("shared audit: %s", after)
	}
	var old CardTemplate
	if err := json.Unmarshal(before, &old); err != nil || old != templateOf(original.Card) {
		t.Fatalf("before: %s, %v", before, err)
	}

	// Another user sees the shared fields with their own name, never the editor's name.
	viewer := &auth.Principal{Role: auth.RoleViewer, FullName: "test-Viewer"}
	reloaded, err := s.read(ctx, viewer)
	if err != nil || reloaded.Card.Name != viewer.FullName || reloaded.Card.Title != template.Title {
		t.Fatalf("shared read: %+v, %v", reloaded, err)
	}
	if _, err := s.save(ctx, p, template, original.Version); err == nil {
		t.Fatal("an old tab overwrote the newer version")
	}

	// Identical retries do not add history or another version.
	again, err := s.save(ctx, p, template, saved.Version)
	if err != nil || again.Version != saved.Version {
		t.Fatalf("same values: %+v, %v", again, err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM admin.audit_log WHERE actor_id = $1::uuid AND action = $2", actor, audit.ActionVisitingCardSaved).Scan(&count); err != nil || count != 1 {
		t.Fatalf("audit count %d: %v", count, err)
	}

	// If recording the actor fails, the changed template must roll back with it.
	badActor := *p
	badActor.StaffID = "not-a-uuid"
	template.Title = "test-Must roll back"
	if _, err := s.save(ctx, &badActor, template, saved.Version); err == nil {
		t.Fatal("bad audit actor accepted")
	}
	unchanged, err := s.read(ctx, p)
	if err != nil || unchanged.Card.Title != saved.Card.Title || unchanged.Version != saved.Version {
		t.Fatalf("audit failure leaked a save: %+v, %v", unchanged, err)
	}
}
