package campaigns

// The download of a campaign's people, for sending WhatsApp by hand until its account opens (15d, moved from 15c):
// every person on the campaign with their number, email and name in full, as a spreadsheet, a PDF or Markdown, like
// every download. Owners and admins (people.manage), behind a fresh code; the audit row holds the count, never a
// number or an address.

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/people"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// File is a download: its name, its type and its bytes.
type File struct {
	Name, Type string
	Bytes      []byte
}

var notFileWord = regexp.MustCompile(`[^a-z0-9]+`)

// ExportPeople is the download of every person on a campaign, newest first.
func (s *Service) ExportPeople(ctx context.Context, a Actor, id, format string) (File, error) {
	if !s.mayManage(a) {
		return File{}, forbidden(noManage)
	}
	format, ok := invoicepdf.Format(format)
	if !ok {
		return File{}, problem(invoicepdf.FormatStatus, "BAD_FORMAT", invoicepdf.BadFormat, nil)
	}
	var file File
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		c, err := readLive(ctx, q, id)
		if err != nil {
			return err
		}
		rows, err := q.CampaignPeopleList(ctx, dbq.CampaignPeopleListParams{CampaignID: id, PageSize: MaxPeople})
		if err != nil {
			return fmt.Errorf("read campaign people: %w", err)
		}
		heads := []string{"Mobile number", "Email", "Name", "From"}
		cells := make([][]string, 0, len(rows))
		for _, r := range rows {
			cells = append(cells, []string{people.FormatPhone(r.Phone), r.Email, r.FullName, r.SourceLabel})
		}
		var body []byte
		if format == "csv" {
			var buf bytes.Buffer
			w := csv.NewWriter(&buf)
			_ = w.Write(heads)
			for _, row := range cells {
				_ = w.Write(csvsafe.Row(row...))
			}
			w.Flush()
			if err := w.Error(); err != nil {
				return fmt.Errorf("write campaign people: %w", err)
			}
			body = buf.Bytes()
		} else {
			brand, err := site.PublishedBrand(ctx, q)
			if err != nil {
				return err
			}
			t := invoicepdf.Table{Brand: brand, Kicker: "People on a campaign", Title: c.Title, MadeAt: s.now(), MadeBy: a.Name, Rows: cells,
				Empty: "Nobody is on this campaign yet."}
			for i, h := range heads {
				t.Cols = append(t.Cols, invoicepdf.TableCol{Head: h, Share: []float64{1.1, 1.6, 1.3, 1.2}[i]})
			}
			if format == "md" {
				body = invoicepdf.TableMarkdown(t)
			} else if body, err = invoicepdf.RenderTable(t); err != nil {
				return fmt.Errorf("print campaign people: %w", err)
			}
		}
		slug := strings.Trim(notFileWord.ReplaceAllString(c.Code, "-"), "-")
		file = File{Name: fmt.Sprintf("norave-campaign-%s-%s.%s", slug, s.now().In(gst.IST).Format("2006-01-02"), format),
			Type: invoicepdf.Formats[format], Bytes: body}
		return record(ctx, q, a, audit.ActionCampaignPeopleExported, id, nil, map[string]any{"title": c.Title, "people": len(rows), "format": format})
	})
	return file, err
}

// writeFile sends a download behind sign in, never cached.
func writeFile(w http.ResponseWriter, f File) {
	w.Header().Set("Content-Type", f.Type)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", f.Name))
	w.Header().Set("Content-Length", fmt.Sprint(len(f.Bytes)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(f.Bytes)
}
