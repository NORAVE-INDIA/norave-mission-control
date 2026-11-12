// Command seed fills a development database with the three team members and
// one sample product: go run ./cmd/seed
// It refuses to run unless APP_ENV is development, and every write is an
// upsert, so running it twice changes nothing.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

type teamMember struct {
	name, email string
}

// team are the owners. They stay "invited" until S3 adds passwords.
var team = []teamMember{
	{"Simran Dhindsa", "simrandargapur@gmail.com"},
	{"Akash Boparai", "akashdeep28062002@gmail.com"},
	{"Harman Dhindsa", "harjeetsingh03426@gmail.com"},
}

type sampleVariant struct {
	sku, size string
	position  int32
}

var sampleVariants = []sampleVariant{
	{"DEV-HAT-M", "M", 1},
	{"DEV-HAT-L", "L", 2},
}

const (
	samplePricePaise int64 = 149900
	sampleMRPPaise   int64 = 199900
	sampleStock      int32 = 5
)

func main() {
	if err := run(); err != nil {
		slog.Error("seed failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	logging.Init(logging.OptionsFromEnv("MC", "35", os.Getenv))
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	// APP_ENV must be set to development on purpose: config.Load treats an
	// empty value as development, which is not proof enough to write data.
	if os.Getenv("APP_ENV") != config.EnvDevelopment {
		return fmt.Errorf("seed only runs when APP_ENV is set to development, it is %q", cfg.Env)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-seed")
	if err != nil {
		return err
	}
	defer pool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	q := dbq.New(pool)

	names := ""
	for i, m := range team {
		if err := q.UpsertStaffUser(ctx, dbq.UpsertStaffUserParams{Email: m.email, FullName: m.name}); err != nil {
			return fmt.Errorf("seed team member %s: %w", m.name, err)
		}
		if i > 0 {
			names += ", "
		}
		names += m.name
	}
	slog.InfoContext(ctx, fmt.Sprintf("Seeded %d team members: %s", len(team), names))

	productID, err := q.UpsertSampleProduct(ctx, dbq.UpsertSampleProductParams{
		Slug:        "dev-sample-felt-hat",
		Name:        "Sample felt hat (development)",
		Description: "A sample product for development. It is not sold.",
	})
	if err != nil {
		return fmt.Errorf("seed sample product: %w", err)
	}
	price, mrp := samplePricePaise, sampleMRPPaise
	for _, v := range sampleVariants {
		err := q.UpsertSampleVariant(ctx, dbq.UpsertSampleVariantParams{
			ProductID:  productID,
			Sku:        v.sku,
			Size:       v.size,
			PricePaise: &price,
			MrpPaise:   &mrp,
			Position:   v.position,
		})
		if err != nil {
			return fmt.Errorf("seed sample variant %s: %w", v.sku, err)
		}
		if err := q.SeedSampleStock(ctx, dbq.SeedSampleStockParams{Quantity: sampleStock, Sku: v.sku}); err != nil {
			return fmt.Errorf("seed sample stock %s: %w", v.sku, err)
		}
	}
	slog.InfoContext(ctx, fmt.Sprintf("Seeded 1 sample product with %d sizes", len(sampleVariants)))
	return nil
}
