package campaigns

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// The campaign calendar (15e): a month of campaigns and their emails on the Calendar tab, and each member's private
// calendar link that Google Calendar reads. Plan: PHASE-15-CAMPAIGNS-PLAN.md 10.10.

// CalendarCampaign is a campaign on the calendar: its days and its state today.
type CalendarCampaign struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Code     string  `json:"code"`
	State    string  `json:"state"`
	StartsOn string  `json:"starts_on"`
	EndsOn   *string `json:"ends_on"`
}

// CalendarEmail is an email that waits for, went at or was set for a time.
type CalendarEmail struct {
	ID            string    `json:"id"`
	CampaignID    string    `json:"campaign_id"`
	CampaignTitle string    `json:"campaign_title"`
	Subject       string    `json:"subject"`
	State         string    `json:"state"`
	At            time.Time `json:"at"`
}

// CalendarMonth is one month of the calendar, "2026-12".
type CalendarMonth struct {
	Month     string             `json:"month"`
	Campaigns []CalendarCampaign `json:"campaigns"`
	Emails    []CalendarEmail    `json:"emails"`
}

// CalendarLink is the member's own calendar link: whether it is on, when it was made and when a calendar last read
// it. URL is there only in the answer that made it: the link is never kept, only its fingerprint.
type CalendarLink struct {
	On     bool       `json:"on"`
	MadeAt *time.Time `json:"made_at"`
	ReadAt *time.Time `json:"read_at"`
	URL    string     `json:"url,omitempty"`
}

var monthShape = regexp.MustCompile(`^(19|20|21)\d{2}-(0[1-9]|1[0-2])$`)

// tokenShape is a link secret as auth.NewToken makes it: 32 random bytes, base64url.
var tokenShape = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

var errNoFeed = problem(http.StatusNotFound, "NOT_FOUND", "This calendar link is not in use any more.", nil)

// WithCalendar sets Mission Control's own address, which the calendar link and each entry's link start with.
func (s *Service) WithCalendar(publicBase string) *Service {
	s.appBase = strings.TrimRight(publicBase, "/")
	return s
}

// monthStart is the first day of the month in IST; "" means this month.
func monthStart(month string, now time.Time) (time.Time, error) {
	if month == "" {
		n := now.In(gst.IST)
		return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, gst.IST), nil
	}
	if !monthShape.MatchString(month) {
		return time.Time{}, invalid(map[string]string{"month": "Choose a month like 2026-12."})
	}
	t, err := time.ParseInLocation("2006-01", month, gst.IST)
	if err != nil {
		return time.Time{}, invalid(map[string]string{"month": "Choose a month like 2026-12."})
	}
	return t, nil
}

// calendarCap is the most campaigns, and the most emails, one read answers (LIMIT in campaign_calendar.sql).
const calendarCap = 2000

// span reads the campaigns with days from first up to (not including) end, and the emails timed in it.
func (s *Service) span(ctx context.Context, first, end time.Time) ([]dbq.CalendarCampaignsRow, []dbq.CalendarEmailsRow, error) {
	date := func(t time.Time) pgtype.Date {
		return pgtype.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	}
	cs, err := s.q.CalendarCampaigns(ctx, dbq.CalendarCampaignsParams{FirstDay: date(first), LastDay: date(end.AddDate(0, 0, -1))})
	if err != nil {
		return nil, nil, fmt.Errorf("read the calendar campaigns: %w", err)
	}
	es, err := s.q.CalendarEmails(ctx, dbq.CalendarEmailsParams{FromAt: first, ToAt: end})
	if err != nil {
		return nil, nil, fmt.Errorf("read the calendar emails: %w", err)
	}
	if len(cs) >= calendarCap || len(es) >= calendarCap {
		slog.WarnContext(ctx, "The campaign calendar reached its limit, so its latest entries are left out", "campaigns", len(cs), "emails", len(es))
	}
	return cs, es, nil
}

// Month answers a month of campaigns and emails for the Calendar tab; "" is this month in IST.
func (s *Service) Month(ctx context.Context, a Actor, month string) (CalendarMonth, error) {
	if !s.mayView(a) {
		return CalendarMonth{}, forbidden("Your role does not see campaigns.")
	}
	first, err := monthStart(month, s.now())
	if err != nil {
		return CalendarMonth{}, err
	}
	crows, erows, err := s.span(ctx, first, first.AddDate(0, 1, 0))
	if err != nil {
		return CalendarMonth{}, err
	}
	now := s.now()
	out := CalendarMonth{Month: first.Format("2006-01"), Campaigns: make([]CalendarCampaign, 0, len(crows)), Emails: make([]CalendarEmail, 0, len(erows))}
	for _, r := range crows {
		out.Campaigns = append(out.Campaigns, CalendarCampaign{ID: r.ID, Title: r.Title, Code: r.Code,
			State: stateOf(r.StartsOn, r.EndsOn, r.HasScheduled, now), StartsOn: text(day(r.StartsOn)), EndsOn: day(r.EndsOn)})
	}
	for _, r := range erows {
		out.Emails = append(out.Emails, CalendarEmail{ID: r.ID, CampaignID: r.CampaignID, CampaignTitle: r.CampaignTitle,
			Subject: r.Subject, State: r.State, At: r.SendAt})
	}
	return out, nil
}

// CalendarLinkOf answers whether the member has a calendar link on, without the link itself.
func (s *Service) CalendarLinkOf(ctx context.Context, a Actor) (CalendarLink, error) {
	if !s.mayView(a) {
		return CalendarLink{}, forbidden("Your role does not see campaigns.")
	}
	row, err := s.q.CalendarFeedOf(ctx, a.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CalendarLink{}, nil
	}
	if err != nil {
		return CalendarLink{}, fmt.Errorf("read the calendar link: %w", err)
	}
	return CalendarLink{On: true, MadeAt: &row.CreatedAt, ReadAt: row.ReadAt}, nil
}

// MakeCalendarLink makes the member a new private calendar link; an old one stops at once. The link is answered
// this once and never kept.
func (s *Service) MakeCalendarLink(ctx context.Context, a Actor) (CalendarLink, error) {
	if !s.mayView(a) {
		return CalendarLink{}, forbidden("Your role does not see campaigns.")
	}
	if s.appBase == "" {
		return CalendarLink{}, problem(http.StatusServiceUnavailable, "NOT_CONFIGURED", "Calendar links are not set up here yet.", nil)
	}
	token, err := auth.NewToken()
	if err != nil {
		return CalendarLink{}, err
	}
	var made time.Time
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		_, err := q.CalendarFeedOf(ctx, a.ID)
		had := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read the calendar link: %w", err)
		}
		if made, err = q.SaveCalendarFeed(ctx, dbq.SaveCalendarFeedParams{StaffID: a.ID, TokenHash: auth.HashToken(token)}); err != nil {
			return fmt.Errorf("save the calendar link: %w", err)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCampaignCalendarLinkMade,
			Entity: audit.EntityStaffUser, EntityID: a.ID, Before: map[string]any{"on": had}, After: map[string]any{"on": true}})
	})
	if err != nil {
		return CalendarLink{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Campaign calendar link made by %s", a.Name))
	return CalendarLink{On: true, MadeAt: &made, URL: s.appBase + "/v1/calendar/" + token + ".ics"}, nil
}

// RemoveCalendarLink turns the member's calendar link off; calendars that read it stop getting campaigns.
func (s *Service) RemoveCalendarLink(ctx context.Context, a Actor) error {
	if !s.mayView(a) {
		return forbidden("Your role does not see campaigns.")
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		n, err := q.DeleteCalendarFeed(ctx, a.ID)
		if err != nil {
			return fmt.Errorf("turn the calendar link off: %w", err)
		}
		if n == 0 {
			return nil
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCampaignCalendarLinkRemoved,
			Entity: audit.EntityStaffUser, EntityID: a.ID, Before: map[string]any{"on": true}, After: map[string]any{"on": false}})
	})
	if err == nil {
		slog.InfoContext(ctx, fmt.Sprintf("Campaign calendar link turned off by %s", a.Name))
	}
	return err
}

// Feed is the calendar file behind a private link, for a calendar app: campaigns and emails from a year back to a
// year ahead. The link works only while its member is active and may see campaigns; anything else reads as gone.
func (s *Service) Feed(ctx context.Context, token string) (string, error) {
	if !tokenShape.MatchString(token) {
		return "", errNoFeed
	}
	who, err := s.q.CalendarFeedByHash(ctx, auth.HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNoFeed
	}
	if err != nil {
		return "", fmt.Errorf("read the calendar link: %w", err)
	}
	if who.Status != "active" || !auth.Can(who.Role, auth.PermCampaignsView) {
		return "", errNoFeed
	}
	if err := s.q.NoteCalendarFeedRead(ctx, who.StaffID); err != nil {
		slog.WarnContext(ctx, "Could not note the campaign calendar read", "err", err)
	}
	this, _ := monthStart("", s.now())
	crows, erows, err := s.span(ctx, this.AddDate(-1, 0, 0), this.AddDate(1, 1, 0))
	if err != nil {
		return "", err
	}
	brand, err := site.PublishedBrand(ctx, s.q)
	if err != nil {
		return "", err
	}
	events := make([]icsEvent, 0, len(crows)+len(erows))
	for _, r := range crows {
		last := r.StartsOn.Time
		if r.EndsOn.Valid {
			last = r.EndsOn.Time
		}
		e := icsEvent{UID: "campaign-" + r.ID + "@norave", Stamp: r.UpdatedAt, Day: r.StartsOn.Time, Last: last,
			Summary: r.Title, URL: s.pageOf(r.ID)}
		if r.Code != "" {
			e.Text = "Code " + r.Code
		}
		events = append(events, e)
	}
	for _, r := range erows {
		subject := r.Subject
		if subject == "" {
			subject = "Campaign email"
		}
		events = append(events, icsEvent{UID: "email-" + r.ID + "@norave", Stamp: r.UpdatedAt, At: r.SendAt, Minutes: 30,
			Summary: "Email: " + subject, Text: "For " + r.CampaignTitle, URL: s.pageOf(r.CampaignID), Cancelled: r.State == "stopped"})
	}
	return icsCalendar(brand+" campaigns", events), nil
}

// pageOf is a campaign's page in Mission Control.
func (s *Service) pageOf(id string) string {
	if s.appBase == "" {
		return ""
	}
	return s.appBase + "/campaigns/" + url.PathEscape(id)
}
