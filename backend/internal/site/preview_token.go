package site

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
)

// The preview token lets one person look at the unpublished site on the store for a few minutes. It is signed
// with the same keys that sign the calls to the store (INTERNAL_HMAC_KEYS: the first key signs, the store accepts
// any key it lists), so rotating a key rotates both.
//
//	v1.<keyId>.<base64url(json)>.<base64url(hmac)>
//
// base64url is the unpadded URL alphabet. The json is {"p":"site-preview","v":<draft version>,"r":<draft
// revision, or 0 and 0 for the published site>,"e":<expiry, unix seconds>,"b":<back address, https only, may be empty>}, in that field order. The
// hmac is HMAC-SHA256 over "NORAVE-PREVIEW-V1\n" + keyId + "\n" + the third segment exactly as written, so it can
// never be confused with a call signature.
const (
	previewPurpose = "site-preview"
	previewContext = "NORAVE-PREVIEW-V1"
	// PreviewTTL is how long a link works.
	PreviewTTL = 15 * time.Minute
)

// PreviewClaims is what a token says.
type PreviewClaims struct {
	Purpose  string `json:"p"`
	Version  int    `json:"v"`
	Revision int    `json:"r"`
	Expires  int64  `json:"e"`
	Back     string `json:"b"`
}

// Why a token was refused.
var (
	ErrPreviewFormat  = errors.New("preview token: bad format")
	ErrPreviewKey     = errors.New("preview token: unknown key id")
	ErrPreviewMAC     = errors.New("preview token: signature does not match")
	ErrPreviewPurpose = errors.New("preview token: wrong purpose")
	ErrPreviewExpired = errors.New("preview token: expired")
	ErrPreviewStale   = errors.New("preview token: draft has changed")
)

func previewMAC(key outbox.Key, keyID, payloadSeg string) string {
	m := hmac.New(sha256.New, key.Key)
	m.Write([]byte(previewContext + "\n" + keyID + "\n" + payloadSeg))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// httpsAddress returns s when it is a clean https address, else "".
func httpsAddress(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || strings.ContainsAny(s, " \t\r\n\\") {
		return ""
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return s
}

// SignPreview makes a token that expires PreviewTTL after now. A back address that is not https is left out.
func SignPreview(key outbox.Key, c PreviewClaims, now time.Time) (string, error) {
	c.Purpose, c.Expires, c.Back = previewPurpose, now.Add(PreviewTTL).Unix(), httpsAddress(c.Back)
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	seg := base64.RawURLEncoding.EncodeToString(raw)
	return "v1." + key.ID + "." + seg + "." + previewMAC(key, key.ID, seg), nil
}

// VerifyPreview checks a token against the keys and the draft the page is about to show (its version and
// revision). The store carries the same rules; this one is the reference and what the tests pin.
func VerifyPreview(token string, keys []outbox.Key, now time.Time, version, revision int) (PreviewClaims, error) {
	var c PreviewClaims
	parts := strings.Split(token, ".")
	if len(parts) != 4 || parts[0] != "v1" || parts[1] == "" || parts[2] == "" || parts[3] == "" {
		return c, ErrPreviewFormat
	}
	got, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil {
		return c, ErrPreviewFormat
	}
	var key *outbox.Key
	for i := range keys {
		if keys[i].ID == parts[1] {
			key = &keys[i]
		}
	}
	if key == nil {
		return c, ErrPreviewKey
	}
	want, _ := base64.RawURLEncoding.DecodeString(previewMAC(*key, parts[1], parts[2]))
	if !hmac.Equal(got, want) {
		return c, ErrPreviewMAC
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return PreviewClaims{}, ErrPreviewFormat
	}
	switch {
	case c.Purpose != previewPurpose:
		return PreviewClaims{}, ErrPreviewPurpose
	case now.Unix() > c.Expires, c.Expires-now.Unix() > int64(PreviewTTL/time.Second):
		return PreviewClaims{}, ErrPreviewExpired
	case c.Version != version || c.Revision != revision:
		return PreviewClaims{}, ErrPreviewStale
	}
	return c, nil
}
