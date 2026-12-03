package catalog

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Barcode kinds (S17a). An in-house code is made by Mission Control and starts with 200; GS1 keeps 20 to 29 for use
// inside a business, so a typed code starting with 2 is someone's in-house code too, never a worldwide product number.
const (
	BarcodeGS1     = "gs1"
	BarcodeInHouse = "inhouse"
	inHousePrefix  = "200"
	maxInHouse     = 999_999_999
)

// Why a typed or scanned number is not a barcode. BarcodeMessage gives the words a person sees.
var (
	ErrBarcodeEmpty  = errors.New("barcode empty")
	ErrBarcodeDigits = errors.New("barcode has a character that is not a digit")
	ErrBarcodeLength = errors.New("barcode has the wrong number of digits")
	ErrBarcodeCheck  = errors.New("barcode check digit does not match")
)

// BarcodeMessage is the sentence shown for a refused number.
func BarcodeMessage(err error) string {
	switch {
	case errors.Is(err, ErrBarcodeEmpty):
		return "Enter the number under the stripes."
	case errors.Is(err, ErrBarcodeDigits):
		return "A barcode has only digits."
	case errors.Is(err, ErrBarcodeLength):
		return "A barcode has 13 digits (12 on some American labels)."
	default:
		return "This number has a typo. Check the label again."
	}
}

// NormalizeBarcode turns what was typed or scanned into the 13 digit code it stands for. Spaces and dashes go, a 12
// digit UPC becomes the same item with a 0 in front, and the last digit must match the rest. The same rule runs in SQL
// (catalog.ean13_ok) and on the screen (barcode.ts), checked against one shared list in the tests.
func NormalizeBarcode(in string) (string, error) {
	// Any space (a scanner's Enter, a pasted non-breaking space) and dashes go, as in barcode.ts.
	code := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' {
			return -1
		}
		return r
	}, in)
	if code == "" {
		return "", ErrBarcodeEmpty
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return "", ErrBarcodeDigits
		}
	}
	if len(code) == 12 {
		code = "0" + code
	}
	if len(code) != 13 {
		return "", ErrBarcodeLength
	}
	if code[12] != CheckDigit(code[:12]) {
		return "", ErrBarcodeCheck
	}
	return code, nil
}

// CheckDigit is the EAN-13 last digit for the first 12: digits in even places count three times.
func CheckDigit(first12 string) byte {
	sum := 0
	for i := 0; i < 12; i++ {
		d := int(first12[i] - '0')
		if i%2 == 1 {
			d *= 3
		}
		sum += d
	}
	return byte('0' + (10-sum%10)%10)
}

// BarcodeKindOf is the kind a valid code is filed as.
func BarcodeKindOf(code string) string {
	if strings.HasPrefix(code, "2") {
		return BarcodeInHouse
	}
	return BarcodeGS1
}

// InHouseBarcode is the in-house code for a sequence number: 200, the number in nine digits, and the check digit.
func InHouseBarcode(n int64) (string, error) {
	if n < 1 || n > maxInHouse {
		return "", fmt.Errorf("in-house barcode number %d out of range", n)
	}
	first := fmt.Sprintf("%s%09d", inHousePrefix, n)
	return first + string(CheckDigit(first)), nil
}
