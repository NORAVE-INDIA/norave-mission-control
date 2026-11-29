package outbox

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/jackc/pgx/v5"
)

// Event names the store is told about.
const (
	ProductPublished      = "product.published"
	ProductUnpublished    = "product.unpublished"
	ProductArchived       = "product.archived"
	ProductChanged        = "product.changed"
	ProductDeleted        = "product.deleted"
	CollectionPublished   = "collection.published"
	CollectionUnpublished = "collection.unpublished"
	CollectionArchived    = "collection.archived"
	CollectionChanged     = "collection.changed"
	PriceChanged          = "price.changed"
	SitePublished         = "site.published"
	TrendingChanged       = "trending.changed"
	// StoreHourly is not a change: the tick queues it once an hour so the store runs its own hourly clean up.
	StoreHourly = "store.hourly"
	// An order moved in Mission Control (S10a1-1): the store sends the shopper's email for it.
	OrderShipped   = "order.shipped"
	OrderDelivered = "order.delivered"
	OrderTracking  = "order.tracking"
	OrderAddress   = "order.address"  // the address was changed before packing (13b-2b)
	OrderNewDate   = "order.new_date" // the batch runs late, so the order leaves later (13b-2c)
)

// Entities an event can be about.
const (
	EntityProduct    = "product"
	EntityCollection = "collection"
	EntitySite       = "site"
	EntityTrending   = "trending"
	EntityStore      = "store"
	EntityOrder      = "order"
)

// MaxTags is the most tags one event carries.
const MaxTags = 50

var tagPattern = regexp.MustCompile(`^[a-z_]+(:[a-z0-9-]{1,120})?$`)

// Event is one thing to tell the store.
type Event struct {
	Name      string
	Entity    string
	EntityID  string
	Version   int // 0 means none
	Tags      []string
	DedupeKey string // optional: a repeat with the same key queues nothing
	ActorID   string
}

// Inserter is the part of dbq.Queries Enqueue writes through. Pass queries bound to the transaction of the change.
type Inserter interface {
	InsertOutbox(ctx context.Context, arg dbq.InsertOutboxParams) (string, error)
}

// Enqueue writes the outbox row inside the caller's transaction. It returns the new row id, or "" when the
// dedupe key was already used.
func Enqueue(ctx context.Context, q Inserter, ev Event) (string, error) {
	if len(ev.Tags) == 0 || len(ev.Tags) > MaxTags {
		return "", fmt.Errorf("outbox event %s needs 1 to %d tags", ev.Name, MaxTags)
	}
	for _, t := range ev.Tags {
		if !tagPattern.MatchString(t) {
			return "", fmt.Errorf("outbox event %s has a bad tag %q", ev.Name, t)
		}
	}
	p := dbq.InsertOutboxParams{Event: ev.Name, Entity: ev.Entity, EntityID: ev.EntityID, Tags: ev.Tags}
	if ev.Version > 0 {
		v := int32(ev.Version) //nolint:gosec // version numbers are small
		p.EntityVersion = &v
	}
	if ev.DedupeKey != "" {
		p.DedupeKey = &ev.DedupeKey
	}
	if ev.ActorID != "" {
		p.CreatedBy = &ev.ActorID
	}
	id, err := q.InsertOutbox(ctx, p)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("queue store call: %w", err)
	}
	return id, nil
}
