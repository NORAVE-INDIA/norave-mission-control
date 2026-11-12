package media

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// ErrNotUsable is returned by Use for an image that is missing or in the trash.
var ErrNotUsable = errors.New("media: the image is not in the library")

// Usage is one place an image is used. Later steps (products, page sections)
// record theirs with Use and take it away with Unuse, inside the transaction
// that changes the place.
type Usage struct {
	AssetID  string
	Entity   string // for example product or page_section
	EntityID string
	Field    string // for example main_image
	Label    string // plain words for the delete warning, "Product: Classic felt hat, main image"
}

// UsageStore is the part of dbq.Queries Use and Unuse write through. Pass
// queries bound to the transaction that makes the change.
type UsageStore interface {
	UpsertMediaUsage(ctx context.Context, arg dbq.UpsertMediaUsageParams) (int64, error)
	DeleteMediaUsage(ctx context.Context, arg dbq.DeleteMediaUsageParams) error
}

func (u Usage) check() error {
	switch {
	case !auth.IsUUID(u.AssetID):
		return errors.New("media usage needs an image id")
	case strings.TrimSpace(u.Entity) == "" || strings.TrimSpace(u.Field) == "":
		return errors.New("media usage needs an entity and a field")
	case !auth.IsUUID(u.EntityID):
		return errors.New("media usage needs the id of the place that uses the image")
	case strings.TrimSpace(u.Label) == "" || utf8.RuneCountInString(u.Label) > MaxUsageLabel:
		return fmt.Errorf("media usage needs a label of 1 to %d characters", MaxUsageLabel)
	}
	return nil
}

// Use records that a place uses an image. Recording the same place again
// updates its label. It returns ErrNotUsable for an image that is not in the
// library or is in the trash.
func Use(ctx context.Context, q UsageStore, u Usage) error {
	if err := u.check(); err != nil {
		return err
	}
	n, err := q.UpsertMediaUsage(ctx, dbq.UpsertMediaUsageParams{
		AssetID: u.AssetID, Entity: u.Entity, EntityID: u.EntityID, Field: u.Field, Label: strings.TrimSpace(u.Label),
	})
	if err != nil {
		return fmt.Errorf("record media usage: %w", err)
	}
	if n == 0 {
		return ErrNotUsable
	}
	return nil
}

// Unuse records that a place no longer uses an image. Taking away a place
// that was never recorded is not an error.
func Unuse(ctx context.Context, q UsageStore, u Usage) error {
	if !auth.IsUUID(u.AssetID) || !auth.IsUUID(u.EntityID) || strings.TrimSpace(u.Entity) == "" || strings.TrimSpace(u.Field) == "" {
		return errors.New("media usage needs an image id, an entity, the id of the place and a field")
	}
	if err := q.DeleteMediaUsage(ctx, dbq.DeleteMediaUsageParams{AssetID: u.AssetID, Entity: u.Entity, EntityID: u.EntityID, Field: u.Field}); err != nil {
		return fmt.Errorf("remove media usage: %w", err)
	}
	return nil
}

// UsageProblem turns ErrNotUsable into the answer a person should see.
func UsageProblem(err error) error {
	if errors.Is(err, ErrNotUsable) {
		return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "MEDIA_NOT_AVAILABLE", Message: "That image is not in the library any more."}
	}
	return err
}
