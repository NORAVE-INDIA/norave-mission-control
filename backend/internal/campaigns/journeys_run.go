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
	// What a person asked for goes before what they did not, as the store sends a person one email a day.
	for _, kind := range []string{JourneyBackInSize, JourneyBatchOpening, JourneyBackInStock, JourneyBirthday, JourneyWelcome, JourneyReviewRequest, JourneySavedLess, JourneyCheckoutLeft, JourneyWinBack} {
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
		case d.Kind == JourneyBackInStock:
			err = s.runStock(ctx, d, r)
		case d.Kind == JourneySavedLess:
			err = s.runSavedLess(ctx, d, r)
		case d.Kind == JourneyBirthday:
			err = s.runBirthdays(ctx, d, r)
		case d.Kind == JourneyWelcome:
			err = s.runWelcomes(ctx, d, r)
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

// journeyRef is the ref of an email about something with no id of its own (a wait asked again, a price, a year).
func journeyRef(parts ...any) string {
	return uuid.NewSHA1(journeyNS, []byte(fmt.Sprint(parts...))).String()
}

// mailList is the list an email answers, for the list channel; none for the others.
type mailList struct{ Kind, ID string }

// handJourney hands one journey email to the store and keeps it; nobody to send to keeps it without a call, so the
// moment is not looked at again.
func (s *Service) handJourney(ctx context.Context, d journeyDef, ref string, customer *string, words EmailInput, list mailList, people []string) error {
	id := journeyEmailID(d.Kind, ref)
	if len(people) > 0 {
		e := storeEmail{ID: id, CampaignID: d.CampaignID, Channel: d.Channel, Subject: words.Subject, Body: words.Body,
			ButtonLabel: words.ButtonLabel, ButtonPath: words.ButtonPath, Code: d.Code, SendAfter: s.now().UTC(), People: people,
			ListKind: list.Kind, ListID: list.ID}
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
		sizes, err := s.q.JourneySizeWaiters(ctx, b.ProductID)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		filled := d.fill(words, b.ProductName, batchLabel(b.Number), b.ProductSlug)
		var people []string
		if d.Kind == JourneyBackInSize {
			for _, p := range listed {
				people = append(people, p.ID)
			}
			if err := s.tellSizes(ctx, d, b, filled, people, sizes); err != nil {
				failed = errors.Join(failed, err)
				continue // the batch is kept only once its sizes went, so the rest is tried again next tick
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
				for _, w := range sizes {
					if !w.ToldAt.Valid || !w.ToldAt.Time.Before(b.OpenedAt) {
						skip[w.CustomerID] = true
					}
				}
			}
			for _, p := range all {
				if !skip[p.ID] {
					people = append(people, p.ID)
				}
			}
		}
		if err := s.handJourney(ctx, d, b.ID, nil, filled, mailList{"product", b.ProductID}, people); err != nil {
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

// tellSizes hands a batch's Back for your size to the people waiting for a sold out size of its product (G3), one email
// a size as the store checks a yes by its list, and marks them told. Someone on the product's own list, or waiting for
// two sizes, gets one.
func (s *Service) tellSizes(ctx context.Context, d journeyDef, b dbq.JourneyBatchesDueRow, filled EmailInput, listed []string, waits []dbq.JourneySizeWaitersRow) error {
	got := map[string]bool{}
	for _, id := range listed {
		got[id] = true
	}
	var order []string // the sizes, as their first person joined
	joins, people := map[string][]string{}, map[string][]string{}
	for _, w := range waits {
		if w.ToldAt.Valid {
			if !w.ToldAt.Time.Before(b.OpenedAt) {
				got[w.CustomerID] = true // told by a run of this batch that failed half way
			}
			continue
		}
		if joins[w.VariantID] == nil {
			order = append(order, w.VariantID)
		}
		joins[w.VariantID] = append(joins[w.VariantID], w.JoinID)
	}
	for _, w := range waits {
		if !w.ToldAt.Valid && !got[w.CustomerID] {
			got[w.CustomerID] = true
			people[w.VariantID] = append(people[w.VariantID], w.CustomerID)
		}
	}
	for _, size := range order {
		if len(people[size]) > 0 {
			if err := s.handJourney(ctx, d, journeyRef(b.ID, ":", size), nil, filled, mailList{"variant", size}, people[size]); err != nil {
				return err
			}
		}
		if err := s.q.JourneyMarkTold(ctx, dbq.JourneyMarkToldParams{At: s.now(), JoinIds: joins[size]}); err != nil {
			return fmt.Errorf("mark the size told: %w", err)
		}
	}
	return nil
}

// runStock tells everyone waiting for a size or a piece that it can be bought (G3), one email a list, and marks them
// told. Someone waiting for a piece and its size, or for two sizes, gets one. The email's ref is the list's earliest
// wait and when it began, so asking again later is a new email and a run that failed half way hands the same one.
func (s *Service) runStock(ctx context.Context, d journeyDef, r dbq.ContentJourney) error {
	due, err := s.q.JourneyStockDue(ctx, *r.OnSince)
	if err != nil {
		return fmt.Errorf("read who waits for stock: %w", err)
	}
	words := wordsOf(d, r)
	got := map[string]bool{}
	var failed error
	for len(due) > 0 {
		first, n := due[0], 0
		var joins, people []string
		for ; n < len(due) && due[n].ListKind == first.ListKind && due[n].ListID == first.ListID; n++ {
			joins = append(joins, due[n].JoinID)
			if who := due[n].CustomerID + first.ProductSlug; !got[who] {
				got[who] = true
				people = append(people, due[n].CustomerID)
			}
		}
		due = due[n:]
		if len(people) > 0 {
			filled := d.fill(words, pieceName(first.ProductName, first.Size, first.Colour), "", first.ProductSlug)
			ref := journeyRef(first.JoinID, ":", first.JoinedAt.UnixMicro())
			if err := s.handJourney(ctx, d, ref, nil, filled, mailList{first.ListKind, first.ListID}, people); err != nil {
				failed = errors.Join(failed, err)
				continue
			}
		}
		if err := s.q.JourneyMarkTold(ctx, dbq.JourneyMarkToldParams{At: s.now(), JoinIds: joins}); err != nil {
			failed = errors.Join(failed, fmt.Errorf("mark the list told: %w", err))
		}
	}
	return failed
}

// runSavedLess tells a person that a piece they saved costs less now (G3), one piece a person a week.
func (s *Service) runSavedLess(ctx context.Context, d journeyDef, r dbq.ContentJourney) error {
	due, err := s.q.JourneySavedLessDue(ctx, *r.OnSince)
	if err != nil {
		return fmt.Errorf("read saved pieces that cost less: %w", err)
	}
	words := wordsOf(d, r)
	var failed error
	for _, p := range due {
		who := p.CustomerID
		filled := d.fill(words, p.ProductName, "", p.ProductSlug)
		ref := journeyRef(who, ":", p.ProductID, ":", p.At.UnixMicro())
		failed = errors.Join(failed, s.handJourney(ctx, d, ref, &who, filled, mailList{}, []string{who}))
	}
	return failed
}

// runBirthdays hands a person's note on their birthday (G3), one a year.
func (s *Service) runBirthdays(ctx context.Context, d journeyDef, r dbq.ContentJourney) error {
	due, err := s.q.JourneyBirthdaysDue(ctx)
	if err != nil {
		return fmt.Errorf("read birthdays: %w", err)
	}
	words := wordsOf(d, r)
	var failed error
	for _, p := range due {
		who := p.CustomerID
		failed = errors.Join(failed, s.handJourney(ctx, d, journeyRef(who, ":", p.Year), &who, words, mailList{}, []string{who}))
	}
	return failed
}

// runWelcomes greets a person who made an account and said yes to offers (G5), once ever.
func (s *Service) runWelcomes(ctx context.Context, d journeyDef, r dbq.ContentJourney) error {
	due, err := s.q.JourneyWelcomesDue(ctx, dbq.JourneyWelcomesDueParams{WaitHours: r.WaitHours, OnSince: *r.OnSince})
	if err != nil {
		return fmt.Errorf("read new accounts: %w", err)
	}
	words := wordsOf(d, r)
	var failed error
	for _, who := range due {
		failed = errors.Join(failed, s.handJourney(ctx, d, who, &who, words, mailList{}, []string{who}))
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
		failed = errors.Join(failed, s.handJourney(ctx, d, o.OrderID, &who, words, mailList{}, []string{who}))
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
		failed = errors.Join(failed, s.handJourney(ctx, d, w.OrderID, &who, words, mailList{}, []string{who}))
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
		failed = errors.Join(failed, s.handJourney(ctx, d, o.OrderID, &who, filled, mailList{}, []string{who}))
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
