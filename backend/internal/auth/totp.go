package auth

import (
	"bytes"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"image/png"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// TOTPIssuer is the name authenticator apps show.
const TOTPIssuer = "NORAVE Mission Control"

const (
	totpPeriod = 30
	totpSkew   = 1 // one step either side of now
)

// totpOpts are the fixed settings: SHA1, 6 digits, 30 seconds. Every
// authenticator app supports exactly this.
var totpOpts = totp.ValidateOpts{Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

// TOTPEnrolment is what the invite screen needs to set up an authenticator.
type TOTPEnrolment struct {
	Secret    string // base32, for typing in by hand
	URL       string // otpauth:// link
	QRDataURL string // PNG as a data URL
}

// NewTOTPEnrolment makes a fresh secret for an email address.
func NewTOTPEnrolment(email string) (TOTPEnrolment, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer: TOTPIssuer, AccountName: email,
		Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1, SecretSize: 20,
	})
	if err != nil {
		return TOTPEnrolment{}, fmt.Errorf("create totp secret: %w", err)
	}
	img, err := key.Image(240, 240)
	if err != nil {
		return TOTPEnrolment{}, fmt.Errorf("draw qr code: %w", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return TOTPEnrolment{}, fmt.Errorf("encode qr code: %w", err)
	}
	return TOTPEnrolment{
		Secret:    key.Secret(),
		URL:       key.URL(),
		QRDataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
	}, nil
}

// MatchTOTP checks a six digit code against the secret for now and one step
// either side. It returns the step the code belongs to, which the caller must
// store and compare so the same code is never accepted twice.
func MatchTOTP(secret, code string, now time.Time) (step int64, ok bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0, false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	// Every step is checked, with no early exit, so timing does not reveal which one matched.
	for off := -totpSkew; off <= totpSkew; off++ {
		at := now.Add(time.Duration(off*totpPeriod) * time.Second)
		want, err := totp.GenerateCodeCustom(secret, at, totpOpts)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 && !ok {
			step, ok = at.Unix()/totpPeriod, true
		}
	}
	return step, ok
}

// CurrentTOTP is the code for now. Only the local development switch uses it, to
// finish joining without showing the authenticator screen.
func CurrentTOTP(secret string, now time.Time) (string, error) {
	return totp.GenerateCodeCustom(secret, now, totpOpts)
}
