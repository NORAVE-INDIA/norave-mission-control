package returns

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Service reads a month's papers.
type Service struct {
	q   *dbq.Queries
	now func() time.Time
}

// NewService builds the service on the database.
func NewService(d dbq.DBTX, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{q: dbq.New(d), now: now}
}

var ist = time.FixedZone("IST", 5*60*60+30*60)

// monthOf reads "2026-12": from 2025 to this month in IST.
func (s *Service) monthOf(v string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01", v, ist)
	now := s.now().In(ist)
	if err != nil || t.Year() < 2025 || t.After(now) {
		return time.Time{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please choose a month.",
			Fields: map[string]string{"month": "Choose a month up to this one."}}
	}
	return t, nil
}

// Month is the return for one month.
func (s *Service) Month(ctx context.Context, month string) (Report, error) {
	from, err := s.monthOf(month)
	if err != nil {
		return Report{}, err
	}
	day := func(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }
	f, to := day(from), day(from.AddDate(0, 1, 0))

	rows, err := s.q.GstReturnLines(ctx, dbq.GstReturnLinesParams{FromDay: f, ToDay: to})
	if err != nil {
		return Report{}, fmt.Errorf("read the month's invoice lines: %w", err)
	}
	lines := make([]Line, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, Line{Number: deref(r.Number), Date: r.InvoiceDate.Time, Buyer: r.BuyerName, GSTIN: r.BuyerGstin, POS: r.PlaceOfSupply,
			Interstate: r.Interstate, InvoicePaise: r.InvoicePaise, HSN: r.Hsn, Description: r.Description, Unit: r.Unit, Quantity: int(r.Quantity),
			RateBP: int(r.RateBp), TaxablePaise: r.TaxablePaise, CGSTPaise: r.CgstPaise, SGSTPaise: r.SgstPaise, IGSTPaise: r.IgstPaise, TotalPaise: r.TotalPaise})
	}
	cl, err := s.q.GstReturnCreditLines(ctx, dbq.GstReturnCreditLinesParams{FromDay: f, ToDay: to})
	if err != nil {
		return Report{}, fmt.Errorf("read the month's credit notes: %w", err)
	}
	credits := make([]Line, 0, len(cl))
	for _, r := range cl {
		credits = append(credits, Line{Note: r.NoteNumber, NoteDate: r.NoteDate.Time, NotePaise: r.NotePaise, Number: deref(r.Number), Date: r.InvoiceDate.Time,
			Buyer: r.BuyerName, GSTIN: r.BuyerGstin, POS: r.PlaceOfSupply, Interstate: r.Interstate, InvoicePaise: r.InvoicePaise, HSN: r.Hsn,
			Description: r.Description, Unit: r.Unit, Quantity: int(r.Quantity), RateBP: int(r.RateBp), TaxablePaise: r.TaxablePaise,
			CGSTPaise: r.CgstPaise, SGSTPaise: r.SgstPaise, IGSTPaise: r.IgstPaise, TotalPaise: r.TotalPaise})
	}
	inv, err := s.q.GstReturnInvoiceSeries(ctx, dbq.GstReturnInvoiceSeriesParams{FromDay: f, ToDay: to})
	if err != nil {
		return Report{}, fmt.Errorf("read the month's invoice series: %w", err)
	}
	vch, err := s.q.GstReturnVoucherSeries(ctx, dbq.GstReturnVoucherSeriesParams{FromDay: f, ToDay: to})
	if err != nil {
		return Report{}, fmt.Errorf("read the month's vouchers: %w", err)
	}
	cns, err := s.q.GstReturnCreditSeries(ctx, dbq.GstReturnCreditSeriesParams{FromDay: f, ToDay: to})
	if err != nil {
		return Report{}, fmt.Errorf("read the month's credit note series: %w", err)
	}
	series := make([]Series, 0, len(inv)+len(vch)+len(cns))
	for _, r := range inv {
		series = append(series, Series{Kind: "invoice", First: r.FirstNumber, Last: r.LastNumber, Total: int(r.Total), Cancelled: int(r.Cancelled)})
	}
	for _, r := range vch {
		series = append(series, Series{Kind: deref(r.Kind), First: r.FirstNumber, Last: r.LastNumber, Total: int(r.Total)})
	}
	for _, r := range cns {
		series = append(series, Series{Kind: "credit", First: r.FirstNumber, Last: r.LastNumber, Total: int(r.Total)})
	}
	return Build(month, lines, credits, series), nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Routes registers GST returns: seeing a month needs invoices.view (owners, admins and finance), downloading its
// files a fresh 2FA code too, and every download is in the audit log.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	view := r.With(auth.Require(auth.PermInvoicesView))
	view.Get("/finance/gst-returns", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		rep, err := s.Month(ctx, r.URL.Query().Get("month"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, rep)
	})
	view.With(stepUp).Get("/finance/gst-returns/download", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		rep, err := s.Month(ctx, r.URL.Query().Get("month"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		body, err := Zip(rep)
		if err != nil {
			httpapi.Fail(w, r, fmt.Errorf("write the GSTR-1 files: %w", err))
			return
		}
		p, _ := auth.FromContext(r.Context())
		if err := audit.Record(ctx, s.q, audit.Entry{ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionGSTReturnDownloaded,
			Entity: audit.EntityGSTReturn, EntityID: rep.Month, After: map[string]any{"invoices": rep.Invoices}}); err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		slog.InfoContext(ctx, "GSTR-1 files downloaded by "+p.FullName, "month", rep.Month, "invoices", rep.Invoices)
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote("GSTR-1-"+rep.Month+".zip"))
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
}
