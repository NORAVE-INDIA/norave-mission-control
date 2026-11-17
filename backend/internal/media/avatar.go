package media

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Profile picture rules. The browser crops the photo and shrinks it to the
// crop (never past AvatarSide) before it uploads, so an 8K photo arrives as a
// small square. The server still squares and shrinks whatever it gets, then
// re-encodes it as WebP so no metadata survives.
const (
	// AvatarSide is the largest side a stored profile picture has: sharp at three
	// times the biggest size it is shown at.
	AvatarSide = 512
	// AvatarMinSide is the smallest picture taken.
	AvatarMinSide = 16
	// AvatarMaxBytes is the largest upload the browser may send.
	AvatarMaxBytes = 2 * 1024 * 1024
)

// avatarToken is the random name of one profile picture upload.
var avatarToken = regexp.MustCompile(`^[0-9a-f]{32}$`)

// AvatarQuarantineKey is where a new profile picture waits in the private bucket.
// The person's id is in the key, so nobody can save someone else's upload.
func AvatarQuarantineKey(staffID, token string) string {
	return "quarantine/avatars/" + staffID + "/" + token
}

// AvatarKey is a finished profile picture in the public bucket. Every save has
// a new token, so a changed picture always has a new address.
func AvatarKey(staffID, token string) string {
	return "avatars/" + staffID + "/" + token + ".webp"
}

func newAvatarToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("avatar token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// AvatarUploadInput is what the browser announces before it uploads.
type AvatarUploadInput struct {
	ContentType string
	SizeBytes   int64
}

// AvatarView is the profile picture as the API shows it.
type AvatarView struct {
	AvatarURL *string `json:"avatar_url"`
}

var (
	errAvatarTooLarge = problem(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "The picture is too large. Please try again.")
	errAvatarTooSmall = problem(http.StatusUnprocessableEntity, "IMAGE_TOO_SMALL", "This picture is too small. Choose a larger photo.")
	errAvatarMissing  = problem(http.StatusNotFound, "UPLOAD_NOT_FOUND", "The picture did not finish uploading. Please try again.")
	errNoAvatar       = problem(http.StatusNotFound, "NOT_FOUND", "You have no profile picture.")
)

func (s *Service) avatarURL(key *string) *string {
	if key == nil || *key == "" {
		return nil
	}
	u := PublicURL(s.set.PublicBaseURL, *key)
	return &u
}

// CreateAvatarUpload signs the link the browser uploads a cropped picture to.
func (s *Service) CreateAvatarUpload(ctx context.Context, actor Actor, in AvatarUploadInput) (UploadTicket, error) {
	declared := strings.ToLower(strings.TrimSpace(strings.SplitN(in.ContentType, ";", 2)[0]))
	kind, ref := process.KindOfType(declared)
	if ref != nil {
		return UploadTicket{}, fromRefusal(ref)
	}
	if in.SizeBytes < 1 {
		return UploadTicket{}, fieldProblem("size_bytes", "The file is empty.")
	}
	if in.SizeBytes > AvatarMaxBytes {
		return UploadTicket{}, errAvatarTooLarge
	}
	token, err := newAvatarToken()
	if err != nil {
		return UploadTicket{}, err
	}
	up, err := s.store.PresignPut(ctx, s.set.PrivateBucket, AvatarQuarantineKey(actor.ID, token), kind, in.SizeBytes, UploadTTL, s.now())
	if err != nil {
		return UploadTicket{}, err
	}
	return UploadTicket{ID: token, UploadURL: up.URL, Headers: up.Headers, ExpiresAt: up.Expires.UTC().Truncate(time.Second)}, nil
}

// squareAvatar cuts the middle square out of img and shrinks it to AvatarSide
// at most (Lanczos, never enlarged).
func squareAvatar(img image.Image) (image.Image, error) {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	if side < AvatarMinSide {
		return nil, errAvatarTooSmall
	}
	if b.Dx() != b.Dy() {
		img = imaging.CropCenter(img, side, side)
	}
	if side > AvatarSide {
		img = imaging.Resize(img, AvatarSide, AvatarSide, imaging.Lanczos)
	}
	return img, nil
}

// SaveAvatar checks the uploaded picture, stores it as the person's profile
// picture and removes the one it replaces.
func (s *Service) SaveAvatar(ctx context.Context, actor Actor, token string) (AvatarView, error) {
	if !avatarToken.MatchString(token) {
		return AvatarView{}, errAvatarMissing
	}
	quarantine := AvatarQuarantineKey(actor.ID, token)
	// The upload is never needed again, whatever happens next.
	defer func() {
		dctx, cancel := detach(ctx)
		defer cancel()
		if err := s.store.Delete(dctx, s.set.PrivateBucket, quarantine); err != nil && !errors.Is(err, errNotFound) {
			slog.WarnContext(dctx, "could not remove an uploaded profile picture", "error", err)
		}
	}()

	release, err := acquire(ctx)
	if err != nil {
		return AvatarView{}, err
	}
	defer release()

	data, err := s.store.Get(ctx, s.set.PrivateBucket, quarantine, AvatarMaxBytes)
	switch {
	case errors.Is(err, errNotFound):
		return AvatarView{}, errAvatarMissing
	case errors.Is(err, errTooLarge):
		return AvatarView{}, errAvatarTooLarge
	case err != nil:
		return AvatarView{}, fmt.Errorf("read uploaded avatar: %w", err)
	}
	if _, ref := process.Inspect(data); ref != nil {
		return AvatarView{}, fromRefusal(ref)
	}
	img, err := process.Decode(data)
	if err != nil {
		return AvatarView{}, fromRefusal(process.ErrUnreadable)
	}
	img, err = squareAvatar(img)
	if err != nil {
		return AvatarView{}, err
	}
	out, err := process.EncodeWebP(img)
	if err != nil {
		return AvatarView{}, err
	}
	key := AvatarKey(actor.ID, token)
	if err := s.store.Put(ctx, s.set.PublicBucket, key, out, "image/webp", CacheControl); err != nil {
		slog.ErrorContext(ctx, "could not store a profile picture", "error", err)
		return AvatarView{}, storageProblem()
	}

	var old *string
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		prev, err := q.LockStaffAvatar(ctx, actor.ID)
		if err != nil {
			return fmt.Errorf("lock avatar: %w", err)
		}
		old = prev
		if err := q.SetStaffAvatar(ctx, dbq.SetStaffAvatarParams{ID: actor.ID, AvatarKey: &key}); err != nil {
			return fmt.Errorf("set avatar: %w", err)
		}
		return recordAvatar(ctx, q, actor, audit.ActionAvatarChanged, map[string]any{"picture": prev != nil}, map[string]any{"picture": true})
	})
	if err != nil {
		s.dropAvatarObject(ctx, &key)
		return AvatarView{}, err
	}
	s.dropAvatarObject(ctx, old)
	slog.InfoContext(ctx, "Profile picture changed", "person", actor.Name, "bytes", len(out))
	return AvatarView{AvatarURL: s.avatarURL(&key)}, nil
}

// RemoveAvatar takes the person's profile picture away, so their initials show.
func (s *Service) RemoveAvatar(ctx context.Context, actor Actor) error {
	var old *string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		prev, err := q.LockStaffAvatar(ctx, actor.ID)
		if err != nil {
			return fmt.Errorf("lock avatar: %w", err)
		}
		if prev == nil {
			return nil
		}
		old = prev
		if err := q.SetStaffAvatar(ctx, dbq.SetStaffAvatarParams{ID: actor.ID, AvatarKey: nil}); err != nil {
			return fmt.Errorf("remove avatar: %w", err)
		}
		return recordAvatar(ctx, q, actor, audit.ActionAvatarRemoved, map[string]any{"picture": true}, map[string]any{"picture": false})
	})
	if err != nil {
		return err
	}
	if old != nil {
		s.dropAvatarObject(ctx, old)
		slog.InfoContext(ctx, "Profile picture removed", "person", actor.Name)
	}
	return nil
}

// AvatarImage returns the bytes of the person's current picture, so the browser
// can crop it again without reading the media bucket across origins.
func (s *Service) AvatarImage(ctx context.Context, actor Actor) ([]byte, error) {
	key, err := s.q.GetStaffAvatar(ctx, actor.ID)
	if err != nil {
		return nil, fmt.Errorf("get avatar: %w", err)
	}
	if key == nil {
		return nil, errNoAvatar
	}
	data, err := s.store.Get(ctx, s.set.PublicBucket, *key, AvatarMaxBytes)
	if errors.Is(err, errNotFound) {
		return nil, errNoAvatar
	}
	if err != nil {
		return nil, fmt.Errorf("read avatar: %w", err)
	}
	return data, nil
}

// DropAvatar removes a profile picture file that nothing uses anymore, for
// example after a team member is deleted for good. Failures are only logged.
func (s *Service) DropAvatar(ctx context.Context, key string) {
	s.dropAvatarObject(ctx, &key)
}

// dropAvatarObject removes a picture that is no longer used. A failure only
// leaves a small unused file behind, so it is logged and not returned.
func (s *Service) dropAvatarObject(ctx context.Context, key *string) {
	if key == nil || *key == "" {
		return
	}
	dctx, cancel := detach(ctx)
	defer cancel()
	if err := s.store.Delete(dctx, s.set.PublicBucket, *key); err != nil && !errors.Is(err, errNotFound) {
		slog.WarnContext(dctx, "could not remove an old profile picture", "error", err)
	}
}

func recordAvatar(ctx context.Context, q *dbq.Queries, actor Actor, action string, before, after any) error {
	return audit.Record(ctx, q, audit.Entry{
		ActorID: actor.ID, ActorLabel: actor.Name, Action: action, Entity: audit.EntityStaffUser, EntityID: actor.ID,
		Before: before, After: after,
	})
}
