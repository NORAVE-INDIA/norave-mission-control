package media

import (
	"context"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// Limits that are not about the image itself.
const (
	// MaxPending is how many unfinished uploads one person may have.
	MaxPending = 20
	// UploadTTL is how long a signed upload link works.
	UploadTTL = 5 * time.Minute
	// PendingMaxAge is how old an unfinished upload gets before cleanup ends it.
	PendingMaxAge = time.Hour
	// ProcessTimeout bounds the image work inside one request.
	ProcessTimeout = 50 * time.Second
	// MaxProcessing is how many images are processed at once in this process.
	MaxProcessing = 2
	// MaxUsageLabel is the longest label a usage may carry.
	MaxUsageLabel = 300
)

// Store is the object storage the service uses. *r2.Client satisfies it.
type Store interface {
	PresignPut(ctx context.Context, bucket, key, contentType string, size int64, ttl time.Duration, now time.Time) (r2.Upload, error)
	Head(ctx context.Context, bucket, key string) (r2.Info, error)
	Get(ctx context.Context, bucket, key string, max int64) ([]byte, error)
	Put(ctx context.Context, bucket, key string, body []byte, contentType, cacheControl string) error
	Delete(ctx context.Context, bucket, key string) error
}

// Settings are the storage names the service needs.
type Settings struct {
	PublicBucket  string // norave-media
	PrivateBucket string // norave-private, holds quarantine/
	PublicBaseURL string // address in front of public keys
}

// Actor is the signed in person behind a change.
type Actor struct {
	ID   string
	Name string
}

// UploadInput is what the browser announces before it uploads.
type UploadInput struct {
	Filename    string
	ContentType string
	SizeBytes   int64
}

// UploadTicket is the signed upload the browser uses.
type UploadTicket struct {
	ID        string            `json:"id"`
	UploadURL string            `json:"upload_url"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// Summary is one tile of the library grid.
type Summary struct {
	ID               string     `json:"id"`
	AltText          string     `json:"alt_text"`
	OriginalFilename string     `json:"original_filename"`
	Width            *int       `json:"width"`
	Height           *int       `json:"height"`
	Bytes            *int64     `json:"bytes"`
	ContentType      *string    `json:"content_type"`
	CreatedAt        time.Time  `json:"created_at"`
	UploadedByName   string     `json:"uploaded_by_name"`
	ThumbURL         *string    `json:"thumb_url"`
	DeletedAt        *time.Time `json:"deleted_at"`
	UsageCount       int        `json:"usage_count"`
}

// VariantInfo is one stored picture. Key is what the database holds.
type VariantInfo struct {
	Ratio  string `json:"ratio"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Key    string `json:"key"`
	Bytes  int    `json:"bytes"`
	// Effort is process.WebPEffort when the file was made; missing on files from before 27 Dec 2026.
	Effort int `json:"effort,omitempty"`
}

// VariantView is a variant as the API shows it.
type VariantView struct {
	Ratio  string `json:"ratio"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Bytes  int    `json:"bytes"`
	URL    string `json:"url"`
}

// UsageView is one place an image is used.
type UsageView struct {
	Entity   string `json:"entity"`
	EntityID string `json:"entity_id"`
	Field    string `json:"field"`
	Label    string `json:"label"`
}

// Asset is the full picture of one image.
type Asset struct {
	Summary
	Status        string                  `json:"status"`
	FailureReason *string                 `json:"failure_reason"`
	Crops         map[string]process.Crop `json:"crops"`
	Variants      []VariantView           `json:"variants"`
	ShareURL      *string                 `json:"share_url"`
	Usages        []UsageView             `json:"usages"`
}

// UpdateInput is a change to an image. A nil AltText leaves it alone. In Crops,
// a ratio set to nil goes back to the centred default.
type UpdateInput struct {
	AltText *string
	Crops   map[string]*process.Crop
}

func problem(status int, code, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: message}
}

func fieldProblem(field, message string) *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.",
		Fields: map[string]string{field: message},
	}
}

func fromRefusal(r *process.Refusal) *httpapi.Problem {
	return problem(r.Status, r.Code, r.Message)
}

func notFound() *httpapi.Problem {
	return problem(http.StatusNotFound, "NOT_FOUND", "That image was not found.")
}

// Storage errors the service reacts to.
var (
	errNotFound = r2.ErrNotFound
	errTooLarge = r2.ErrTooLarge
)
