package invoicepdf

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/signintech/gopdf"
)

// Formats are the file types of the three ways every download comes (owner, 6 Dec 2026): a spreadsheet, a PDF and
// Markdown. Format checks the one asked for ("" is the spreadsheet).
var Formats = map[string]string{"csv": "text/csv; charset=utf-8", "pdf": "application/pdf", "md": "text/markdown; charset=utf-8"}

// Format answers the format to use, or false for one nobody offers.
func Format(asked string) (string, bool) {
	if asked == "" {
		return "csv", true
	}
	_, ok := Formats[asked]
	return asked, ok
}

// BadFormat is the plain answer to a format nobody offers, with FormatStatus.
const BadFormat = "Choose a spreadsheet, a PDF or Markdown."

// FormatStatus is the status for BadFormat.
const FormatStatus = http.StatusBadRequest

// TableCol is one column of a table report: its heading, its share of the page's width, and whether it is a figure
// (set right).
type TableCol struct {
	Head  string
	Share float64
	Right bool
}

// Table is a list downloaded as a printed report or Markdown (orders for the CA, leads, codes, people on a list):
// the same rows as the spreadsheet, the columns that fit a page.
type Table struct {
	Brand  string // the wordmark, from Brand and site (NORAVÉ)
	Kicker string // the small capitals over the title, "Orders"
	Title  string // "1 Dec 2026 to 6 Dec 2026"
	MadeAt time.Time
	MadeBy string
	Cols   []TableCol
	Rows   [][]string
	// Empty is said when there are no rows; Note is a line under the title.
	Empty, Note string
}

// RenderTable prints the table in the invoice's hand: the lockup, the title in the display face, the rows under a
// heading row that comes back on every page, and the wordmark, title and page number at every foot.
func RenderTable(t Table) ([]byte, error) {
	name := t.Kicker + ", " + t.Title
	p, err := newReport(t.Brand, name, t.Kicker, t.MadeAt)
	if err != nil {
		return nil, err
	}
	p.y = margin
	p.header()
	p.label(margin, p.y, contentW/2, t.Kicker, gopdf.Left)
	p.font(sans, 7.5, 0, muted)
	p.text(margin+contentW/2, p.y-1, contentW/2, "Prepared "+t.MadeAt.In(ist).Format("2 Jan 2006, 3:04 PM"), gopdf.Right)
	if t.MadeBy != "" {
		p.text(margin+contentW/2, p.y+10, contentW/2, "by "+t.MadeBy, gopdf.Right)
	}
	p.y += 14
	p.font(serif, 22, 0.2, ink)
	p.text(margin, p.y, contentW, t.Title, gopdf.Left)
	p.y += 34
	if t.Note != "" {
		p.font(sans, 8, 0, muted)
		p.y += p.block(margin, p.y, contentW, t.Note, gopdf.Left) + 8
	}
	p.font(sans, 8, 0, muted)
	rows := "rows"
	if len(t.Rows) == 1 {
		rows = "row"
	}
	p.text(margin, p.y, contentW, fmt.Sprintf("%d %s", len(t.Rows), rows), gopdf.Left)
	p.y += 16
	widths := colWidths(t.Cols)
	head := func() {
		x := margin
		for i, c := range t.Cols {
			p.label(x, p.y, widths[i]-pad, c.Head, alignOf(c))
			x += widths[i]
		}
		p.y += 12
		p.rule(p.y, 0.4, true)
		p.y += 6
	}
	head()
	if len(t.Rows) == 0 {
		p.font(serif, 11, 0, muted)
		p.text(margin, p.y+10, contentW, t.Empty, gopdf.Center)
	}
	for _, row := range t.Rows {
		if p.reportRoom(14, name) {
			head()
		}
		x := margin
		for i, c := range t.Cols {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			tone := ink
			if i == 0 {
				tone = muted
			}
			p.font(sans, 7.5, 0, tone)
			p.text(x, p.y, widths[i]-pad, p.fit(cell, widths[i]-pad), alignOf(c))
			x += widths[i]
		}
		p.y += 14
	}
	p.footers(name)
	if p.err != nil {
		return nil, fmt.Errorf("invoicepdf: %w", p.err)
	}
	out, err := p.pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("invoicepdf: write: %w", err)
	}
	return out, nil
}

func alignOf(c TableCol) int {
	if c.Right {
		return gopdf.Right
	}
	return gopdf.Left
}

// colWidths shares the page's width by each column's share.
func colWidths(cols []TableCol) []float64 {
	var total float64
	for _, c := range cols {
		total += c.Share
	}
	out := make([]float64, len(cols))
	for i, c := range cols {
		out[i] = contentW * c.Share / total
	}
	return out
}

// TableMarkdown is the same table as Markdown text: a title, the line under it, and a table whose cells never break it.
func TableMarkdown(t Table) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s %s, %s\n\n", mdCell(t.Brand), strings.ToLower(t.Kicker), mdCell(t.Title))
	fmt.Fprintf(&b, "Prepared %s by %s.\n\n", t.MadeAt.In(ist).Format("2 Jan 2006, 3:04 PM"), mdCell(t.MadeBy))
	if t.Note != "" {
		b.WriteString(mdCell(t.Note) + "\n\n")
	}
	if len(t.Rows) == 0 {
		b.WriteString(mdCell(t.Empty) + "\n")
		return []byte(b.String())
	}
	heads, lines := make([]string, len(t.Cols)), make([]string, len(t.Cols))
	for i, c := range t.Cols {
		heads[i], lines[i] = mdCell(c.Head), "---"
		if c.Right {
			lines[i] = "---:"
		}
	}
	b.WriteString("| " + strings.Join(heads, " | ") + " |\n|" + strings.Join(lines, "|") + "|\n")
	for _, row := range t.Rows {
		cells := make([]string, len(t.Cols))
		for i := range t.Cols {
			if i < len(row) {
				cells[i] = mdCell(row[i])
			}
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	return []byte(b.String())
}

// mdCell keeps text inside its table cell: a pipe is escaped, a line break becomes a space.
func mdCell(s string) string {
	return strings.NewReplacer("|", "\\|", "\r", " ", "\n", " ").Replace(s)
}
