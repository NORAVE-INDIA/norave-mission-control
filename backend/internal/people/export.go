package people

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// File is a download: its name and its bytes.
type File struct {
	Name  string
	Bytes []byte
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugOf makes a name safe for a file name.
func slugOf(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s == "" {
		return "list"
	}
	if len(s) > 60 {
		s = s[:60]
	}
	return s
}

// safeCell stops a spreadsheet from running a cell that starts like a formula. A formula can start with = + - @,
// and a spreadsheet skips leading spaces and line breaks before it looks, so those are looked past too.
func safeCell(v string) string {
	if v == "" {
		return v
	}
	if strings.ContainsRune("\t\r\n", rune(v[0])) {
		return "'" + v
	}
	if t := strings.TrimLeft(v, " \v\f"); t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + v
	}
	return v
}

// safeRow makes every cell of one row safe. Every cell of the download goes through here.
func safeRow(cells ...string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = safeCell(c)
	}
	return out
}

// Export is the download of one list: number, email and when they joined (IST, 12 hour), only people who agreed to
// be contacted. The audit row holds the list name and how many people, never a number or email.
func (s *Service) Export(ctx context.Context, actor Actor, kind, id string) (File, error) {
	if err := listRef(kind, id); err != nil {
		return File{}, err
	}
	var file File
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		name, err := s.listName(ctx, q, kind, id)
		if err != nil {
			return err
		}
		rows, err := q.PeopleListExport(ctx, dbq.PeopleListExportParams{Kind: kind, ID: id})
		if err != nil {
			return fmt.Errorf("read the list to download: %w", err)
		}
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write([]string{"Mobile number", "Email", "Joined"})
		for _, r := range rows {
			_ = w.Write(safeRow(FormatPhone(r.Phone), r.Email, r.JoinedAt.Time.In(ist).Format("2 Jan 2006, 3:04 PM")))
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return fmt.Errorf("write the list: %w", err)
		}
		file = File{Name: fmt.Sprintf("norave-%s-list-%s.csv", slugOf(name), s.now().In(ist).Format("2006-01-02")), Bytes: buf.Bytes()}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: ActionListExported, Entity: entityPeople,
			EntityID: kind + ":" + id, After: map[string]any{"list": name, "people": len(rows)}})
	})
	return file, err
}
