package catalog

import (
	"strconv"
	"strings"
)

// FormatRupees writes paise as people read money: ₹499, ₹1,299.50, ₹10,00,000.
// Whole rupees show no decimals.
func FormatRupees(paise int64) string {
	sign := ""
	if paise < 0 {
		sign, paise = "-", -paise
	}
	rupees, rest := paise/100, paise%100
	out := sign + "₹" + groupIndian(strconv.FormatInt(rupees, 10))
	if rest != 0 {
		out += "." + twoDigits(rest)
	}
	return out
}

func twoDigits(n int64) string {
	if n < 10 {
		return "0" + strconv.FormatInt(n, 10)
	}
	return strconv.FormatInt(n, 10)
}

// groupIndian puts commas the Indian way: the last three digits, then pairs.
func groupIndian(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}

// ParseRupees reads text like "499", "₹1,299.50" or "1299.5" into paise. It refuses more than two
// decimals, negative numbers and anything that is not a number.
func ParseRupees(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	// the ₹ sign is what we show; "Rs" is still understood when typed
	for _, p := range []string{"₹", "Rs.", "Rs", "rs.", "rs"} {
		if strings.HasPrefix(s, p) {
			s = strings.TrimSpace(strings.TrimPrefix(s, p))
			break
		}
	}
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" && !hasDot {
		return 0, false
	}
	if whole == "" {
		whole = "0"
	}
	if hasDot && (frac == "" || len(frac) > 2) {
		return 0, false
	}
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, false
			}
		}
	}
	rupees, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || rupees > MaxPriceInPaise/100 {
		return 0, false
	}
	if len(frac) == 1 {
		frac += "0"
	}
	var rest int64
	if frac != "" {
		rest, _ = strconv.ParseInt(frac, 10, 64)
	}
	if paise := rupees*100 + rest; paise <= MaxPriceInPaise {
		return paise, true
	}
	return 0, false
}
