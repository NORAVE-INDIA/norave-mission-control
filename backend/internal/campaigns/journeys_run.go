package campaigns

// The journeys' run (15f): on every tick, before campaign emails are handed over, find who each journey that is on
// owes an email and hand it to the store, and call off a Checkout left behind reminder whose order was paid before it
// went. Each email's id is fixed from its journey and its batch or order, so a run that fails half way, or two runs at
// once, hand the same email again and the store queues a person once per email.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// journeyNS makes a journey email's id from its journey and its batch or order.
var journeyNS = uuid.MustParse("6f8d2a4c-15f0-4b1e-9c3a-7e5b0d2f1a90")

func journeyEmailID(kind, ref string) string {
	return uuid.NewSHA1(journeyNS, []byte(kind+":"+ref)).String()
}

// RunJourneys is the worker's tick job campaign_journeys. A journey that fails is tried again next tick; the others
// still run.
func RunJourneys(ctx context.Context, d auth.DB, post StorePost) error {
	s := &Service{db: d, q: dbq.New(d), now: time.Now, post: post}
	rows, err := s.q.Journeys(ctx)
	if err != nil {
		return fmt.Errorf("read journeys: %w", err)
	}
	on := map[string]dbq.ContentJourney{}
	for _, r := range rows {
		if r.IsOn && r.OnSince != nil {
			on[r.Kind] = r
		}
	}
	// A paid order's reminder is called off whether or not the journey is still on.
	failed := s.callOffPaid(ctx)
	// Back for your size goes before Batch opening, which leaves out only the people Back for your size reached.
	for _, kind := range []string{JourneyBackInSize, JourneyBatchOpening, JourneyCheckoutLeft, JourneyWinBack, JourneyReviewRequest} {
		r, ok := on[kind]
		if !ok {
			continue
		}
		d, _ := defOf(r.Kind)
		var err error
		switch {
		case d.Batch:
			var backSince *time.Time // when Back for your size was switched on, nil while it is off
			if back, ok := on[JourneyBackInSize]; ok {
				backSince = back.OnSince
			}
			err = s.runBatches(ctx, d, r, backSince)
		case d.Kind == JourneyCheckoutLeft:
			err = s.runCheckouts(ctx, d, r)
		case d.Kind == JourneyWinBack:
			err = s.runWinBacks(ctx, d, r)
		case d.Review:
			err = s.runReviews(ctx, d, r)
		}
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", d.Title, err))
		}
	}
	return failed
}

// handJourney hands one journey email to the store and keeps it; nobody to send to keeps it without a call, so the
// moment is not looked at again.
func (s *Service) handJourney(ctx context.Context, d journeyDef, ref string, customer *string, words EmailInput, listID string, people []string) error {
	id := journeyEmailID(d.Kind, ref)
	if len(people) > 0 {
		e := storeEmail{ID: id, CampaignID: d.CampaignID, Channel: d.Channel, Subject: words.Subject, Body: words.Body,
			ButtonLabel: words.ButtonLabel, ButtonPath: words.ButtonPath, Code: d.Code, SendAfter: s.now().UTC(), People: people}
		if d.Channel == channelList {
			e.ListKind, e.ListID = "product", listID
		}
		if err := s.callStore(ctx, "/internal/v1/messages/email", e, nil); err != nil {
			return err
		}
	}
	if _, err := s.q.InsertJourneyEmail(ctx, dbq.InsertJourneyEmailParams{ID: id, Kind: d.Kind, RefID: ref, CustomerID: customer,
		People: int32(len(people))}); err != nil { //nolint:gosec // at most the store's lists, far below int32
		return fmt.Errorf("keep journey email: %w", err)
	}
	if len(people) > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Journey email handed to the store for %d people", len(people)), "journey", d.Title)
	}
	return nil
}

// runBatches hands Batch opening or Back for your size for every batch opened since the journey was switched on. A
// person on both lists gets only Back for your size, which is about the piece they asked for: Batch opening leaves
// them out once Back for your size was handed for that batch, waits for it while it is due, and keeps them in for a
// batch it does not cover (opened before it was switched on), so nobody is left with neither.
func (s *Service) runBatches(ctx context.Context, d journeyDef, r dbq.ContentJourney, backSince *time.Time) error {
	due, err := s.q.JourneyBatchesDue(ctx, dbq.JourneyBatchesDueParams{OnSince: *r.OnSince, Kind: d.Kind})
	if err != nil {
		return fmt.Errorf("read opened batches: %w", err)
	}
	words := wordsOf(d, r)
	var failed error
	var all []dbq.PeopleBatchExportRow // the Every new batch list, read once a run when a batch needs it
	for _, b := range due {
		listed, err := s.q.PeopleListExport(ctx, dbq.PeopleListExportParams{Kind: "product", ID: b.ProductID})
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		var people []string
		if d.Kind == JourneyBackInSize {
			for _, p := range listed {
				people = append(people, p.ID)
			}
		} else {
			if all == nil {
				if all, err = s.q.PeopleBatchExport(ctx); err != nil {
					failed = errors.Join(failed, err)
					continue
				}
			}
			skip := map[string]bool{}
			if backSince != nil && !b.OpenedAt.Before(*backSince) {
				handed, err := s.q.JourneyHanded(ctx, dbq.JourneyHandedParams{Kind: JourneyBackInSize, RefID: b.ID})
				if err != nil {
					failed = errors.Join(failed, err)
					continue
				}
				if !handed {
					continue // Back for your size has not gone yet (it failed this tick): try again next tick
				}
				for _, p := range listed {
					skip[p.ID] = true
				}
			}
			for _, p := range all {
				if !skip[p.ID] {
					people = append(people, p.ID)
				}
			}
		}
		filled := d.fill(words, b.ProductName, batchLabel(b.Number), b.ProductSlug)
		if err := s.handJourney(ctx, d, b.ID, nil, filled, b.ProductID, people); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		if d.Kind == JourneyBackInSize && len(people) > 0 {
			// As Mark told on the list: the list was told about this batch.
			// Only the joins it read: someone who joined a moment later was not told.
			last := listed[len(listed)-1].JoinedAt.Time
			if _, err := s.q.PeopleMarkTold(ctx, dbq.PeopleMarkToldParams{At: s.now(), Kind: "product", ID: b.ProductID, JoinedBy: &last}); err != nil {
				failed = errors.Join(failed, fmt.Errorf("mark the list told: %w", err))
			}
		}
	}
	return failed
}

// runCheckouts hands one reminder per order left unpaid, to its person.
func (s *Service) runCheckouts(ctx context.Context, d journeyDef, r dbq.ContentJourney) error {
	due, err := s.q.JourneyCheckoutsDue(ctx, dbq.JourneyCheckoutsDueParams{WaitHours: r.WaitHours, OnSince: *r.OnSince})
	if err != nil {
		return fmt.Errorf("read unpaid orders: %w", err)
	}
	words := wordsOf(d, r)
	var failed error
	for _, o := range due {
		who := o.CustomerID
		failed = errors.Join(failed, s.handJourney(ctx, d, o.OrderID, &who, words, "", []string{who}))
	}
	return failed
}

// runWinBacks hands one email per person whose last order was the wait ago.
func (s *Service) runWinBacks(ctx context.Context, d journeyDef, r dbq.ContentJourney) error {
	due, err := s.q.JourneyWinBacksDue(ctx, r.WaitHours)
	if err != nil {
		return fmt.Errorf("read quiet buyers: %w", err)
	}
	words := wordsOf(d, r)
	var failed error
	for _, w := range due {
		who := w.CustomerID
		failed = errors.Join(failed, s.handJourney(ctx, d, w.OrderID, &who, words, "", []string{who}))
	}
	return failed
}

// runReviews hands one review request per delivered order with a piece left to review, to its buyer, naming the
// first such piece and opening the order's page.
// shortcut: a return opened between the hand over and the store's send (quiet hours, the daily share) does not call
// the email off; call it off like callOffPaid if buyers ever mind.
func (s *Service) runReviews(ctx context.Context, d journeyDef, r dbq.ContentJourney) error {
	due, err := s.q.JourneyReviewsDue(ctx, dbq.JourneyReviewsDueParams{WaitHours: r.WaitHours, OnSince: *r.OnSince})
	if err != nil {
		return fmt.Errorf("read delivered orders: %w", err)
	}
	words := wordsOf(d, r)
	var failed error
	for _, o := range due {
		who := o.CustomerID
		filled := d.fill(words, o.ProductName, "", "/orders/"+o.Number)
		failed = errors.Join(failed, s.handJourney(ctx, d, o.OrderID, &who, filled, "", []string{who}))
	}
	return failed
}

// callOffPaid calls off at the store every reminder whose order was paid before it went.
func (s *Service) callOffPaid(ctx context.Context) error {
	ids, err := s.q.JourneyRemindersPaid(ctx)
	if err != nil {
		return fmt.Errorf("read paid reminders: %w", err)
	}
	var failed error
	for _, id := range ids {
		if err := s.callStore(ctx, "/internal/v1/messages/email", storeEmail{ID: id, CallOff: true}, nil); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		if err := s.q.CallOffJourneyEmail(ctx, id); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		slog.InfoContext(ctx, "A checkout reminder was called off: its order was paid")
	}
	return failed
}
