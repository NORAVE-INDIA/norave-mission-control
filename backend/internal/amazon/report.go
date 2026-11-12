package amazon

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// MaxReportBytes is the largest report accepted (a few thousand listings are well under 1 MB).
const MaxReportBytes = 5 << 20

// maxReportRows stops a wrong file from running for long.
const maxReportRows = 20000

// columns is the one table of report headers we read: each of our names with the headers Amazon or a person
// may use for it. Headers are compared lower case with spaces and underscores read as dashes. Only "sku" is
// required; a column that is missing simply leaves that line out of the comparison.
var columns = map[string][]string{
	"sku":        {"seller-sku", "sku", "merchant-sku"},
	"asin":       {"asin1", "asin", "product-id"},
	"title":      {"item-name", "title", "product-name"},
	"price":      {"price", "your-price", "our-price", "standard-price"},
	"quantity":   {"quantity", "available", "qty"},
	"status":     {"status", "listing-status"},
	"mrp":        {"maximum-retail-price", "mrp", "list-price"},
	"sale_price": {"sale-price", "discounted-price"},
	"sale_start": {"sale-start-date", "sale-from-date"},
	"sale_end":   {"sale-end-date", "sale-through-date"},
}

// ErrReport is a report we cannot read; its message is safe to show.
type ErrReport struct{ Msg string }

func (e ErrReport) Error() string { return e.Msg }

// ParseReport reads a Seller Central listings report (tab separated, like "All Listings Report") or a comma
// separated file with the same headers. It returns the listings by SKU.
func ParseReport(r io.Reader) (map[string]Listing, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxReportBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read report: %w", err)
	}
	if len(data) > MaxReportBytes {
		return nil, ErrReport{"The file is larger than 5 MB. Download the listings report again or split it."}
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	first, _, _ := bytes.Cut(data, []byte("\n"))
	rd := csv.NewReader(bufio.NewReader(bytes.NewReader(data)))
	rd.Comma, rd.LazyQuotes, rd.FieldsPerRecord, rd.ReuseRecord = ',', true, -1, false
	if bytes.Contains(first, []byte("\t")) {
		rd.Comma = '\t'
	}
	header, err := rd.Read()
	if err != nil {
		return nil, ErrReport{"The file is empty or not a listings report."}
	}
	at := locate(header)
	if _, ok := at["sku"]; !ok {
		return nil, ErrReport{`The file has no "seller-sku" column. Upload the "All Listings Report" from Seller Central, Inventory, Inventory Reports.`}
	}
	_, saleCol := at["sale_price"]
	out := map[string]Listing{}
	for row := 2; ; row++ {
		rec, err := rd.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, ErrReport{fmt.Sprintf("Line %d could not be read.", row)}
		}
		if row > maxReportRows+1 {
			return nil, ErrReport{fmt.Sprintf("The file has more than %d listings.", maxReportRows)}
		}
		get := func(k string) string {
			i, ok := at[k]
			if !ok || i >= len(rec) {
				return ""
			}
			return strings.TrimSpace(rec[i])
		}
		l := Listing{SKU: get("sku"), ASIN: get("asin"), Title: get("title"), SaleKnown: saleCol}
		if l.SKU == "" {
			continue
		}
		if p, ok := rupees(get("price")); ok {
			l.OurPrice = &p
		}
		if p, ok := rupees(get("mrp")); ok {
			l.MRP = &p
		}
		if q, err := strconv.Atoi(get("quantity")); err == nil && q >= 0 {
			l.Quantity = &q
		}
		if st := strings.ToLower(get("status")); st != "" {
			l.Listed = ptr(st == "active")
		}
		if p, ok := rupees(get("sale_price")); ok {
			l.Sale = &Sale{PricePaise: p, Start: reportDate(get("sale_start")), End: reportDate(get("sale_end"))}
		}
		out[l.SKU] = l
	}
	return out, nil
}

// locate maps our column names to their index in the header.
func locate(header []string) map[string]int {
	at := map[string]int{}
	for i, h := range header {
		h = strings.NewReplacer(" ", "-", "_", "-").Replace(strings.ToLower(strings.TrimSpace(h)))
		for name, aliases := range columns {
			for _, a := range aliases {
				if h == a {
					if _, seen := at[name]; !seen {
						at[name] = i
					}
				}
			}
		}
	}
	return at
}

// rupees reads a report price like "1499.00" or "1,499". Empty or zero is "not given".
func rupees(s string) (int64, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "₹"))
	if s == "" {
		return 0, false
	}
	if whole, frac, ok := strings.Cut(s, "."); ok && len(frac) > 2 && strings.Trim(frac[2:], "0") == "" {
		s = whole + "." + frac[:2]
	}
	p, ok := catalog.ParseRupees(s)
	return p, ok && p > 0
}

// reportDate reads the dates Seller Central writes: 2026-11-20, 20/11/2026 or a full timestamp.
func reportDate(s string) *time.Time {
	for _, layout := range []string{"2006-01-02", "02/01/2006", time.RFC3339, "2006-01-02 15:04:05 MST", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, ist); err == nil {
			return &t
		}
	}
	return nil
}
