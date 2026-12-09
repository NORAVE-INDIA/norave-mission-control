package campaigns

// Sending a campaign's emails (15d): send now or at a time, call back one that waits, stop one that is going, and the
// handover to the store, which sends under every rule of 15a. Owners and admins (campaigns.send).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// maxAhead is how far ahead an email may be set to go.
const maxAhead = 90 * 24 * time.Hour

var (
	errNobody    = problem(http.StatusUnprocessableEntity, "NOBODY_TO_EMAIL", "Nobody on this campaign can get emails yet. Add people who said yes to offers first.", nil)
	errHandingOn = problem(http.StatusConflict, "BEING_HANDED_OVER", "This email is going to the store now. Once it shows Going out, you can stop it.", nil)
	errNotGoing  = problem(http.StatusConflict, "NOT_GOING", "Only an email that is going out can be stopped. Refresh to see where it is.", nil)
	errNotWaits  = problem(http.StatusConflict, "NOT_WAITING", "Only an email that waits for its time can be called back. Refresh to see where it is.", nil)
)

// storeEmail is the email as the store's POST /internal/v1/messages/email reads it (messages.Email there).
type storeEmail struct {
	ID          string    `json:"id"`
	CampaignID  string    `json:"campaign_id,omitempty"`
	Channel     string    `json:"channel,omitempty"`
	ListKind    string    `json:"list_kind,omitempty"`
	ListID      string    `json:"list_id,omitempty"`
	Subject     string    `json:"subject,omitempty"`
	Body        string    `json:"body,omitempty"`
	ButtonLabel string    `json:"button_label,omitempty"`
	ButtonPath  string    `json:"button_path,omitempty"`
	Code        string    `json:"code,omitempty"`
	ImageKey    string    `json:"image_key,omitempty"`
	ImageAlt    string    `json:"image_alt,omitempty"`
	SendAfter   time.Time `json:"send_after,omitzero"`
	People      []string  `json:"people,omitempty"`
	CallOff     bool      `json:"call_off,omitempty"`
}

// SendEmail sends a draft now (at is nil) or sets it to go at a time. It goes to the campaign's people who said yes to
// offers; the store checks each yes again at the moment of sending, at most one email a person a day and 60 a day in
// all, never in quiet hours. Sent now, it is handed to the store at once; if the store does not answer, the worker's
// next run hands it over.
func (s *Service) SendEmail(ctx context.Context, a Actor, id, emailID string, at *time.Time) (Emails, error) {
	if !s.maySend(a) {
		return Emails{}, forbidden(noSend)
	}
	now := s.now()
	when := now
	if at != nil {
		switch {
		case at.Before(now.Add(time.Minute)):
			return Emails{}, invalid(map[string]string{"send_at": "Choose a time a few minutes from now or later."})
		case at.After(now.Add(maxAhead)):
			return Emails{}, invalid(map[string]string{"send_at": "Choose a time within the next 90 days."})
		}
		when = *at
	}
	var c dbq.GetCampaignRow
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		var err error
		if c, err = readLive(ctx, q, id); err != nil {
			return err
		}
		cur, err := lockEmail(ctx, q, id, emailID)
		if err != nil {
			return err
		}
		if cur.State != "draft" {
			return errNotDraft
		}
		reach, err := q.CampaignEmailAudience(ctx, id)
		if err != nil {
			return err
		}
		if reach.Reach == 0 {
			return errNobody
		}
		if _, err := q.ScheduleCampaignEmail(ctx, dbq.ScheduleCampaignEmailParams{ID: emailID, SendAt: &when, ByName: &a.Name}); err != nil {
			return err
		}
		return record(ctx, q, a, audit.ActionCampaignEmailScheduled, id, nil, map[string]any{"title": c.Title, "email": emailID,
			"subject": cur.Subject, "send_at": when.UTC(), "now": at == nil, "people": reach.Reach})
	})
	if err != nil {
		return Emails{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Campaign email set to go by %s", a.Name), "campaign", c.Title, "now", at == nil)
	if at == nil {
		if err := s.handOver(ctx, id, emailID); err != nil {
			slog.WarnContext(ctx, "A campaign email waits for the worker's next run to reach the store", "error", err)
		}
	}
	return s.Emails(ctx, a, id)
}

// CallBack turns an email that waits for its time back into a draft. One whose time has come is on its way to the
// store and is stopped instead.
func (s *Service) CallBack(ctx context.Context, a Actor, id, emailID string) (Emails, error) {
	if !s.maySend(a) {
		return Emails{}, forbidden(noSend)
	}
	var out Emails
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		c, err := readLive(ctx, q, id)
		if err != nil {
			return err
		}
		cur, err := lockEmail(ctx, q, id, emailID)
		if err != nil {
			return err
		}
		switch {
		case cur.State != "scheduled":
			return errNotWaits
		case cur.SendAt != nil && !cur.SendAt.After(s.now()):
			return errHandingOn
		}
		if _, err := q.CallBackCampaignEmail(ctx, dbq.CallBackCampaignEmailParams{ID: emailID, ByName: a.Name}); err != nil {
			return err
		}
		if err := record(ctx, q, a, audit.ActionCampaignEmailCalledBack, id, map[string]any{"title": c.Title, "email": emailID,
			"subject": cur.Subject, "send_at": cur.SendAt}, nil); err != nil {
			return err
		}
		out, err = s.emails(ctx, a, q, c)
		return err
	})
	return out, err
}

// Stop calls off an email that is going out: what has not gone yet never goes. The store hears at once, or from the
// worker's next run.
func (s *Service) Stop(ctx context.Context, a Actor, id, emailID string) (Emails, error) {
	if !s.maySend(a) {
		return Emails{}, forbidden(noSend)
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		c, err := readLive(ctx, q, id)
		if err != nil {
			return err
		}
		cur, err := lockEmail(ctx, q, id, emailID)
		if err != nil {
			return err
		}
		if cur.State != "sent" {
			return errNotGoing
		}
		if _, err := q.StopCampaignEmail(ctx, dbq.StopCampaignEmailParams{ID: emailID, ByName: a.Name}); err != nil {
			return err
		}
		return record(ctx, q, a, audit.ActionCampaignEmailStopped, id, nil, map[string]any{"title": c.Title, "email": emailID, "subject": cur.Subject})
	})
	if err != nil {
		return Emails{}, err
	}
	if err := s.handOver(ctx, id, emailID); err != nil {
		slog.WarnContext(ctx, "A stopped campaign email waits for the worker's next run to reach the store", "error", err)
	}
	return s.Emails(ctx, a, id)
}

// handOver gives the store an email whose time has come, with its people, or tells it about a stop. The email stays
// locked during the call, so it is never called back while the store takes it; the store keeps it once however often
// it is told, so a lost answer is simply told again.
func (s *Service) handOver(ctx context.Context, id, emailID string) error {
	return s.inTx(ctx, func(q *dbq.Queries) error {
		e, err := lockEmail(ctx, q, id, emailID)
		if errors.Is(err, errEmailGone) {
			return nil
		} else if err != nil {
			return err
		}
		switch {
		case e.State == "stopped":
			if err := s.callStore(ctx, "/internal/v1/messages/email", storeEmail{ID: e.ID, CallOff: true}, nil); err != nil {
				return err
			}
			return q.StopToldCampaignEmail(ctx, e.ID)
		case e.State != "scheduled" || e.SendAt == nil || e.SendAt.After(s.now()):
			return nil
		}
		c, err := q.GetCampaign(ctx, id)
		if err != nil {
			return fmt.Errorf("read campaign: %w", err)
		}
		people, err := q.CampaignEmailRecipients(ctx, id)
		if err != nil {
			return err
		}
		pic := thumbPicture(c.ThumbVariants, c.ThumbAlt, c.Title)
		if err := s.callStore(ctx, "/internal/v1/messages/email", storeEmail{ID: e.ID, CampaignID: id, Channel: channelOffers,
			Subject: e.Subject, Body: e.Body, ButtonLabel: e.ButtonLabel, ButtonPath: withCode(e.ButtonPath, discountOf(c, s.now())), Code: c.Code,
			ImageKey: pic.Key, ImageAlt: pic.Alt, SendAfter: e.SendAt.UTC(), People: people}, nil); err != nil {
			return err
		}
		if _, err := q.HandOverCampaignEmail(ctx, dbq.HandOverCampaignEmailParams{ID: e.ID, People: int32(len(people))}); err != nil { //nolint:gosec // a campaign holds at most MaxPeople
			return err
		}
		slog.InfoContext(ctx, fmt.Sprintf("Campaign email handed to the store for %d people", len(people)), "campaign", c.Title)
		return nil
	})
}

// RunDue hands the store every email whose time has come and every stop it has not heard about (the worker's tick job
// campaign_emails_due, before the store's send run). One that fails is tried again next tick.
func RunDue(ctx context.Context, d auth.DB, post StorePost) error {
	s := &Service{db: d, q: dbq.New(d), now: time.Now, post: post}
	due, err := s.q.DueCampaignEmails(ctx)
	if err != nil {
		return fmt.Errorf("read due campaign emails: %w", err)
	}
	var failed error
	for _, e := range due {
		if err := s.handOver(ctx, e.CampaignID, e.ID); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	return failed
}

// LogEntry is one person's line in an email's send log, the address partly hidden.
type LogEntry struct {
	ID         string     `json:"id"`
	CustomerID string     `json:"customer_id"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Status     string     `json:"status"` // queued, sending, sent, failed, skipped, unknown
	Reason     string     `json:"reason"`
	At         *time.Time `json:"at"` // when it went, or when it may go
	UnsubAt    *time.Time `json:"unsub_at"`
}

// SendLog is one page of an email's send log.
type SendLog struct {
	Items    []LogEntry `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
}

// SendLogOf answers one page of an email's send log, the latest first. Owners and admins (people.manage): it names
// people.
func (s *Service) SendLogOf(ctx context.Context, a Actor, id, emailID string, page int) (SendLog, error) {
	if !s.mayManage(a) {
		return SendLog{}, forbidden(noManage)
	}
	if err := s.exists(ctx, id); err != nil {
		return SendLog{}, err
	}
	if !auth.IsUUID(emailID) {
		return SendLog{}, errEmailGone
	}
	page = min(max(page, 1), MaxPeople/PageSize)
	rows, err := s.q.CampaignSendLog(ctx, dbq.CampaignSendLogParams{EmailID: &emailID, PageSize: PageSize, PageOffset: int32((page - 1) * PageSize)})
	if err != nil {
		return SendLog{}, fmt.Errorf("read send log: %w", err)
	}
	out := SendLog{Items: make([]LogEntry, 0, len(rows)), Page: page, PageSize: PageSize}
	for _, r := range rows {
		out.Total = int(r.TotalRows)
		e := LogEntry{ID: r.ID, CustomerID: r.CustomerID, Name: r.FullName, Email: mail.MaskEmail(r.Email), Status: r.Status, Reason: r.Reason}
		if r.SentAt.Valid {
			t := r.SentAt.Time.UTC()
			e.At = &t
		} else if r.NotBefore.Valid {
			t := r.NotBefore.Time.UTC()
			e.At = &t
		}
		if r.UnsubAt.Valid {
			t := r.UnsubAt.Time.UTC()
			e.UnsubAt = &t
		}
		out.Items = append(out.Items, e)
	}
	return out, nil
}
