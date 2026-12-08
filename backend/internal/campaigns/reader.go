package campaigns

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Import people from a file (Phase 15, step 15c). Read by plain code, never AI: emails by their usual shape, phone
// numbers made into +91 and ten digits (or kept as written with + and 8 to 15 digits), names from a name column, a
// contact's FN or the words left on a line. Plan: PHASE-15-CAMPAIGNS-PLAN.md section 10.2.

// Limits of a file.
const (
	// MaxFileBytes leaves room inside the 1 MB request limit for the rest of the upload.
	MaxFileBytes = 1<<20 - 64<<10
	MaxFileRows  = 5000
	// maxUnreadShown is how many unread lines come back with their text; the count is always whole.
	maxUnreadShown = 200
	maxName        = 120
	maxEmail       = 254
)

// Found is one person read from a file. Line is the line (or entry) they were first seen on.
type Found struct {
	Email string `json:"email,omitempty"`
	Phone string `json:"phone,omitempty"`
	Name  string `json:"name,omitempty"`
	Line  int    `json:"line"`
}

// Unread is a line that looked like it held a contact but gave none.
type Unread struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Read is what a file held.
type Read struct {
	People      []Found
	Unread      []Unread
	UnreadTotal int
	// Joined is how many sightings were joined into a person seen before (the same email or number).
	Joined int
	// Rows is how many rows, lines or contacts the file has.
	Rows int
}

// FileError says what is wrong with a file, in a sentence for the person.
type FileError struct{ Msg string }

func (e FileError) Error() string { return e.Msg }

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`)
	// A run that may be a phone number: digits with spaces, dashes, dots or brackets between them.
	phoneRe   = regexp.MustCompile(`\+?\d[\d\s\-().]{5,}\d`)
	listMark  = regexp.MustCompile(`^\s*(?:[-*+•#>]+|\d+[.)])\s+`)
	nameSplit = regexp.MustCompile(`[|,;:\t]+`)
)

// phoneOf makes a written number into +91 and ten digits, or + and 8 to 15 digits when it starts with another +.
// Anything else gives "".
func phoneOf(s string) string {
	s = strings.TrimSpace(s)
	var d strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			d.WriteRune(r)
		}
	}
	digits := d.String()
	if strings.HasPrefix(s, "+") {
		if len(digits) < 8 || len(digits) > 15 {
			return ""
		}
		return "+" + digits
	}
	switch {
	case len(digits) == 14 && strings.HasPrefix(digits, "0091"):
		digits = digits[4:]
	case len(digits) == 12 && strings.HasPrefix(digits, "91"):
		digits = digits[2:]
	case len(digits) == 11 && strings.HasPrefix(digits, "0"):
		digits = digits[1:]
	}
	if len(digits) != 10 || digits[0] < '6' {
		return ""
	}
	return "+91" + digits
}

func emailOf(s string) string {
	e := strings.ToLower(strings.TrimRight(s, "."))
	if len(e) > maxEmail {
		return ""
	}
	return e
}

// cut trims a name or an unread line to at most maxName letters.
func cut(s string) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= maxName {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:maxName]))
}

// contacts are the emails and phone numbers in a piece of text, and whether it held something that looked like one.
type contacts struct {
	emails, phones []string
	tried          bool
	rest           string // the text with the contacts taken out
}

func contactsIn(text string) contacts {
	var c contacts
	if strings.Contains(text, "@") {
		c.tried = true
	}
	rest := emailRe.ReplaceAllStringFunc(text, func(m string) string {
		if e := emailOf(m); e != "" && !slices.Contains(c.emails, e) {
			c.emails = append(c.emails, e)
		}
		return " "
	})
	rest = phoneRe.ReplaceAllStringFunc(rest, func(m string) string {
		digits := 0
		for _, r := range m {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits >= 7 {
			c.tried = true
		}
		if p := phoneOf(m); p != "" {
			if !slices.Contains(c.phones, p) {
				c.phones = append(c.phones, p)
			}
			return " "
		}
		return m
	})
	c.rest = rest
	return c
}

// nameIn is the name left on a line once its contacts are out: one to four words of letters, or "".
func nameIn(rest string) string {
	rest = listMark.ReplaceAllString(rest, "")
	rest = nameSplit.ReplaceAllString(rest, " ")
	words := strings.Fields(rest)
	if len(words) == 0 || len(words) > 4 {
		return ""
	}
	for _, w := range words {
		hasLetter := false
		for _, r := range w {
			switch {
			case unicode.IsLetter(r):
				hasLetter = true
			case r == '\'' || r == '.' || r == '-':
			default:
				return ""
			}
		}
		if !hasLetter {
			return ""
		}
	}
	return cut(strings.Join(words, " "))
}

// book joins sightings of the same person: the same email or the same number.
type book struct {
	people  []Found
	gone    []bool
	byEmail map[string]int
	byPhone map[string]int
	joined  int
	unread  []Unread
	total   int
}

func newBook() *book { return &book{byEmail: map[string]int{}, byPhone: map[string]int{}} }

func (b *book) miss(line int, text string) {
	b.total++
	if len(b.unread) < maxUnreadShown {
		b.unread = append(b.unread, Unread{Line: line, Text: cut(text)})
	}
}

func (b *book) lookup(m map[string]int, key string) int {
	if key == "" {
		return -1
	}
	if i, ok := m[key]; ok {
		return i
	}
	return -1
}

// fold fills what the person at i lacks from f; what they already have stays.
func (b *book) fold(i int, f Found) {
	p := &b.people[i]
	if p.Email == "" {
		p.Email = f.Email
	}
	if p.Phone == "" {
		p.Phone = f.Phone
	}
	if p.Name == "" {
		p.Name = f.Name
	}
}

// point makes every email and number of a person lead to slot i.
func (b *book) point(i int, f Found) {
	if f.Email != "" {
		b.byEmail[f.Email] = i
	}
	if f.Phone != "" {
		b.byPhone[f.Phone] = i
	}
}

// add keeps a sighting: a new person, or joined into the person already seen with its email or number. When one
// sighting holds the email of one person and the number of another, the two are joined into the first seen.
func (b *book) add(f Found) {
	if f.Email == "" && f.Phone == "" {
		return
	}
	at := -1
	for _, i := range []int{b.lookup(b.byEmail, f.Email), b.lookup(b.byPhone, f.Phone)} {
		switch {
		case i < 0 || i == at:
		case at < 0:
			at = i
		default:
			first, other := min(at, i), max(at, i)
			b.fold(first, b.people[other])
			b.gone[other] = true
			b.point(first, b.people[other])
			b.joined++
			at = first
		}
	}
	if at < 0 {
		b.people = append(b.people, f)
		b.gone = append(b.gone, false)
		at = len(b.people) - 1
	} else {
		b.fold(at, f)
		b.joined++
	}
	b.point(at, b.people[at])
	b.point(at, f)
}

// sighting turns what one line held into people: one person when it has at most one email and one number (named),
// otherwise each email and number on its own (no name, since it is not clear whose it is).
func (b *book) sighting(line int, c contacts, name, raw string) {
	if len(c.emails) == 0 && len(c.phones) == 0 {
		if c.tried {
			b.miss(line, raw)
		}
		return
	}
	if len(c.emails) <= 1 && len(c.phones) <= 1 {
		f := Found{Name: name, Line: line}
		if len(c.emails) == 1 {
			f.Email = c.emails[0]
		}
		if len(c.phones) == 1 {
			f.Phone = c.phones[0]
		}
		b.add(f)
		return
	}
	for _, e := range c.emails {
		b.add(Found{Email: e, Line: line})
	}
	for _, p := range c.phones {
		b.add(Found{Phone: p, Line: line})
	}
}

func (b *book) result(rows int) Read {
	out := Read{Unread: b.unread, UnreadTotal: b.total, Joined: b.joined, Rows: rows, People: []Found{}}
	if out.Unread == nil {
		out.Unread = []Unread{}
	}
	for i, p := range b.people {
		if !b.gone[i] {
			out.People = append(out.People, p)
		}
	}
	return out
}

var errTooManyRows = FileError{"The file has more than 5,000 rows. Split it and import the parts."}

// ReadPeople reads the people in a file. name is the file's name, used only to tell its kind.
func ReadPeople(name string, b []byte) (Read, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	ext := strings.ToLower(path.Ext(name))
	switch {
	case ext == ".xlsx" || ext == ".xls" || ext == ".numbers" || ext == ".ods" ||
		bytes.HasPrefix(b, []byte("PK\x03\x04")) || bytes.HasPrefix(b, []byte("\xd0\xcf\x11\xe0")):
		return Read{}, FileError{"Save the sheet as CSV first, then import that file."}
	case len(bytes.TrimSpace(b)) == 0:
		return Read{}, FileError{"The file is empty."}
	case len(b) > MaxFileBytes:
		return Read{}, FileError{"The file is too big. Split it and import the parts."}
	case !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0:
		return Read{}, FileError{"This file is not text. Use a CSV, text, Markdown, contacts (VCF) or JSON file."}
	}
	head := bytes.TrimSpace(b)
	switch {
	case ext == ".vcf" || bytes.HasPrefix(bytes.ToUpper(head), []byte("BEGIN:VCARD")):
		return readVCF(b)
	case ext == ".json" || (ext != ".csv" && ext != ".tsv" && (head[0] == '{' || head[0] == '[')):
		return readJSON(b)
	case ext == ".csv" || ext == ".tsv":
		return readCSV(b, ext == ".tsv")
	}
	return readLines(b)
}

func readLines(b []byte) (Read, error) {
	bk := newBook()
	rows := 0
	for i, line := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if rows++; rows > MaxFileRows {
			return Read{}, errTooManyRows
		}
		c := contactsIn(line)
		bk.sighting(i+1, c, nameIn(c.rest), line)
	}
	return bk.result(rows), nil
}

// Column names: what a column called this holds.
var (
	nameCols  = []string{"name", "full name", "fullname", "contact name", "customer name", "display name"}
	firstCols = []string{"first name", "firstname", "given name"}
	lastCols  = []string{"last name", "lastname", "surname", "family name"}
)

func colName(h string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(strings.ToLower(h))), " ")
}

func readCSV(b []byte, tabs bool) (Read, error) {
	cr := csv.NewReader(bytes.NewReader(b))
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	first := string(b[:min(len(b), 4096)])
	if tabs || strings.Count(first, "\t") > strings.Count(first, ",") {
		cr.Comma = '\t'
	} else if strings.Count(first, ";") > strings.Count(first, ",") {
		cr.Comma = ';'
	}
	bk := newBook()
	nameAt, firstAt, lastAt := -1, -1, -1
	rows := 0
	for n := 0; ; n++ {
		row, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line, _ := cr.FieldPos(0)
		if err != nil {
			return Read{}, FileError{fmt.Sprintf("Line %d of the file could not be read. Check its quotes, or save the sheet as CSV again.", line)}
		}
		c := contactsIn(strings.Join(row, "   "))
		if n == 0 && len(c.emails) == 0 && len(c.phones) == 0 {
			// A first row without a contact names the columns.
			for i, h := range row {
				switch h = colName(h); {
				case slices.Contains(nameCols, h) && nameAt < 0:
					nameAt = i
				case slices.Contains(firstCols, h) && firstAt < 0:
					firstAt = i
				case slices.Contains(lastCols, h) && lastAt < 0:
					lastAt = i
				}
			}
			continue
		}
		if rows++; rows > MaxFileRows {
			return Read{}, errTooManyRows
		}
		cell := func(i int) string {
			if i < 0 || i >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[i])
		}
		// In a sheet every filled row is meant to be a person, so one with no contact is shown as unread.
		c.tried = c.tried || strings.TrimSpace(strings.Join(row, "")) != ""
		name := cell(nameAt)
		if name == "" {
			name = strings.TrimSpace(cell(firstAt) + " " + cell(lastAt))
		}
		if strings.Contains(name, "@") || len(contactsIn(name).phones) > 0 {
			name = ""
		}
		bk.sighting(line, c, cut(name), strings.Join(row, ", "))
	}
	return bk.result(rows), nil
}

func readVCF(b []byte) (Read, error) {
	bk := newBook()
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		// A line that starts with a space or tab goes on the line before (a folded line); the numbering stays.
		if len(lines) > 0 && (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) {
			for j := len(lines) - 1; j >= 0; j-- {
				if lines[j] != "" {
					lines[j] += l[1:]
					break
				}
			}
			lines = append(lines, "")
			continue
		}
		lines = append(lines, l)
	}
	var (
		start, rows   int
		fn, n         string
		emails, tels  []string
		inCard, tried bool
	)
	for i, l := range lines {
		key, value, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		prop := strings.ToUpper(strings.TrimSpace(key))
		if j := strings.IndexByte(prop, ';'); j >= 0 {
			prop = prop[:j]
		}
		if k := strings.LastIndexByte(prop, '.'); k >= 0 { // item1.TEL
			prop = prop[k+1:]
		}
		value = strings.TrimSpace(value)
		switch prop {
		case "BEGIN":
			start, fn, n, emails, tels, inCard, tried = i+1, "", "", nil, nil, true, false
		case "FN":
			fn = value
		case "N":
			if family, given, ok := strings.Cut(value, ";"); ok {
				given, _, _ = strings.Cut(given, ";")
				n = strings.TrimSpace(given + " " + family)
			} else {
				n = value
			}
		case "EMAIL":
			tried = true
			if m := emailRe.FindString(value); m != "" {
				if e := emailOf(m); e != "" {
					emails = append(emails, e)
				}
			}
		case "TEL":
			tried = true
			if p := phoneOf(strings.TrimPrefix(strings.TrimPrefix(value, "tel:"), "TEL:")); p != "" {
				tels = append(tels, p)
			}
		case "END":
			if !inCard {
				continue
			}
			inCard = false
			if rows++; rows > MaxFileRows {
				return Read{}, errTooManyRows
			}
			name := fn
			if name == "" {
				name = n
			}
			f := Found{Name: cut(name), Line: start}
			if len(emails) > 0 {
				f.Email = emails[0]
			}
			if len(tels) > 0 {
				f.Phone = tels[0]
			}
			if f.Email == "" && f.Phone == "" {
				if tried {
					bk.miss(start, strings.TrimSpace(name+" (no email or mobile number that could be read)"))
				}
				continue
			}
			bk.add(f)
		}
	}
	return bk.result(rows), nil
}

// The keys of a JSON entry that hold its name, with case, spaces, dashes and underscores taken out.
var (
	jsonName  = []string{"name", "fullname", "displayname", "contactname", "customername"}
	jsonFirst = []string{"firstname", "givenname"}
	jsonLast  = []string{"lastname", "surname", "familyname"}
)

// readJSON takes every object that holds an email or a number as one entry, in the order they come.
func readJSON(b []byte) (Read, error) {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return Read{}, FileError{"This JSON file could not be read. Check that it is whole."}
	}
	bk := newBook()
	entry := 0
	var walk func(v any) error
	walk = func(v any) error {
		switch t := v.(type) {
		case []any:
			for _, x := range t {
				if err := walk(x); err != nil {
					return err
				}
			}
		case map[string]any:
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			var text []string
			var name, first, last string
			for _, k := range keys {
				var s string
				switch x := t[k].(type) {
				case string:
					s = x
				case float64:
					s = fmt.Sprintf("%.0f", x)
				default:
					continue
				}
				switch key := strings.NewReplacer("_", "", "-", "", " ", "").Replace(strings.ToLower(k)); {
				case slices.Contains(jsonName, key):
					name = s
				case slices.Contains(jsonFirst, key):
					first = s
				case slices.Contains(jsonLast, key):
					last = s
				default:
					text = append(text, s)
				}
			}
			c := contactsIn(strings.Join(text, "   "))
			if len(c.emails) == 0 && len(c.phones) == 0 {
				for _, k := range keys {
					if err := walk(t[k]); err != nil {
						return err
					}
				}
				return nil
			}
			if entry++; entry > MaxFileRows {
				return errTooManyRows
			}
			if name == "" {
				name = strings.TrimSpace(first + " " + last)
			}
			bk.sighting(entry, c, cut(name), "")
		}
		return nil
	}
	if err := walk(v); err != nil {
		return Read{}, err
	}
	return bk.result(entry), nil
}
