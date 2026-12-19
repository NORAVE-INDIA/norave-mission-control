package orders

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// paperRoutes are the papers the people who pack print (fulfil is orders.fulfil): piece labels, a gift's card, the
// courier's handover list and many orders' labels together. Each is a read that changes nothing.
func paperRoutes(fulfil chi.Router, s *Service) {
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
	// The card for a gift's box (U7): the shopper's note under the lockup, no prices. It shows the note, so it also
	// needs orders.view_contact.
	fulfil.With(auth.Require(auth.PermOrdersViewContact)).Get("/orders/{id}/gift-card", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		p, err := s.GiftCard(ctx, chi.URLParam(r, "id"))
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
}
