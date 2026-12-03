package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

func init() { jobs["cancel_requests"] = cancelRequestsJob }

// cancelRequestsJob accepts the requests to cancel a packed order that nobody settled within a day (S11b): the order
// and its invoice are cancelled and the store refunds it in full. Requests on paid orders are the store's own sweep.
func cancelRequestsJob(ctx context.Context) error {
	cfg, pool, client, err := publishJobSetup("cancel-requests", true)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	s := orders.NewService(pool).WithInvoices(invoice.NewService(pool, nil)).WithStore(client.Post)
	n, err := s.AcceptDuePacked(ctx, time.Now())
	if n > 0 {
		slog.InfoContext(ctx, "Requests to cancel packed orders accepted after 24 hours", "orders", n)
	}
	liveNote(ctx, cfg, "orders", n)
	return err
}
