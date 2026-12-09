package orders

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Routes registers the order routes, all behind orders.view. The shopper's name, email, address and phone come only
// with orders.view_contact. A batch's orders also need batches.view. Cancel and refund needs orders.refund (owners
// and admins) and a fresh code or password (stepUp). A nil service registers nothing.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	if s == nil {
		return
	}
	view := r.With(auth.Require(auth.PermOrdersView))
	ctx10 := func(r *http.Request) (context.Context, context.CancelFunc) {
		return context.WithTimeout(r.Context(), 10*time.Second)
	}
	view.Get("/orders", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		q := r.URL.Query()
		out, err := s.List(ctx, Filter{Status: q.Get("status"), Q: q.Get("q"), Page: page, Size: size, Contact: contact(r)})
		reply(w, r, out, err)
	})
	// The orders download for the CA (S9a-4e): orders.export and a fresh 2FA code, streamed behind sign in only.
	view.With(auth.Require(auth.PermOrdersExport), stepUp).Get("/orders/export", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		q := r.URL.Query()
		f, err := s.Export(ctx, actor(r), p.Role, ExportAsk{From: q.Get("from"), To: q.Get("to"), WithTest: q.Get("test") == "1", Format: q.Get("format")})
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", f.Type)
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(f.Name))
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Bytes)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(f.Bytes)
	})
	// Complaints, Help with this order (S10a1-3): support.view reads, support.reply replies, notes and closes. Everyone
	// who sees orders sees how many are open, for the dashboard tile.
	view.Get("/complaints/counts", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.TicketTotals(ctx)
		reply(w, r, out, err)
	})
	support := view.With(auth.Require(auth.PermSupportView))
	support.Get("/complaints", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Tickets(ctx, r.URL.Query().Get("state"), page, size, contact(r))
		reply(w, r, out, err)
	})
	support.Get("/complaints/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Ticket(ctx, chi.URLParam(r, "id"), contact(r))
		reply(w, r, out, err)
	})
	support.With(auth.Require(auth.PermSupportReply)).Post("/complaints/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string `json:"text" validate:"max=8000"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		err := s.TicketAct(ctx, actor(r), p.Role, chi.URLParam(r, "id"), chi.URLParam(r, "action"), in.Text)
		reply(w, r, map[string]bool{"done": true}, err)
	})
	view.Get("/orders/counts", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Counts(ctx)
		reply(w, r, out, err)
	})
	view.Get("/orders/today", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Today(ctx, auth.Can(p.Role, auth.PermMoneyView))
		reply(w, r, out, err)
	})
	// Each person's own new order alert switch (S9a-4d), in Your account. Everyone who sees orders may switch it.
	view.Get("/account/order-alerts", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Alerts(ctx, actor(r).ID)
		reply(w, r, out, err)
	})
	view.Put("/account/order-alerts", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			On *bool `json:"on" validate:"required"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.SetAlerts(ctx, actor(r), *in.On)
		reply(w, r, out, err)
	})
	view.Get("/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Get(ctx, chi.URLParam(r, "id"), contact(r))
		// What a parcel cost is money: only people who pack and dispatch, or who keep the invoices, see it.
		if p, _ := auth.FromContext(r.Context()); !auth.Can(p.Role, auth.PermOrdersFulfil) && !auth.Can(p.Role, auth.PermInvoicesView) {
			out.ChargePaise = nil
			if out.Booking != nil {
				out.Booking.RatePaise = nil
			}
			out.Invoice = nil
			out.Eway = nil
			// The courier's own page and words are for the same people (TRACKING-PAGE-PLAN.md, every role); the
			// others see our steps and towns.
			out.TrackURL = ""
			if out.Parcel != nil {
				for i := range out.Parcel.Events {
					out.Parcel.Events[i].Activity = ""
				}
			}
		}
		reply(w, r, out, err)
	})
	// Batch day (13b-4): the invoices of many orders in one file (?ids=a,b,c), for the people who print invoices.
	view.With(canInvoice).Get("/orders/invoices-together", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		p, err := s.InvoicesTogether(ctx, actor(r), r.URL.Query().Get("ids"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		sendPDF(w, p, false)
	})
	// The order's invoice (13c-1): anyone who packs, and the people who keep the invoices. A test order prints a
	// specimen outside the series.
	view.With(canInvoice).Get("/orders/{id}/invoice", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		open := r.URL.Query().Get("view") == "1"
		p, err := s.InvoicePDF(ctx, actor(r), chi.URLParam(r, "id"), open)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		sendPDF(w, p, open)
	})
	// The order's credit note (13b-3d), for the same people as its invoice.
	view.With(canInvoice).Get("/orders/{id}/credit-note", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		open := r.URL.Query().Get("view") == "1"
		p, err := s.CreditNotePDF(ctx, actor(r), chi.URLParam(r, "id"), r.URL.Query().Get("note"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		sendPDF(w, p, open)
	})
	// Pack, dispatch and delivered (S10a1-1): owners, admins and operations.
	fulfil := view.With(auth.Require(auth.PermOrdersFulfil))
	// The piece labels for the boxes (13c-5): the people who pack, as a download. ?sheet=4x6 for a label printer, else A4.
	fulfil.Get("/orders/{id}/piece-labels", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		p, err := s.PieceLabels(ctx, chi.URLParam(r, "id"), r.URL.Query().Get("sheet"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		sendPDF(w, p, false)
	})
	// Batch day (13b-4d): the courier's handover list for the chosen dispatched orders (?ids=a,b,c).
	fulfil.Get("/orders/handover", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		p, err := s.Handover(ctx, actor(r), r.URL.Query().Get("ids"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		sendPDF(w, p, false)
	})
	// Batch day (13b-4): the piece labels of many orders in one file (?ids=a,b,c), for the people who pack.
	fulfil.Get("/orders/labels-together", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		p, err := s.LabelsTogether(ctx, r.URL.Query().Get("ids"), r.URL.Query().Get("sheet"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		sendPDF(w, p, false)
	})
	// Batch day (13b-4b): the chosen packed orders as Shiprocket's bulk order file (?ids=a,b,c). It holds shoppers'
	// addresses and phones, so only the people who pack and may see contact details download it.
	fulfil.With(auth.Require(auth.PermOrdersViewContact)).Get("/orders/shiprocket-file", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		name, body, err := s.ShiprocketFile(ctx, actor(r), r.URL.Query().Get("ids"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(name))
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body) //nolint:gosec // a CSV attachment with nosniff, never shown as a page
	})
	// Batch day (13b-4c): Shiprocket's tracking numbers back. Match reads the file or pasted lines and changes nothing;
	// dispatch-many dispatches the matched orders with Shiprocket, each as Dispatch on its page does.
	fulfil.Post("/orders/tracking-match", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string `json:"text" validate:"max=524288"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.MatchTracking(ctx, in.Text)
		reply(w, r, map[string]any{"orders": out}, err)
	})
	fulfil.Post("/orders/dispatch-many", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Orders []DispatchItem `json:"orders" validate:"max=50,dive"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		// Longer than one order: each is dispatched in its own save, its shopper emailed (a long route, IsLongRoute).
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := s.DispatchMany(ctx, actor(r), in.Orders)
		reply(w, r, map[string]any{"orders": out}, err)
	})
	// Batch day (5a3): the chosen packed orders booked with Shiprocket's pick, one round at a time (BookMany).
	fulfil.Post("/orders/book-many", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Orders []PackItem `json:"orders" validate:"max=50,dive"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
		defer cancel()
		out, err := s.BookMany(ctx, actor(r), in.Orders)
		reply(w, r, out, err)
	})
	// Batch day (13b-4): many orders packed at once into the same kind of box; each one's outcome comes back.
	fulfil.Post("/orders/pack-many", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Orders []PackItem `json:"orders" validate:"max=50,dive"`
			Box    Box        `json:"box"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		// Longer than one order: each is packed in its own save with its invoice (a long route, IsLongRoute).
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := s.PackMany(ctx, actor(r), in.Orders, in.Box)
		reply(w, r, map[string]any{"orders": out}, err)
	})
	fulfil.Post("/orders/{id}/pack", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Version int `json:"version" validate:"min=1"`
			Box     Box `json:"box"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Pack(ctx, actor(r), chi.URLParam(r, "id"), in.Version, in.Box)
		reply(w, r, out, err)
	})
	// The address check before dispatch (5a1): "It is right" on an address it flagged.
	fulfil.Post("/orders/{id}/address-check/fine", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		reply(w, r, map[string]bool{"ok": true}, s.MarkAddressFine(ctx, actor(r), chi.URLParam(r, "id")))
	})
	// Book with Shiprocket (5a2): the couriers for a packed order, book, ask for the pickup again, cancel a booking.
	fulfil.Get("/orders/{id}/shiprocket/couriers", func(w http.ResponseWriter, r *http.Request) {
		// A GET has the short request limit (15 seconds), whatever is set here.
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		out, err := s.CourierChoice(ctx, chi.URLParam(r, "id"))
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/shiprocket/book", func(w http.ResponseWriter, r *http.Request) {
		var in BookInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		// Up to six calls to Shiprocket, each with its own 10 second limit.
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := s.Book(ctx, actor(r), chi.URLParam(r, "id"), in)
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/shiprocket/pickup", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		reply(w, r, map[string]bool{"ok": true}, s.AskPickupAgain(ctx, actor(r), chi.URLParam(r, "id")))
	})
	fulfil.Post("/orders/{id}/shiprocket/cancel", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		reply(w, r, map[string]bool{"ok": true}, s.CancelBooking(ctx, actor(r), chi.URLParam(r, "id")))
	})
	// Proof for a claim (13b-3b): correct the box of an order already packed.
	fulfil.Put("/orders/{id}/box", func(w http.ResponseWriter, r *http.Request) {
		var in Box
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		reply(w, r, map[string]bool{"ok": true}, s.SetBox(ctx, actor(r), chi.URLParam(r, "id"), in))
	})
	// The packing photo (13b-3b): the people who pack add it; only people who see the address see it (the label).
	fulfil.Post("/orders/{id}/box/photo", func(w http.ResponseWriter, r *http.Request) {
		file, _, err := r.FormFile("file")
		if err != nil {
			var big *http.MaxBytesError
			if errors.As(err, &big) {
				httpapi.Error(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "That photo is too large to send. Try again, it is made smaller first.", nil)
				return
			}
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION", "Choose a photo.", map[string]string{"file": "Choose a photo."})
			return
		}
		defer func() { _ = file.Close() }()
		data, err := io.ReadAll(io.LimitReader(file, httpapi.MaxBodyBytes))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		reply(w, r, map[string]bool{"ok": true}, s.SetBoxPhoto(ctx, actor(r), chi.URLParam(r, "id"), data))
	})
	view.With(auth.Require(auth.PermOrdersViewContact)).Get("/orders/{id}/box/photo", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		jpg, err := s.BoxPhoto(ctx, chi.URLParam(r, "id"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(jpg) //nolint:gosec // a JPEG the server encoded itself, sent as image/jpeg with nosniff
	})
	// Returns and exchanges (5b2): the people who pack and send approve or refuse; the shopper's photos are for the
	// people who may see the shopper's details, like the packing photo.
	fulfil.Post("/orders/{id}/returns/{number}", func(w http.ResponseWriter, r *http.Request) {
		var in ReturnAnswer
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.AnswerReturn(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in)
		reply(w, r, out, err)
	})
	// The return pickup (5b3): booked with Shiprocket, typed when booked by hand, and asked for again.
	fulfil.Post("/orders/{id}/returns/{number}/pickup", func(w http.ResponseWriter, r *http.Request) {
		// Up to five calls to Shiprocket and the store, each with its own 10 second limit.
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := s.BookReturnPickup(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"))
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/returns/{number}/pickup/by-hand", func(w http.ResponseWriter, r *http.Request) {
		var in ReturnPickupInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.ReturnPickupByHand(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in)
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/returns/{number}/pickup/again", func(w http.ResponseWriter, r *http.Request) {
		// Up to five calls to Shiprocket and the store, each with its own 10 second limit.
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		out, err := s.AskReturnPickupAgain(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"))
		reply(w, r, out, err)
	})
	// Settle a return (5b5): the people who pack and send settle with a new size or a piece sent back; a refund of
	// some pieces is for the people who refund, with a fresh code, like every refund (a long route, IsLongRoute).
	fulfil.Post("/orders/{id}/returns/{number}/settle", func(w http.ResponseWriter, r *http.Request) {
		var in SettleInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.SettleReturn(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in, false)
		reply(w, r, out, err)
	})
	view.With(auth.Require(auth.PermOrdersRefund), stepUp).Post("/orders/{id}/returns/{number}/refund", func(w http.ResponseWriter, r *http.Request) {
		var in SettleInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out, err := s.SettleReturn(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in, true)
		reply(w, r, out, err)
	})
	view.With(auth.Require(auth.PermOrdersViewContact)).Get("/orders/{id}/returns/{number}/photos/{n}", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(chi.URLParam(r, "n"))
		if err != nil {
			httpapi.Fail(w, r, notFound())
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		jpg, err := s.ReturnPhoto(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "number"), n)
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(jpg) //nolint:gosec // a JPEG the store checked, sent as image/jpeg with nosniff
	})
	// The piece arrives (5b4): the people who pack and send scan a returned piece and check it in; the photo of a
	// piece that is not fine is for the people who may see the shopper's details, like the packing photo.
	fulfil.Get("/orders/return-pieces", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.FindReturnPieces(ctx, r.URL.Query().Get("code"))
		reply(w, r, map[string]any{"items": out}, err)
	})
	fulfil.Post("/orders/{id}/returns/{number}/checks", func(w http.ResponseWriter, r *http.Request) {
		var photo []byte
		file, _, err := r.FormFile("file")
		switch {
		case err == nil:
			defer func() { _ = file.Close() }()
			if photo, err = io.ReadAll(io.LimitReader(file, httpapi.MaxBodyBytes)); err != nil {
				httpapi.Fail(w, r, err)
				return
			}
		case errors.Is(err, http.ErrMissingFile):
		default:
			var big *http.MaxBytesError
			if errors.As(err, &big) {
				httpapi.Error(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "That photo is too large to send. Try again, it is made smaller first.", nil)
				return
			}
			httpapi.Error(w, r, http.StatusUnprocessableEntity, "VALIDATION", "Fill in the check again, then save.", nil)
			return
		}
		qty, _ := strconv.Atoi(r.FormValue("quantity"))
		in := ReturnCheckInput{Line: r.FormValue("line"), Outcome: r.FormValue("outcome"), Quantity: qty, Why: r.FormValue("why"),
			Note: r.FormValue("note"), Key: r.FormValue("key")}
		// A photo to keep and a call to the store, like the packing photo's time.
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		out, err := s.CheckReturnPiece(ctx, actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "number"), in, photo)
		reply(w, r, out, err)
	})
	view.With(auth.Require(auth.PermOrdersViewContact)).Get("/orders/{id}/return-checks/{check}/photo", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		jpg, err := s.ReturnCheckPhoto(ctx, chi.URLParam(r, "id"), chi.URLParam(r, "check"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(jpg) //nolint:gosec // a JPEG the server encoded itself, sent as image/jpeg with nosniff
	})
	// Hold and team notes (13b-2a): the same people who pack and dispatch.
	fulfil.Post("/orders/{id}/hold", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason" validate:"max=1200"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		reply(w, r, map[string]bool{"held": true}, s.HoldOrder(ctx, actor(r), chi.URLParam(r, "id"), in.Reason))
	})
	fulfil.Post("/orders/{id}/release", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		reply(w, r, map[string]bool{"held": false}, s.ReleaseHold(ctx, actor(r), chi.URLParam(r, "id")))
	})
	fulfil.Post("/orders/{id}/notes", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Body string `json:"body" validate:"max=4000"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		reply(w, r, map[string]bool{"added": true}, s.AddNote(ctx, actor(r), chi.URLParam(r, "id"), in.Body))
	})
	// Change the address before packing (13b-2b): the same people who pack and dispatch.
	fulfil.Post("/orders/{id}/address", func(w http.ResponseWriter, r *http.Request) {
		var in AddressInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.ChangeAddress(ctx, actor(r), chi.URLParam(r, "id"), in)
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/ship", func(w http.ResponseWriter, r *http.Request) {
		var in ShipInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Ship(ctx, actor(r), chi.URLParam(r, "id"), in)
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/deliver", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			DeliveredOn string `json:"delivered_on" validate:"max=10"`
			Version     int    `json:"version" validate:"min=1"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Deliver(ctx, actor(r), chi.URLParam(r, "id"), in.DeliveredOn, in.Version)
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/tracking", func(w http.ResponseWriter, r *http.Request) {
		var in TrackingInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.CorrectTracking(ctx, actor(r), chi.URLParam(r, "id"), in)
		reply(w, r, out, err)
	})
	// Came back to us (13b-3c): marked by the people who pack, then sent again with a new tracking number.
	fulfil.Post("/orders/{id}/came-back", func(w http.ResponseWriter, r *http.Request) {
		var in CameBackInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		reply(w, r, map[string]bool{"ok": true}, s.MarkCameBack(ctx, actor(r), chi.URLParam(r, "id"), in))
	})
	fulfil.Post("/orders/{id}/came-back/undo", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.TakeBackMark(ctx, actor(r), chi.URLParam(r, "id"))
		reply(w, r, out, err)
	})
	fulfil.Post("/orders/{id}/send-again", func(w http.ResponseWriter, r *http.Request) {
		var in TrackingInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.SendAgain(ctx, actor(r), chi.URLParam(r, "id"), in)
		reply(w, r, out, err)
	})
	// The shopper kept the order (S10a1-2): the people who may cancel and refund settle a request either way. No money
	// moves, so no fresh code.
	view.With(auth.Require(auth.PermOrdersRefund)).Post("/orders/{id}/keep", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Note string `json:"note" validate:"max=1200"` // letters are counted by the service (300)
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.Keep(ctx, actor(r), chi.URLParam(r, "id"), in.Note)
		reply(w, r, out, err)
	})
	view.With(auth.Require(auth.PermOrdersRefund), stepUp).Post("/orders/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason" validate:"required,max=1200"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		// Longer than a read: the store calls the payment engine, which has its own time limit (a long route, IsLongRoute).
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Cancel(ctx, Actor{ID: p.StaffID, Name: p.FullName}, chi.URLParam(r, "id"), in.Reason)
		reply(w, r, out, err)
	})
	// Refund after it left us (13b-3d): came back to us, or lost by the courier. The same people as Cancel and refund.
	view.With(auth.Require(auth.PermOrdersRefund), stepUp).Post("/orders/{id}/refund-after-left", func(w http.ResponseWriter, r *http.Request) {
		var in RefundAfterInput
		if !httpapi.Decode(w, r, &in) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.RefundAfterLeft(ctx, Actor{ID: p.StaffID, Name: p.FullName}, chi.URLParam(r, "id"), in)
		reply(w, r, out, err)
	})
	// Calling off a batch with reserved pieces: its orders are refunded in rounds first, then the batch is called off.
	view.With(auth.Require(auth.PermOrdersRefund), auth.Require(auth.PermBatchesManage), stepUp).Post("/batches/{id}/refund-orders", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason" validate:"required,max=4000"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		p, _ := auth.FromContext(r.Context())
		out, err := s.RefundBatch(r.Context(), Actor{ID: p.StaffID, Name: p.FullName}, chi.URLParam(r, "id"), in.Reason)
		reply(w, r, out, err)
	})
	view.With(auth.Require(auth.PermBatchesView)).Get("/batches/{id}/orders", func(w http.ResponseWriter, r *http.Request) {
		page, size, ok := paging(w, r)
		if !ok {
			return
		}
		ctx, cancel := ctx10(r)
		defer cancel()
		out, err := s.ByBatch(ctx, chi.URLParam(r, "id"), page, size, contact(r))
		reply(w, r, out, err)
	})
}

// canInvoice lets through the people who print an order's invoice: those who pack (orders.fulfil) and those who
// keep the invoices (invoices.view). Everyone else is refused, like the page hides the invoice from them.
func canInvoice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.FromContext(r.Context())
		if !auth.Can(p.Role, auth.PermOrdersFulfil) && !auth.Can(p.Role, auth.PermInvoicesView) {
			httpapi.Error(w, r, http.StatusForbidden, "FORBIDDEN", "Only owners, admins, operations and finance print an order's invoice.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func actor(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName}
}

// contact reports whether the shopper's details are shown: the role may see them, and the caller did not leave them out
// with ?contact=0 (an app connected by MCP shows them only when the person asks, Phase 18).
func contact(r *http.Request) bool {
	p, _ := auth.FromContext(r.Context())
	return auth.Can(p.Role, auth.PermOrdersViewContact) && r.URL.Query().Get("contact") != "0"
}

func reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

// paging reads page (from 1) and size (10, 20, 50 or 100; 20 when not given).
func paging(w http.ResponseWriter, r *http.Request) (page, size int, ok bool) {
	page, size = 1, 20
	if s := r.URL.Query().Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100000 {
			httpapi.Fail(w, r, invalid("page", "Use a page number from 1."))
			return 0, 0, false
		}
		page = n
	}
	if s := r.URL.Query().Get("size"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || (n != 10 && n != 20 && n != 50 && n != 100) {
			httpapi.Fail(w, r, invalid("size", "Use 10, 20, 50 or 100 a page."))
			return 0, 0, false
		}
		size = n
	}
	return page, size, true
}

// IsLongRoute picks the routes that wait on the payment engine, so they get the long request time limit: one refund
// may take up to the store client's 25 seconds, and a round of a batch's refunds adds its budget on top.
func IsLongRoute(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	if r.URL.Path == "/v1/orders/pack-many" || r.URL.Path == "/v1/orders/dispatch-many" || r.URL.Path == "/v1/orders/book-many" {
		return true
	}
	for _, p := range []string{"/v1/orders/", "/v1/batches/"} {
		if rest, ok := strings.CutPrefix(r.URL.Path, p); ok {
			id, tail, _ := strings.Cut(rest, "/")
			// Shiprocket's booking calls wait on Shiprocket several times over (5a2).
			ship := tail == "shiprocket/book" || tail == "shiprocket/pickup" || tail == "shiprocket/cancel" ||
				(strings.HasPrefix(tail, "returns/") && (strings.HasSuffix(tail, "/pickup") || strings.HasSuffix(tail, "/pickup/again"))) // 5b3
			// Settling a return refunds some pieces through the payment engine (5b5).
			settle := strings.HasPrefix(tail, "returns/") && (strings.HasSuffix(tail, "/settle") || strings.HasSuffix(tail, "/refund"))
			return id != "" && (p == "/v1/orders/" && (tail == "cancel" || tail == "refund-after-left" || ship || settle) || p == "/v1/batches/" && tail == "refund-orders")
		}
	}
	return false
}

// sendPDF answers with a printed paper: opened in the browser (view) or downloaded.
func sendPDF(w http.ResponseWriter, p invoice.PDF, view bool) {
	how := "attachment"
	if view {
		how = "inline"
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", how, p.FileName))
	w.Header().Set("Content-Length", strconv.Itoa(len(p.Bytes)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(p.Bytes)
}
