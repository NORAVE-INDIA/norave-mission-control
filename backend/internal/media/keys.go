// Package media is the media library: presigned uploads into quarantine, the
// confirm step that checks and re-encodes the image, variants for the store's
// image loader, alt text, crops, usage tracking and soft delete. The database
// keeps storage keys only, and public addresses are built when a response is made.
package media

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
)

// CacheControl is sent with every public object: keys carry a version, so a
// changed image always has a new address.
const CacheControl = "public, max-age=31536000, immutable"

// QuarantineKey is where a new upload waits in the private bucket.
func QuarantineKey(assetID string) string { return "quarantine/" + assetID }

// MasterKey is the metadata free master of an image in the private bucket.
// ext is png or jpg (see process.Master).
func MasterKey(assetID, ext string) string { return "masters/" + assetID + "." + ext }

// AttemptTag names one attempt at making the variants of a version, for
// example v2-1f3a9c0e. Every attempt has its own tag, so two attempts never
// write the same keys and one can clean up without touching the other.
func AttemptTag(version int) string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		panic("media: no randomness: " + err.Error()) // crypto/rand does not fail on supported systems
	}
	return fmt.Sprintf("v%d-%s", version, hex.EncodeToString(b))
}

// VariantKey is a WebP picture of one ratio and width in the public bucket.
func VariantKey(assetID, tag, ratio string, width int) string {
	return fmt.Sprintf("media/%s/%s/%s/%d.webp", assetID, tag, ratio, width)
}

// ShareKey is the JPEG used for social previews.
func ShareKey(assetID, tag string) string {
	return fmt.Sprintf("media/%s/%s/share.jpg", assetID, tag)
}

// PublicURL puts the public base in front of a key.
func PublicURL(base, key string) string {
	return strings.TrimRight(base, "/") + "/" + key
}

// PickOrigKey returns the key of the uncropped picture whose width is closest to want, or "" when there is none.
func PickOrigKey(raw []byte, want int) string { return PickKey(raw, process.RatioOrig, want) }

// PickKey returns the key of the picture of that shape (process.Ratios) whose width is closest to want, or "".
func PickKey(raw []byte, ratio string, want int) string {
	var vs []VariantInfo
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &vs)
	}
	best, bestGap := "", 1<<30
	for _, v := range vs {
		if v.Ratio != ratio {
			continue
		}
		gap := v.Width - want
		if gap < 0 {
			gap = -gap
		}
		if gap < bestGap {
			best, bestGap = v.Key, gap
		}
	}
	return best
}
