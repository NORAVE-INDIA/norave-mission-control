package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func init() {
	jobs["store_hourly"] = storeHourlyJob
	jobs["store_messages"] = storeMessagesJob
}

// storeHourlyJob queues one store.hourly notice an hour. The store has no scheduler of its own: when
// outbox_dispatch sends the notice, the store runs its hourly clean up (old bags, ended sign ins, codes, visit
// events past 90 days, the daily visit totals). Free, unlike a scheduler job of its own.
func storeHourlyJob(ctx context.Context) error {
	_, pool, _, err := publishJobSetup("store-hourly", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	_, err = outbox.Enqueue(ctx, dbq.New(pool), storeHourlyEvent(time.Now()))
	return err
}

// storeHourlyEvent is the notice for the hour of now, keyed so the second tick of an hour queues nothing.
func storeHourlyEvent(now time.Time) outbox.Event {
	return outbox.Event{Name: outbox.StoreHourly, Entity: outbox.EntityStore, EntityID: "hourly", Tags: []string{"jobs"},
		DedupeKey: "store.hourly:" + now.UTC().Format("2006-01-02T15")}
}

// storeMessagesBudget is how long one tick lets the store send campaign emails (Phase 15): the store sends a few in
// each call (it must answer within seconds) and says whether more are due, so the tick calls again until none are,
// the day's share is used, or this time is up; the rest goes next tick.
const storeMessagesBudget = 3 * time.Minute

// storeMessagesJob lets the store send the campaign emails that are due. The store holds the queue and every rule
// (choices, one a day, quiet hours, the daily share); this job only gives it the time.
func storeMessagesJob(ctx context.Context) error {
	_, pool, client, err := publishJobSetup("store-messages", true)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, storeMessagesBudget)
	defer cancel()
	return runStoreMessages(ctx, client.Post)
}

// messagesRun is the store's answer to one call.
type messagesRun struct {
	Sent    int    `json:"sent"`
	Skipped int    `json:"skipped"`
	More    bool   `json:"more"`
	Held    string `json:"held"`
}

// runStoreMessages calls the store's send run until it has nothing more due or the time is up.
func runStoreMessages(ctx context.Context, post func(context.Context, string, []byte) (int, []byte, error)) error {
	var total messagesRun
	for {
		status, reply, err := post(ctx, "/internal/v1/messages/run", []byte("{}"))
		if ctx.Err() != nil {
			break // time is up: what is left goes next tick
		}
		if err != nil {
			return fmt.Errorf("store send run: %w", err)
		}
		if status != http.StatusOK {
			return fmt.Errorf("store send run answered %d", status)
		}
		var r messagesRun
		if err := json.Unmarshal(reply, &r); err != nil {
			return fmt.Errorf("store send run answer: %w", err)
		}
		total.Sent, total.Skipped, total.Held = total.Sent+r.Sent, total.Skipped+r.Skipped, r.Held
		// No progress (another run holds what is due) also ends it: the next tick tries again.
		if !r.More || r.Sent+r.Skipped == 0 {
			break
		}
	}
	if total.Sent+total.Skipped > 0 || total.Held != "" {
		slog.InfoContext(ctx, "Campaign emails sent by the store", "sent", total.Sent, "skipped", total.Skipped, "held", total.Held)
	}
	if newsHolds[total.Held] {
		// Recorded on the run as "held: <why>", which the campaigns_held and campaigns_stopped news read (15f).
		return fmt.Errorf("%w: %s", errHeld, total.Held)
	}
	return nil
}

// newsHolds are the store's reasons for stopping that the team hears about: the day's share used, Resend's day used
// up, the key or domain refused (or Resend down), and no email set up. Quiet hours, slowing down and a lost answer
// sort themselves out.
var newsHolds = map[string]bool{"daily_share": true, "day_used_up": true, "sender_down": true, "not_set_up": true}
