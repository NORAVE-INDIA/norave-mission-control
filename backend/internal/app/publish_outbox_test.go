package app_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// queueRow writes one outbox row about a product (so the run cleanup removes it) and returns its id.
func (c *catEnv) queueRow(product, dedupe string) string {
	c.e.t.Helper()
	ev := outbox.Event{Name: outbox.PriceChanged, Entity: outbox.EntityProduct, EntityID: product, Tags: outbox.PriceTags(product), DedupeKey: dedupe}
	id, err := outbox.Enqueue(ctxBackground(), dbq.New(c.e.pg), ev)
	if err != nil {
		c.e.t.Fatalf("queue row: %v", err)
	}
	return id
}

// testOutboxEdges covers the dedupe key, two senders at once, a dead letter, a retry, the purge and the
// Needs attention flag.
func (c *catEnv) testOutboxEdges(t *testing.T) {
	product := c.newProduct("outbox hat", c.skuPrefix("OB"))
	defer c.e.fake.setStatus(0)

	// The same dedupe key twice writes one row (two overlapping ticks).
	key := "price:" + product + ":1"
	first := c.queueRow(product, key)
	if first == "" || c.queueRow(product, key) != "" || c.outboxRows(product, "") != 1 {
		t.Fatalf("a repeated dedupe key must write one row, got %d", c.outboxRows(product, ""))
	}

	// Two senders at once: the row is sent once.
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); c.e.disp.Dispatch(ctxBackground(), []string{first}) }()
	}
	wg.Wait()
	if n := len(c.e.fake.told(product)); n != 1 || c.outboxRows(product, "sent") != 1 {
		t.Errorf("sent once: told %d, sent rows %d", n, c.outboxRows(product, "sent"))
	}
	if a := c.e.queryInt(`SELECT attempts FROM ops.outbox WHERE id = $1::uuid`, first); a != 1 {
		t.Errorf("one attempt, got %d", a)
	}

	// A row on its tenth failure becomes a dead letter and is never purged.
	dead := c.queueRow(product, "")
	c.e.exec(`UPDATE ops.outbox SET attempts = 9 WHERE id = $1::uuid`, dead)
	c.e.fake.setStatus(500)
	c.e.disp.Dispatch(ctxBackground(), []string{dead})
	if c.outboxRows(product, "dead") != 1 {
		t.Fatalf("the tenth failure must give up")
	}
	c.e.exec(`UPDATE ops.outbox SET dead_at = now() - interval '90 days' WHERE id = $1::uuid`, dead)
	c.e.exec(`UPDATE ops.outbox SET sent_at = now() - interval '90 days' WHERE id = $1::uuid`, first)
	if _, err := c.e.disp.Purge(ctxBackground()); err != nil {
		t.Fatal(err)
	}
	if c.outboxRows(product, "dead") != 1 || c.outboxRows(product, "sent") != 0 {
		t.Errorf("purge keeps dead rows and removes old sent rows: dead %d sent %d", c.outboxRows(product, "dead"), c.outboxRows(product, "sent"))
	}

	// A dead row raises Needs attention, and Retry sends it again from zero attempts.
	q := outbox.NewQueue(c.e.pool, c.e.disp)
	if s, err := q.Summary(ctxBackground()); err != nil || !s.NeedsAttention || s.Dead < 1 {
		t.Errorf("a dead row needs attention: %+v %v", s, err)
	}
	c.e.fake.setStatus(0)
	r := c.owner.b.post("/v1/outbox/"+dead+"/retry", nil)
	mustCode(t, "retry", c.wrote("retry", "outbox.retried", r), 200, "")
	eventually(t, "the retried row to be sent", func() bool { return c.outboxRows(product, "sent") == 1 })

	// Dismiss sets a dead row aside for good: kept, audited, never sent, and not dismissed twice.
	unwanted := c.queueRow(product, "")
	c.e.exec(`UPDATE ops.outbox SET status = 'dead', dead_at = now() WHERE id = $1::uuid`, unwanted)
	r = c.owner.b.post("/v1/outbox/"+unwanted+"/dismiss", nil)
	mustCode(t, "dismiss", c.wrote("dismiss", "outbox.dismissed", r), 200, "")
	if c.outboxRows(product, "dismissed") != 1 {
		t.Errorf("the row is kept as dismissed")
	}
	mustCode(t, "dismiss again", c.owner.b.post("/v1/outbox/"+unwanted+"/dismiss", nil), 409, "NOT_DEAD")

	// A pending row that failed three times raises it too, before it dies.
	slow := c.queueRow(product, "")
	c.e.exec(`UPDATE ops.outbox SET attempts = 3, next_attempt_at = now() + interval '1 hour' WHERE id = $1::uuid`, slow)
	c.e.exec(`UPDATE ops.outbox SET status = 'sent', sent_at = now() WHERE id = $1::uuid`, dead)
	if s, err := q.Summary(ctxBackground()); err != nil || !s.NeedsAttention {
		t.Errorf("three failures need attention: %+v %v", s, err)
	}

	// Out of time: the rest of a batch is given back without counting an attempt.
	spare := c.queueRow(product, "")
	expired, cancel := context.WithTimeout(ctxBackground(), time.Nanosecond)
	defer cancel()
	time.Sleep(2 * time.Millisecond)
	c.e.disp.Dispatch(expired, []string{spare})
	if a := c.e.queryInt(`SELECT attempts FROM ops.outbox WHERE id = $1::uuid`, spare); a != 0 {
		t.Errorf("no attempt is counted when time is up: %d", a)
	}
}
