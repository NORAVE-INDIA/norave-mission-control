package people

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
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

// Export is the download of one list: number, email, when they joined and, last, the name (for accounts, S8b-4) (IST, 12 hour), only people who agreed to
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
		var rows []dbq.PeopleListExportRow
		if isBatch(kind, id) {
			all, err := q.PeopleBatchExport(ctx)
			if err != nil {
				return fmt.Errorf("read the every new batch list to download: %w", err)
			}
			for _, r := range all {
				rows = append(rows, dbq.PeopleListExportRow{FullName: r.FullName, Phone: r.Phone, Email: r.Email, JoinedAt: pgtype.Timestamptz{Time: r.JoinedAt, Valid: true}})
			}
		} else if rows, err = q.PeopleListExport(ctx, dbq.PeopleListExportParams{Kind: kind, ID: id}); err != nil {
			return fmt.Errorf("read the list to download: %w", err)
		}
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write([]string{"Mobile number", "Email", "Joined", "Name"})
		for _, r := range rows {
			_ = w.Write(csvsafe.Row(FormatPhone(r.Phone), r.Email, r.JoinedAt.Time.In(ist).Format("2 Jan 2006, 3:04 PM"), r.FullName))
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
