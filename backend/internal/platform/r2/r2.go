// Package r2 is the thin client for Cloudflare R2 (S3 compatible storage). It
// signs short lived upload links and reads, writes and deletes single objects.
// Nothing here knows about images or the media library.
package r2

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// Errors callers act on.
var (
	ErrNotFound = errors.New("r2: object not found")
	ErrTooLarge = errors.New("r2: object is larger than the allowed size")
)

// Config is what the client needs to reach one R2 account.
type Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	// Endpoint overrides https://<account>.r2.cloudflarestorage.com, for tests.
	Endpoint string
}

// Client talks to R2.
type Client struct {
	s3      *s3.Client
	presign *s3.PresignClient
}

// requestTimeout bounds every call that is not a presign.
const requestTimeout = 40 * time.Second

// New builds a client. R2 wants region "auto", path style addressing and
// checksums only when an operation requires them.
func New(cfg Config) (*Client, error) {
	if cfg.AccountID == "" || cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		return nil, errors.New("r2: account id, access key id and secret access key are required")
	}
	endpoint := cfg.Endpoint
	if endpoint == "" {
		endpoint = "https://" + cfg.AccountID + ".r2.cloudflarestorage.com"
	}
	c := s3.New(s3.Options{
		Region:                     "auto",
		BaseEndpoint:               aws.String(endpoint),
		UsePathStyle:               true,
		Credentials:                credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		// The default transport is the one the logging package wraps, so
		// every call to R2 is timed and logged like any other outside call.
		HTTPClient: &http.Client{Timeout: requestTimeout},
	})
	return &Client{s3: c, presign: s3.NewPresignClient(c)}, nil
}

// Upload is a signed PUT: the URL and the headers the browser must send.
type Upload struct {
	URL     string
	Headers map[string]string
	Expires time.Time
}

// PresignPut signs a PUT of exactly size bytes of contentType to bucket/key,
// valid for ttl. R2 refuses an upload whose type or length differs.
func (c *Client) PresignPut(ctx context.Context, bucket, key, contentType string, size int64, ttl time.Duration, now time.Time) (Upload, error) {
	req, err := c.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return Upload{}, fmt.Errorf("sign upload: %w", err)
	}
	return Upload{URL: req.URL, Headers: map[string]string{"Content-Type": contentType}, Expires: now.Add(ttl)}, nil
}

// Info describes a stored object.
type Info struct {
	Size        int64
	ContentType string
}

func notFound(err error) bool {
	var nsk *types.NoSuchKey
	var nf *types.NotFound
	if errors.As(err, &nsk) || errors.As(err, &nf) {
		return true
	}
	var api smithy.APIError
	if errors.As(err, &api) {
		switch api.ErrorCode() {
		case "NoSuchKey", "NotFound", "404":
			return true
		}
	}
	return false
}

// Head returns the size and type of bucket/key, or ErrNotFound.
func (c *Client) Head(ctx context.Context, bucket, key string) (Info, error) {
	out, err := c.s3.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})
	if err != nil {
		if notFound(err) {
			return Info{}, ErrNotFound
		}
		return Info{}, fmt.Errorf("check object: %w", err)
	}
	return Info{Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType)}, nil
}

// Get reads bucket/key. It reads at most max bytes and returns ErrTooLarge
// when the object holds more, or ErrNotFound when it is missing.
func (c *Client) Get(ctx context.Context, bucket, key string, max int64) ([]byte, error) {
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})
	if err != nil {
		if notFound(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("read object: %w", err)
	}
	defer func() { _ = out.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(out.Body, max+1))
	if err != nil {
		return nil, fmt.Errorf("read object body: %w", err)
	}
	if int64(len(data)) > max {
		return nil, ErrTooLarge
	}
	return data, nil
}

// Put writes body to bucket/key with the type and cache header.
func (c *Client) Put(ctx context.Context, bucket, key string, body []byte, contentType, cacheControl string) error {
	in := &s3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String(key),
		Body:          bytes.NewReader(body),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(int64(len(body))),
	}
	if cacheControl != "" {
		in.CacheControl = aws.String(cacheControl)
	}
	if _, err := c.s3.PutObject(ctx, in); err != nil {
		return fmt.Errorf("write object: %w", err)
	}
	return nil
}

// Delete removes bucket/key. A missing object is not an error.
func (c *Client) Delete(ctx context.Context, bucket, key string) error {
	if _, err := c.s3.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)}); err != nil && !notFound(err) {
		return fmt.Errorf("delete object: %w", err)
	}
	return nil
}

// ListOlder returns up to max keys under prefix last changed before t, for jobs that sweep away files left behind
// (an upload never confirmed).
func (c *Client) ListOlder(ctx context.Context, bucket, prefix string, before time.Time, max int) ([]string, error) {
	pages := s3.NewListObjectsV2Paginator(c.s3, &s3.ListObjectsV2Input{Bucket: aws.String(bucket), Prefix: aws.String(prefix)})
	var out []string
	for pages.HasMorePages() && len(out) < max {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list objects: %w", err)
		}
		for _, o := range page.Contents {
			if o.Key != nil && o.LastModified != nil && o.LastModified.Before(before) && len(out) < max {
				out = append(out, *o.Key)
			}
		}
	}
	return out, nil
}
