package site

import (
	"fmt"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
)

// heroWidth is the width of the original ratio picture the store shows.
const heroWidth = 1920

// storeHero is the hero exactly as the store reads it (backend/internal/site/types.go Hero in the store):
// an absolute image address, the alt text and a CSS object position.
type storeHero struct {
	Image string `json:"image"`
	Alt   string `json:"alt"`
	Focus string `json:"focus"`
}

// heroFromAsset builds the published hero from a media asset. It is the single place to change if the store
// reads another shape. It returns nil when there is no photograph. The address is baked into the version, so a
// changed MEDIA_PUBLIC_BASE_URL needs the site published again.
func heroFromAsset(mediaBase string, variants []byte, alt string, f Focus) (*storeHero, error) {
	key := media.PickOrigKey(variants, heroWidth)
	if key == "" || mediaBase == "" {
		return nil, fmt.Errorf("the photograph has no public address")
	}
	return &storeHero{Image: media.PublicURL(mediaBase, key), Alt: alt, Focus: fmt.Sprintf("%d%% %d%%", f.X, f.Y)}, nil
}

// previewURL is the address the editor shows (the same picture as the published one).
func previewURL(mediaBase string, variants []byte) string {
	key := media.PickOrigKey(variants, heroWidth)
	if key == "" || mediaBase == "" {
		return ""
	}
	return media.PublicURL(mediaBase, key)
}
