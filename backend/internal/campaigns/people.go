package campaigns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/people"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Who a campaign is for (15c). People from our lists are kept only as a link to the shopper, so a shopper who is
// forgotten or removed leaves every campaign; people from a file keep the details the file gave. Only owners and
// admins (people.manage) add people and see who they are; everyone who sees campaigns sees the counts.

// Limits of a campaign's people.
const (
	MaxPeople   = 20000
	PageSize    = 20
	maxFileName = 120
	maxSearch   = 80
)

// Where people came from.
const (
	SourceBatch      = "batch"
	SourceOffers     = "offers"
	SourceBuyers     = "buyers"
	SourceProduct    = "product"
	SourceCollection = "collection"
	SourceCampaign   = "campaign"
	SourceFile       = "file"
)

// noManage is what a person who may not add people reads, next to the controls and from the server.
const noManage = "Only owners and admins add people and see who they are."

var (
	errGroupGone  = problem(http.StatusNotFound, "NOT_FOUND", "These people are not on the campaign any more.", nil)
	errPersonGone = problem(http.StatusNotFound, "NOT_FOUND", "This person is not on the campaign any more.", nil)
	errTooMany    = problem(http.StatusUnprocessableEntity, "TOO_MANY_PEOPLE", "A campaign holds at most 20,000 people. Remove a group first.", nil)
)

func (s *Service) mayManage(a Actor) bool {
	return s.mayView(a) && auth.Can(a.Role, auth.PermPeopleManage)
}

// Group is the people added from one place, one list or one file.
type Group struct {
	Source       string    `json:"source"`
	Ref          string    `json:"ref"`
	Label        string    `json:"label"`
	People       int       `json:"people"`
	WithEmail    int       `json:"with_email"`
	PhoneOnly    int       `json:"phone_only"`
	NoravePeople int       `json:"norave_people"`
	LastAddedAt  time.Time `json:"last_added_at"`
}

// Audience is how many a campaign is for, by group.
type Audience struct {
	Total        int     `json:"total"`
	WithEmail    int     `json:"with_email"`
	PhoneOnly    int     `json:"phone_only"`
	NoravePeople int     `json:"norave_people"`
	Groups       []Group `json:"groups"`
	CanManage    bool    `json:"can_manage"`
}

// Person is one person on a campaign, with the email and number partly hidden.
type Person struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	NoravePerson bool      `json:"norave_person"`
	CustomerID   string    `json:"customer_id"`
	Source       string    `json:"source"`
	SourceLabel  string    `json:"source_label"`
	AddedAt      time.Time `json:"added_at"`
}

// PeoplePage is one page of a campaign's people.
type PeoplePage struct {
	Items    []Person `json:"items"`
	Total    int      `json:"total"`
	Page     int      `json:"page"`
	PageSize int      `json:"page_size"`
}

// Source is a list people can be added from, with how many are on it now.
type Source struct {
	Kind   string `json:"kind"`
	Ref    string `json:"ref"`
	Label  string `json:"label"`
	People int    `json:"people"`
}

// Sources are the lists a campaign can take people from.
type Sources struct {
	Items []Source `json:"items"`
}

// Preview is what a file would add, before anything is saved.
type Preview struct {
	FileName     string   `json:"file_name"`
	Rows         int      `json:"rows"`
	Found        int      `json:"found"`
	WithEmail    int      `json:"with_email"`
	PhoneOnly    int      `json:"phone_only"`
	Joined       int      `json:"joined"`
	NoravePeople int      `json:"norave_people"`
	Already      int      `json:"already"`
	New          int      `json:"new"`
	UnreadTotal  int      `json:"unread_total"`
	Unread       []Unread `json:"unread"`
}

// Added is the campaign's people after an addition.
type Added struct {
	Added    int      `json:"added"`
	Already  int      `json:"already"`
	Audience Audience `json:"audience"`
}

// Audience answers the counts of a campaign's people. Everyone who sees campaigns sees them.
func (s *Service) Audience(ctx context.Context, a Actor, id string) (Audience, error) {
	if !s.mayView(a) {
		return Audience{}, forbidden("Your role does not see campaigns.")
	}
	if err := s.exists(ctx, id); err != nil {
		return Audience{}, err
	}
	return s.audience(ctx, s.q, id, s.mayManage(a))
}

func (s *Service) exists(ctx context.Context, id string) error {
	if !auth.IsUUID(id) {
		return errNotFound
	}
	if _, err := s.q.GetCampaign(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	} else if err != nil {
		return fmt.Errorf("read campaign: %w", err)
	}
	return nil
}

func (s *Service) audience(ctx context.Context, q *dbq.Queries, id string, canManage bool) (Audience, error) {
	rows, err := q.CampaignPeopleGroups(ctx, id)
	if err != nil {
		return Audience{}, fmt.Errorf("read campaign people: %w", err)
	}
	out := Audience{Groups: make([]Group, 0, len(rows)), CanManage: canManage}
	for _, r := range rows {
		g := Group{Source: r.Source, Ref: r.SourceRef, Label: r.SourceLabel, People: int(r.People), WithEmail: int(r.WithEmail),
			PhoneOnly: int(r.PhoneOnly), NoravePeople: int(r.NoravePeople), LastAddedAt: r.LastAddedAt.UTC()}
		out.Groups = append(out.Groups, g)
		out.Total += g.People
		out.WithEmail += g.WithEmail
		out.PhoneOnly += g.PhoneOnly
		out.NoravePeople += g.NoravePeople
	}
	return out, nil
}

// People answers one page of a campaign's people, newest first, with their email and number partly hidden (People
// shows them in full, audited). search matches a name, an email or three or more digits of a number.
func (s *Service) People(ctx context.Context, a Actor, id, search string, page int) (PeoplePage, error) {
	if !s.mayManage(a) {
		return PeoplePage{}, forbidden(noManage)
	}
	if err := s.exists(ctx, id); err != nil {
		return PeoplePage{}, err
	}
	page = min(max(page, 1), MaxPeople/PageSize)
	p := dbq.CampaignPeopleListParams{CampaignID: id, PageOffset: int32((page - 1) * PageSize), PageSize: PageSize}
	search = strings.TrimSpace(search)
	if utf8.RuneCountInString(search) > maxSearch {
		search = string([]rune(search)[:maxSearch])
	}
	if search != "" {
		like := escapeLike(search)
		p.Q = &like
		if d := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, search); len(d) >= 3 {
			p.Digits = &d
		}
	}
	rows, err := s.q.CampaignPeopleList(ctx, p)
	if err != nil {
		return PeoplePage{}, fmt.Errorf("list campaign people: %w", err)
	}
	out := PeoplePage{Items: make([]Person, 0, len(rows)), Page: page, PageSize: PageSize}
	for _, r := range rows {
		out.Total = int(r.TotalRows)
		out.Items = append(out.Items, Person{ID: r.ID, Name: r.FullName, Email: people.MaskEmail(r.Email), Phone: people.MaskPhone(r.Phone),
			NoravePerson: r.IsPerson, CustomerID: r.CustomerID, Source: r.Source, SourceLabel: r.SourceLabel, AddedAt: r.AddedAt.UTC()})
	}
	return out, nil
}

// Sources answers the lists this campaign can take people from: only people who said yes are on each.
func (s *Service) Sources(ctx context.Context, a Actor, id string) (Sources, error) {
	if !s.mayManage(a) {
		return Sources{}, forbidden(noManage)
	}
	if err := s.exists(ctx, id); err != nil {
		return Sources{}, err
	}
	now := s.now()
	batch, err := s.q.PeopleBatchCounts(ctx, dbq.PeopleBatchCountsParams{TodayFrom: now, WeekFrom: now})
	if err != nil {
		return Sources{}, fmt.Errorf("count batch people: %w", err)
	}
	counts, err := s.q.CampaignPeopleSourceCounts(ctx)
	if err != nil {
		return Sources{}, fmt.Errorf("count offers and buyers: %w", err)
	}
	out := Sources{Items: []Source{
		{Kind: SourceBatch, Label: labelOf(SourceBatch, ""), People: int(batch.People)},
		{Kind: SourceOffers, Label: labelOf(SourceOffers, ""), People: int(counts.Offers)},
		{Kind: SourceBuyers, Label: labelOf(SourceBuyers, ""), People: int(counts.Buyers)},
	}}
	lists, err := s.q.PeopleLists(ctx, dbq.PeopleListsParams{TodayFrom: now, WeekFrom: now})
	if err != nil {
		return Sources{}, fmt.Errorf("read notify me lists: %w", err)
	}
	for _, l := range lists {
		// A wait for one size (G3) is answered by its own email, never by a campaign.
		if l.Name != "" && l.Agreed > 0 && l.Kind != "variant" {
			out.Items = append(out.Items, Source{Kind: l.Kind, Ref: l.ID, Label: labelOf(l.Kind, l.Name), People: int(l.Agreed)})
		}
	}
	others, err := s.q.CampaignsWithPeople(ctx, id)
	if err != nil {
		return Sources{}, fmt.Errorf("read other campaigns: %w", err)
	}
	for _, c := range others {
		out.Items = append(out.Items, Source{Kind: SourceCampaign, Ref: c.ID, Label: labelOf(SourceCampaign, c.Title), People: int(c.People)})
	}
	return out, nil
}

// labelOf is how a group is named on the campaign.
func labelOf(kind, name string) string {
	switch kind {
	case SourceBatch:
		return "Every new batch"
	case SourceOffers:
		return "Said yes to offers"
	case SourceBuyers:
		return "Past buyers"
	case SourceProduct, SourceCollection:
		return "Notify me: " + name
	case SourceCampaign:
		return "Campaign: " + name
	}
	return name
}

// AddList adds the people on one of our lists. Someone already on the campaign is left as they are.
func (s *Service) AddList(ctx context.Context, a Actor, id, kind, ref string) (Added, error) {
	if !s.mayManage(a) {
		return Added{}, forbidden(noManage)
	}
	ref = strings.ToLower(strings.TrimSpace(ref))
	switch kind {
	case SourceBatch, SourceOffers, SourceBuyers:
		ref = ""
	case SourceProduct, SourceCollection, SourceCampaign:
		if !auth.IsUUID(ref) || ref == strings.ToLower(id) {
			return Added{}, invalid(map[string]string{"ref": "Choose the list again."})
		}
	default:
		return Added{}, invalid(map[string]string{"kind": "Choose a list."})
	}
	var out Added
	var title, label string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		cur, err := lockLive(ctx, q, id)
		if err != nil {
			return err
		}
		title = cur.Title
		if _, err := LinkKnownPeople(ctx, q, &id); err != nil {
			return err
		}
		var ids []string
		offered := 0
		var added int64
		switch kind {
		case SourceBatch:
			rows, err := q.PeopleBatchExport(ctx)
			if err != nil {
				return fmt.Errorf("read batch people: %w", err)
			}
			for _, r := range rows {
				ids = append(ids, r.ID)
			}
		case SourceOffers:
			if ids, err = q.OfferPeopleIDs(ctx); err != nil {
				return fmt.Errorf("read offers people: %w", err)
			}
		case SourceBuyers:
			if ids, err = q.BuyerIDs(ctx); err != nil {
				return fmt.Errorf("read buyers: %w", err)
			}
		case SourceProduct, SourceCollection:
			name, err := q.PeopleListName(ctx, dbq.PeopleListNameParams{Kind: kind, ID: ref})
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid(map[string]string{"ref": "That list is not here any more."})
			} else if err != nil {
				return fmt.Errorf("read list name: %w", err)
			}
			label = labelOf(kind, name)
			rows, err := q.PeopleListExport(ctx, dbq.PeopleListExportParams{Kind: kind, ID: ref})
			if err != nil {
				return fmt.Errorf("read list people: %w", err)
			}
			for _, r := range rows {
				ids = append(ids, r.ID)
			}
		case SourceCampaign:
			from, err := q.GetCampaign(ctx, ref)
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid(map[string]string{"ref": "That campaign is not here any more."})
			} else if err != nil {
				return fmt.Errorf("read campaign: %w", err)
			}
			label = labelOf(kind, from.Title)
			n, err := q.CampaignPeopleCount(ctx, ref)
			if err != nil {
				return fmt.Errorf("count campaign people: %w", err)
			}
			offered = int(n)
			if added, err = q.CampaignCopyPeople(ctx, dbq.CampaignCopyPeopleParams{CampaignID: id, SourceRef: ref, SourceLabel: label,
				ByName: a.Name, FromID: ref}); err != nil {
				return fmt.Errorf("copy campaign people: %w", err)
			}
		}
		if label == "" {
			label = labelOf(kind, "")
		}
		if kind != SourceCampaign {
			offered = len(ids)
			if len(ids) > 0 {
				if added, err = q.CampaignAddPeopleLinks(ctx, dbq.CampaignAddPeopleLinksParams{CampaignID: id, Source: kind, SourceRef: ref,
					SourceLabel: label, ByName: a.Name, Ids: ids}); err != nil {
					return fmt.Errorf("add campaign people: %w", err)
				}
			}
		}
		out.Added, out.Already = int(added), max(offered-int(added), 0)
		if added == 0 {
			return nil
		}
		if err := underCap(ctx, q, id); err != nil {
			return err
		}
		return record(ctx, q, a, audit.ActionCampaignPeopleAdded, id, nil, map[string]any{"title": cur.Title, "source": kind, "list": label, "added": added})
	})
	if err != nil {
		return Added{}, err
	}
	if out.Added > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("People added to campaign %s by %s", title, a.Name), "list", label, "added", out.Added)
	}
	out.Audience, err = s.audience(ctx, s.q, id, true)
	return out, err
}

// LinkKnownPeople turns people from a file who now shop with NORAVÉ into a link to them, on one campaign (id) or on
// every campaign (nil, the daily job), so forgetting a shopper on the store also reaches anyone a file brought in
// before they shopped. It answers how many rows were linked or joined into a link already there.
func LinkKnownPeople(ctx context.Context, q *dbq.Queries, id *string) (int64, error) {
	var total int64
	for _, step := range []func(context.Context, *string) (int64, error){q.DropKnownDuplicates, q.LinkKnownByEmail, q.DropKnownDuplicates, q.LinkKnownByPhone} {
		n, err := step(ctx, id)
		if err != nil {
			return total, fmt.Errorf("link known campaign people: %w", err)
		}
		total += n
	}
	return total, nil
}

func underCap(ctx context.Context, q *dbq.Queries, id string) error {
	n, err := q.CampaignPeopleCount(ctx, id)
	if err != nil {
		return fmt.Errorf("count campaign people: %w", err)
	}
	if n > MaxPeople {
		return errTooMany
	}
	return nil
}

// fileRow is a person from a file who is not a NORAVÉ person, as CampaignAddPeopleRows reads it.
type fileRow struct {
	Email string `json:"email"`
	Phone string `json:"phone"`
	Name  string `json:"name"`
}

// planned is what a file adds: links to NORAVÉ people found by their email or number, and everyone else as a row.
type planned struct {
	links   []string
	rows    []fileRow
	preview Preview
}

// plan matches what a file held against our people and against who is on the campaign already.
func plan(ctx context.Context, q *dbq.Queries, id, name string, rd Read) (planned, error) {
	var emails, phones []string
	for _, f := range rd.People {
		if f.Email != "" {
			emails = append(emails, f.Email)
		}
		if f.Phone != "" {
			phones = append(phones, f.Phone)
		}
	}
	matches, err := q.CustomersByContact(ctx, dbq.CustomersByContactParams{Emails: emails, Phones: phones})
	if err != nil {
		return planned{}, fmt.Errorf("match people: %w", err)
	}
	byEmail, byPhone := map[string]string{}, map[string]string{}
	for _, m := range matches {
		if m.Email != "" {
			byEmail[m.Email] = m.ID
		}
		if m.Phone != "" {
			byPhone[m.Phone] = m.ID
		}
	}
	keys, err := q.CampaignPeopleKeys(ctx, id)
	if err != nil {
		return planned{}, fmt.Errorf("read campaign people: %w", err)
	}
	here := map[string]bool{}
	for _, k := range keys {
		here["c:"+k.CustomerID], here["e:"+k.Email], here["p:"+k.Phone] = true, true, true
	}
	p := planned{preview: Preview{FileName: name, Rows: rd.Rows, Joined: rd.Joined, UnreadTotal: rd.UnreadTotal, Unread: rd.Unread}}
	if p.preview.Unread == nil {
		p.preview.Unread = []Unread{}
	}
	linked := map[string]bool{}
	for _, f := range rd.People {
		cid := byEmail[f.Email]
		if cid == "" {
			cid = byPhone[f.Phone]
		}
		if cid != "" && linked[cid] { // two lines of the file are the same NORAVÉ person
			p.preview.Joined++
			continue
		}
		if f.Email != "" {
			p.preview.WithEmail++
		} else {
			p.preview.PhoneOnly++
		}
		if cid != "" {
			linked[cid] = true
			p.preview.NoravePeople++
			if here["c:"+cid] {
				p.preview.Already++
			} else {
				p.links = append(p.links, cid)
			}
			continue
		}
		if (f.Email != "" && here["e:"+f.Email]) || (f.Phone != "" && here["p:"+f.Phone]) {
			p.preview.Already++
			continue
		}
		p.rows = append(p.rows, fileRow{Email: f.Email, Phone: f.Phone, Name: f.Name})
	}
	p.preview.Found = p.preview.WithEmail + p.preview.PhoneOnly
	p.preview.New = len(p.links) + len(p.rows)
	return p, nil
}

// fileLabel is the file's name as the group shows it: no folders, no control letters, at most 120 letters.
func fileLabel(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name))
	if name == "" || name == "." || name == "/" {
		return "A file"
	}
	if utf8.RuneCountInString(name) > maxFileName {
		name = string([]rune(name)[:maxFileName])
	}
	return name
}

func fileProblem(err error) error {
	var fe FileError
	if errors.As(err, &fe) {
		return problem(http.StatusUnprocessableEntity, "FILE_UNREADABLE", fe.Msg, map[string]string{"file": fe.Msg})
	}
	return err
}

// PreviewFile reads a file and says what importing it would add. Nothing is saved.
func (s *Service) PreviewFile(ctx context.Context, a Actor, id, name string, b []byte) (Preview, error) {
	if !s.mayManage(a) {
		return Preview{}, forbidden(noManage)
	}
	if err := s.exists(ctx, id); err != nil {
		return Preview{}, err
	}
	rd, err := ReadPeople(name, b)
	if err != nil {
		return Preview{}, fileProblem(err)
	}
	p, err := plan(ctx, s.q, id, fileLabel(name), rd)
	return p.preview, err
}

// ImportFile reads the file again and adds its people as one group named after the file.
func (s *Service) ImportFile(ctx context.Context, a Actor, id, name string, b []byte) (Added, error) {
	if !s.mayManage(a) {
		return Added{}, forbidden(noManage)
	}
	rd, err := ReadPeople(name, b)
	if err != nil {
		return Added{}, fileProblem(err)
	}
	label := fileLabel(name)
	var out Added
	var title string
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		cur, err := lockLive(ctx, q, id)
		if err != nil {
			return err
		}
		title = cur.Title
		if _, err := LinkKnownPeople(ctx, q, &id); err != nil {
			return err
		}
		p, err := plan(ctx, q, id, label, rd)
		if err != nil {
			return err
		}
		ref := s.now().UTC().Format(time.RFC3339Nano) // each import is its own group, even of the same file
		var added int64
		if len(p.links) > 0 {
			if added, err = q.CampaignAddPeopleLinks(ctx, dbq.CampaignAddPeopleLinksParams{CampaignID: id, Source: SourceFile, SourceRef: ref,
				SourceLabel: label, ByName: a.Name, Ids: p.links}); err != nil {
				return fmt.Errorf("add campaign people: %w", err)
			}
		}
		if len(p.rows) > 0 {
			rows, err := json.Marshal(p.rows)
			if err != nil {
				return err
			}
			n, err := q.CampaignAddPeopleRows(ctx, dbq.CampaignAddPeopleRowsParams{CampaignID: id, SourceRef: ref, SourceLabel: label,
				ByName: a.Name, Rows: rows})
			if err != nil {
				return fmt.Errorf("add campaign people from the file: %w", err)
			}
			added += n
		}
		out.Added, out.Already = int(added), p.preview.Already+(p.preview.New-int(added))
		if added == 0 {
			return nil
		}
		if err := underCap(ctx, q, id); err != nil {
			return err
		}
		// Counts and the file's name only, never an address.
		return record(ctx, q, a, audit.ActionCampaignPeopleAdded, id, nil, map[string]any{"title": cur.Title, "source": SourceFile, "list": label,
			"added": added, "rows": rd.Rows, "unread": rd.UnreadTotal})
	})
	if err != nil {
		return Added{}, err
	}
	if out.Added > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("People imported to campaign %s by %s", title, a.Name), "file", label, "added", out.Added)
	}
	out.Audience, err = s.audience(ctx, s.q, id, true)
	return out, err
}

// RemoveGroup takes the people of one group off the campaign. They stay on our lists.
func (s *Service) RemoveGroup(ctx context.Context, a Actor, id, source, ref string) (Audience, error) {
	if !s.mayManage(a) {
		return Audience{}, forbidden(noManage)
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		cur, err := lockLive(ctx, q, id)
		if err != nil {
			return err
		}
		groups, err := q.CampaignPeopleGroups(ctx, id)
		if err != nil {
			return fmt.Errorf("read campaign people: %w", err)
		}
		label := ""
		for _, g := range groups {
			if g.Source == source && g.SourceRef == ref {
				label = g.SourceLabel
			}
		}
		n, err := q.CampaignRemovePeopleGroup(ctx, dbq.CampaignRemovePeopleGroupParams{CampaignID: id, Source: source, SourceRef: ref})
		if err != nil {
			return fmt.Errorf("remove campaign people: %w", err)
		}
		if n == 0 {
			return errGroupGone
		}
		return record(ctx, q, a, audit.ActionCampaignPeopleRemoved, id, map[string]any{"title": cur.Title, "source": source, "list": label, "removed": n}, nil)
	})
	if err != nil {
		return Audience{}, err
	}
	return s.audience(ctx, s.q, id, true)
}

// RemovePerson takes one person off the campaign. They stay on our lists.
func (s *Service) RemovePerson(ctx context.Context, a Actor, id, personID string) (Audience, error) {
	if !s.mayManage(a) {
		return Audience{}, forbidden(noManage)
	}
	if !auth.IsUUID(personID) {
		return Audience{}, errPersonGone
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		cur, err := lockLive(ctx, q, id)
		if err != nil {
			return err
		}
		n, err := q.CampaignRemovePerson(ctx, dbq.CampaignRemovePersonParams{CampaignID: id, ID: personID})
		if err != nil {
			return fmt.Errorf("remove campaign person: %w", err)
		}
		if n == 0 {
			return errPersonGone
		}
		return record(ctx, q, a, audit.ActionCampaignPeopleRemoved, id, map[string]any{"title": cur.Title, "removed": n}, nil)
	})
	if err != nil {
		return Audience{}, err
	}
	return s.audience(ctx, s.q, id, true)
}
