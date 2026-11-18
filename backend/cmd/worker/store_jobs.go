package main

import (
	"context"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func init() { jobs["store_hourly"] = storeHourlyJob }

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
