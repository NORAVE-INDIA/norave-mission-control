package media

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
)

// 3D models for the clothing rail (S6g). They do not join the photo library: a model is uploaded for one product,
// checked, and kept at its own public key. The browser sends the file straight to quarantine with a signed link
// (the API never takes the bytes), then TakeModel checks it and copies it to the public bucket.

var uploadIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ModelUpload is the signed link for one 3D model.
type ModelUpload struct {
	UploadID  string            `json:"upload_id"`
	UploadURL string            `json:"upload_url"`
	Headers   map[string]string `json:"headers"`
}

// ModelFile is a checked model in the public bucket.
type ModelFile struct {
	Key    string
	Bytes  int64
	Credit string
}

// modelQuarantineKey keeps each person's model uploads apart, so nobody can take another's.
func modelQuarantineKey(actorID, uploadID string) string {
	return "quarantine/models/" + actorID + "/" + uploadID
}

// ModelKey is where a product's model is served. The file's own hash is in the name, so a new model never
// reuses an address a browser may have cached.
func ModelKey(productID string, sum [32]byte) string {
	return fmt.Sprintf("models/%s/%s.glb", productID, hex.EncodeToString(sum[:8]))
}

// CreateModelUpload signs the link the browser uploads one model to.
func (s *Service) CreateModelUpload(ctx context.Context, actor Actor, size int64) (ModelUpload, error) {
	if size < 1 {
		return ModelUpload{}, fieldProblem("size_bytes", "The file is empty.")
	}
	if size > process.MaxModelBytes {
		return ModelUpload{}, fromRefusal(process.ErrModelLarge)
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return ModelUpload{}, fmt.Errorf("upload id: %w", err)
	}
	id := hex.EncodeToString(b)
	up, err := s.store.PresignPut(ctx, s.set.PrivateBucket, modelQuarantineKey(actor.ID, id), process.ModelType, size, UploadTTL, s.now())
	if err != nil {
		return ModelUpload{}, s.storageError(ctx, err)
	}
	return ModelUpload{UploadID: id, UploadURL: up.URL, Headers: up.Headers}, nil
}

// TakeModel checks an uploaded model and copies it to the public bucket for productID. The quarantined file is
// removed whatever the outcome. The caller saves the key, and removes the file again if that save fails.
func (s *Service) TakeModel(ctx context.Context, actor Actor, productID, uploadID string) (ModelFile, error) {
	if !uploadIDPattern.MatchString(uploadID) || !auth.IsUUID(actor.ID) || !auth.IsUUID(productID) {
		return ModelFile{}, fieldProblem("upload_id", "Upload the 3D model again.")
	}
	qkey := modelQuarantineKey(actor.ID, uploadID)
	defer func() {
		dctx, cancel := detach(ctx)
		defer cancel()
		if err := s.store.Delete(dctx, s.set.PrivateBucket, qkey); err != nil {
			slog.WarnContext(dctx, "could not remove a quarantined 3D model", "error", err)
		}
	}()
	data, err := s.store.Get(ctx, s.set.PrivateBucket, qkey, process.MaxModelBytes)
	switch {
	case errors.Is(err, errNotFound):
		return ModelFile{}, problem(http.StatusUnprocessableEntity, "UPLOAD_MISSING", "We did not receive the file. Please upload it again.")
	case errors.Is(err, errTooLarge):
		return ModelFile{}, fromRefusal(process.ErrModelLarge)
	case err != nil:
		return ModelFile{}, s.storageError(ctx, err)
	}
	info, ref := process.CheckModel(data)
	if ref != nil {
		return ModelFile{}, fromRefusal(ref)
	}
	key := ModelKey(productID, sha256.Sum256(data))
	if err := s.store.Put(ctx, s.set.PublicBucket, key, data, process.ModelType, CacheControl); err != nil {
		return ModelFile{}, s.storageError(ctx, err)
	}
	return ModelFile{Key: key, Bytes: int64(len(data)), Credit: info.Credit}, nil
}

// DropModel removes a model that is no longer used. A failure is only logged: the file is harmless, just unused.
func (s *Service) DropModel(ctx context.Context, key string) {
	if key == "" {
		return
	}
	dctx, cancel := detach(ctx)
	defer cancel()
	if err := s.store.Delete(dctx, s.set.PublicBucket, key); err != nil {
		slog.WarnContext(dctx, "could not remove an unused 3D model", "error", err)
	}
}
