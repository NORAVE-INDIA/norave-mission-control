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
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// File is a download: its name and its bytes.
type File struct {
	Name, Type string
	Bytes      []byte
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
func (s *Service) Export(ctx context.Context, actor Actor, kind, id, format string) (File, error) {
	if err := listRef(kind, id); err != nil {
		return File{}, err
	}
	format, ok := invoicepdf.Format(format)
	if !ok {
		return File{}, &httpapi.Problem{Status: invoicepdf.FormatStatus, Code: "BAD_FORMAT", Message: invoicepdf.BadFormat}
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
		cells := make([][]string, 0, len(rows))
		for _, r := range rows {
			cells = append(cells, []string{FormatPhone(r.Phone), r.Email, r.JoinedAt.Time.In(ist).Format("2 Jan 2006, 3:04 PM"), r.FullName})
		}
		heads := []string{"Mobile number", "Email", "Joined", "Name"}
		var body []byte
		if format == "csv" {
			var buf bytes.Buffer
			w := csv.NewWriter(&buf)
			_ = w.Write(heads)
			for _, c := range cells {
				_ = w.Write(csvsafe.Row(c...))
			}
			w.Flush()
			if err := w.Error(); err != nil {
				return fmt.Errorf("write the list: %w", err)
			}
			body = buf.Bytes()
		} else {
			brand, err := site.PublishedBrand(ctx, q)
			if err != nil {
				return err
			}
			t := invoicepdf.Table{Brand: brand, Kicker: "People on a list", Title: name, MadeAt: s.now(), MadeBy: actor.Name, Rows: cells,
				Empty: "Nobody is on this list yet."}
			for i, h := range heads {
				t.Cols = append(t.Cols, invoicepdf.TableCol{Head: h, Share: []float64{1.1, 1.6, 1.2, 1.3}[i]})
			}
			if format == "md" {
				body = invoicepdf.TableMarkdown(t)
			} else if body, err = invoicepdf.RenderTable(t); err != nil {
				return fmt.Errorf("print the list: %w", err)
			}
		}
		file = File{Name: fmt.Sprintf("norave-%s-list-%s.%s", slugOf(name), s.now().In(ist).Format("2006-01-02"), format), Type: invoicepdf.Formats[format], Bytes: body}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: ActionListExported, Entity: entityPeople,
			EntityID: kind + ":" + id, After: map[string]any{"list": name, "people": len(rows), "format": format}})
	})
	return file, err
}
