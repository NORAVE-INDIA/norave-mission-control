package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// orphanQueries is the part of dbq.Queries the orphan check uses.
type orphanQueries interface {
	CountOrphanOrderLines(ctx context.Context) (int64, error)
	SampleOrphanOrderLines(ctx context.Context) ([]pgtype.UUID, error)
	CountOrphanReservations(ctx context.Context) (int64, error)
	SampleOrphanReservations(ctx context.Context) ([]pgtype.UUID, error)
}

// orphanCheckJob connects with DATABASE_URL (the backup reader in the nightly
// workflow, the app role locally, both can read catalog and commerce).
func orphanCheckJob(ctx context.Context) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-orphan-check")
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return orphanCheck(ctx, dbq.New(pool))
}

// orphanCheck counts order lines pointing at a missing variant and stock
// reservations (older than an hour) pointing at a missing order. It logs both
// counts with up to five sample ids and returns an error when either is above zero.
func orphanCheck(ctx context.Context, q orphanQueries) error {
	lines, err := q.CountOrphanOrderLines(ctx)
	if err != nil {
		return fmt.Errorf("count orphan order lines: %w", err)
	}
	lineIDs, err := q.SampleOrphanOrderLines(ctx)
	if err != nil {
		return fmt.Errorf("sample orphan order lines: %w", err)
	}
	reservations, err := q.CountOrphanReservations(ctx)
	if err != nil {
		return fmt.Errorf("count orphan reservations: %w", err)
	}
	reservationIDs, err := q.SampleOrphanReservations(ctx)
	if err != nil {
		return fmt.Errorf("sample orphan reservations: %w", err)
	}

	slog.InfoContext(ctx, "Orphan check finished",
		"order_lines_without_variant", lines, "order_line_samples", uuidStrings(lineIDs),
		"reservations_without_order", reservations, "reservation_samples", uuidStrings(reservationIDs))

	if lines > 0 || reservations > 0 {
		return fmt.Errorf("found %d order lines without a variant and %d stock reservations without an order", lines, reservations)
	}
	return nil
}

func uuidStrings(ids []pgtype.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}
