package leads

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// A CSV from the Google Maps scraper (or any sheet with a name column) becomes places to save.

const (
	// MaxCSVBytes is the most a CSV may be.
	MaxCSVBytes = 5 << 20
	// MaxCSVRows is the most rows one import takes.
	MaxCSVRows = 2000
)

// ErrCSV says what is wrong with a file, in a sentence.
type ErrCSV struct{ Msg string }

func (e ErrCSV) Error() string { return e.Msg }

// columns maps the headers we read to the names sheets and the scraper use for them.
var columns = map[string][]string{
	"name":     {"title", "name", "business_name", "business"},
	"category": {"category", "type", "categories"},
	"phone":    {"phone", "phone_number", "mobile", "contact"},
	"website":  {"website", "site", "web", "url"},
	"address":  {"address", "complete_address", "formatted_address", "full_address"},
	"city":     {"city", "town"},
	"maps_url": {"link", "maps_url", "google_maps_url", "maps_link", "google_maps"},
	"place_id": {"place_id", "placeid"},
	"rating":   {"review_rating", "rating", "stars"},
	"reviews":  {"review_count", "reviews", "reviews_count", "user_ratings_total"},
}

// ParseCSV reads the file into places. The first row names the columns; a name column is required.
func ParseCSV(r io.Reader) ([]Place, error) {
	br := bufio.NewReader(io.LimitReader(r, MaxCSVBytes+1))
	head, _ := br.Peek(3)
	if string(head) == "\xef\xbb\xbf" {
		_, _ = br.Discard(3)
	}
	line, _ := br.Peek(4096)
	cr := csv.NewReader(br)
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	if strings.Count(string(line), "\t") > strings.Count(string(line), ",") {
		cr.Comma = '\t'
	}
	header, err := cr.Read()
	if err != nil {
		return nil, ErrCSV{"The file is empty or not a CSV."}
	}
	idx := map[string]int{}
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(h))
		for key, names := range columns {
			if _, taken := idx[key]; taken {
				continue
			}
			for _, n := range names {
				if h == n {
					idx[key] = i
				}
			}
		}
	}
	if _, ok := idx["name"]; !ok {
		return nil, ErrCSV{"The file needs a name column (title or name)."}
	}
	cell := func(row []string, key string) string {
		i, ok := idx[key]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	var out []Place
	total := 0
	for {
		row, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, ErrCSV{fmt.Sprintf("Row %d could not be read.", total+2)}
		}
		total++
		if total > MaxCSVRows {
			return nil, ErrCSV{fmt.Sprintf("The file has more than %d rows. Split it and import the parts.", MaxCSVRows)}
		}
		name := cell(row, "name")
		if name == "" {
			continue
		}
		p := Place{
			Name: cut(name, 200), Category: cut(cell(row, "category"), 120), Phone: cut(cell(row, "phone"), 40),
			Website: cut(cell(row, "website"), 500), Address: cut(cell(row, "address"), 500), City: cut(cell(row, "city"), 120),
			MapsURL: cut(cell(row, "maps_url"), 500), PlaceID: cut(cell(row, "place_id"), 300),
		}
		if p.City == "" {
			p.City = cityOf(p.Address)
		}
		if v, err := strconv.ParseFloat(cell(row, "rating"), 64); err == nil && v >= 0 && v <= 5 {
			p.Rating = &v
		}
		if n, err := strconv.Atoi(strings.ReplaceAll(cell(row, "reviews"), ",", "")); err == nil && n >= 0 {
			p.Reviews = &n
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, ErrCSV{"No rows with a name were found in the file."}
	}
	return out, nil
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
