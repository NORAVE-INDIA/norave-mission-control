package vendors

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/expenses"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// BIS licences on a vendor (Phase 12, step 12d). People who see purchase orders read them; owners, admins and finance
// add, change and remove them. One optional file each (a photo or PDF), kept as expense bills are. Removing one marks
// it; nothing is deleted. Plan: PHASE-12-SOURCING-PLAN.md, "12d in detail".

const (
	maxLicenceNumber   = 60
	maxLicenceStandard = 60
	maxLicenceCovers   = 300
	licenceUploadTTL   = 15 * time.Minute
)

var (
	errLicenceForbidden = problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and finance add or change BIS licences.", nil)
	errLicenceNotHere   = problem(http.StatusNotFound, "NOT_FOUND", "That licence is not here.", nil)
	errLicenceStale     = problem(http.StatusConflict, "STALE_VERSION", "Someone changed this licence since you opened it. Close it and open it again to see their changes.", nil)
	errLicenceStorage   = problem(http.StatusServiceUnavailable, "STORAGE_OFF", "Licence files cannot be kept until file storage is set up.", nil)
	errLicenceMissing   = problem(http.StatusNotFound, "UPLOAD_NOT_FOUND", "The licence file did not finish uploading. Please add it again.", nil)
	uploadToken         = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// LicenceInput is a licence as typed. FileToken names an upload to keep with it; RemoveFile takes the kept file off.
type LicenceInput struct {
	Version    int    `json:"version" validate:"min=0,max=1000000"`
	Number     string `json:"number" validate:"max=200"`
	Standard   string `json:"standard" validate:"max=200"`
	Covers     string `json:"covers" validate:"max=1000"`
	ValidFrom  string `json:"valid_from" validate:"max=20"`
	ValidUntil string `json:"valid_until" validate:"max=20"`
	FileToken  string `json:"file_token" validate:"max=40"`
	FileName   string `json:"file_name" validate:"max=500"`
	RemoveFile bool   `json:"remove_file"`
}

// Licence is one BIS licence as the screens show it. State is not_yet, valid, ending (within 30 days) or ended.
type Licence struct {
	ID            string    `json:"id"`
	Number        string    `json:"number"`
	Standard      string    `json:"standard"`
	Covers        string    `json:"covers"`
	ValidFrom     string    `json:"valid_from"`
	ValidUntil    string    `json:"valid_until"`
	State         string    `json:"state"`
	FileKind      string    `json:"file_kind"` // pdf, photo or "" with no file
	FileName      string    `json:"file_name"`
	Version       int       `json:"version"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedByName string    `json:"updated_by_name"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// BIS is a vendor's BIS line, shared with purchase orders and batches.
type BIS = catalog.BIS

// LicenceTicket is the signed link the browser sends a licence file to.
type LicenceTicket struct {
	ID        string            `json:"id"`
	UploadURL string            `json:"upload_url"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// LicenceFile is a stored licence file ready for the browser.
type LicenceFile struct {
	Bytes       []byte
	ContentType string
	FileName    string
}

func (s *Service) today() time.Time {
	t := s.now().In(gst.IST)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, gst.IST)
}

func dateOf(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func dayText(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

// mayReadLicences is everyone who sees purchase orders; a partner's own rights do not reach licences.
func mayReadLicences(a Actor) bool { return auth.Can(a.Role, auth.PermPurchasesView) }

func mayChangeLicences(a Actor) bool { return auth.Can(a.Role, auth.PermVendorsManage) }

func cleanLicence(in LicenceInput) (LicenceInput, time.Time, time.Time, map[string]string) {
	bad := map[string]string{}
	out := in
	out.Number = strings.ToUpper(strings.Join(strings.Fields(in.Number), " "))
	out.Standard = strings.Join(strings.Fields(in.Standard), " ")
	out.Covers = strings.TrimSpace(in.Covers)
	switch {
	case out.Number == "":
		bad["number"] = "Write the licence number as it is on the licence."
	case tooLong(out.Number, maxLicenceNumber):
		bad["number"] = fmt.Sprintf("Keep it to %d letters.", maxLicenceNumber)
	}
	switch {
	case out.Standard == "":
		bad["standard"] = "Write the Indian Standard it is for, like IS 17043."
	case tooLong(out.Standard, maxLicenceStandard):
		bad["standard"] = fmt.Sprintf("Keep it to %d letters.", maxLicenceStandard)
	}
	if tooLong(out.Covers, maxLicenceCovers) {
		bad["covers"] = fmt.Sprintf("Keep it to %d letters.", maxLicenceCovers)
	}
	from, errFrom := time.ParseInLocation(time.DateOnly, in.ValidFrom, gst.IST)
	until, errUntil := time.ParseInLocation(time.DateOnly, in.ValidUntil, gst.IST)
	if errFrom != nil {
		bad["valid_from"] = "Choose the day the licence starts."
	}
	if errUntil != nil {
		bad["valid_until"] = "Choose the last day the licence is in force."
	}
	if errFrom == nil && errUntil == nil && until.Before(from) {
		bad["valid_until"] = "The last day comes on or after the first."
	}
	if in.FileToken != "" && !uploadToken.MatchString(in.FileToken) {
		bad["file"] = "The file did not finish uploading. Please add it again."
	}
	return out, from, until, bad
}

// licencesOf reads a vendor's kept licences with their state today.
func (s *Service) licencesOf(ctx context.Context, vendorID string) ([]Licence, error) {
	rows, err := s.q.VendorLicences(ctx, vendorID)
	if err != nil {
		return nil, fmt.Errorf("read licences: %w", err)
	}
	today := s.today()
	out := make([]Licence, 0, len(rows))
	for _, r := range rows {
		kind := map[string]string{"application/pdf": "pdf", "image/jpeg": "photo"}[r.FileType]
		out = append(out, Licence{ID: r.ID, Number: r.Number, Standard: r.Standard, Covers: r.Covers, ValidFrom: dayText(r.ValidFrom),
			ValidUntil: dayText(r.ValidUntil), State: catalog.LicenceState(r.ValidFrom.Time, r.ValidUntil.Time, today), FileKind: kind, FileName: r.FileName,
			Version: int(r.Version), CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt, UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

// VendorBIS is a vendor's BIS line today, or nil for someone who may not see licences.
func (s *Service) VendorBIS(ctx context.Context, a Actor, vendorID string) (*BIS, error) {
	if !mayReadLicences(a) || !auth.IsUUID(vendorID) {
		return nil, nil
	}
	return catalog.VendorBIS(ctx, s.q, vendorID, s.now())
}

// LicenceUpload signs the link the browser sends one licence file to. It waits where bills wait, so an upload never
// saved is cleared by the bills cleanup.
func (s *Service) LicenceUpload(ctx context.Context, a Actor, contentType string, size int64) (LicenceTicket, error) {
	if !mayChangeLicences(a) || !auth.IsUUID(a.ID) {
		return LicenceTicket{}, errLicenceForbidden
	}
	if s.files == nil {
		return LicenceTicket{}, errLicenceStorage
	}
	kind, err := expenses.DeclaredKind(contentType)
	if err != nil {
		return LicenceTicket{}, fileProblem(err)
	}
	if size < 1 {
		return LicenceTicket{}, fieldsProblem(map[string]string{"file": "The file is empty."})
	}
	if size > expenses.MaxBillBytes {
		return LicenceTicket{}, fileProblem(expenses.ErrFileTooLarge)
	}
	token, err := randomHex()
	if err != nil {
		return LicenceTicket{}, err
	}
	up, err := s.files.PresignPut(ctx, s.bucket, expenses.QuarantineKey(a.ID, token), kind, size, licenceUploadTTL, s.now())
	if err != nil {
		return LicenceTicket{}, fmt.Errorf("sign licence upload: %w", err)
	}
	return LicenceTicket{ID: token, UploadURL: up.URL, Headers: up.Headers, ExpiresAt: up.Expires.UTC().Truncate(time.Second)}, nil
}

func randomHex() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// fileProblem words the shared file checks for a licence.
func fileProblem(err error) error {
	switch {
	case errors.Is(err, expenses.ErrFileTooLarge):
		return problem(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "This file is too large. Send a smaller photo or the PDF of the licence.", nil)
	case errors.Is(err, expenses.ErrFileHEIC):
		return problem(http.StatusUnsupportedMediaType, "UNSUPPORTED_TYPE", "iPhone HEIC photos cannot be read here. Please send it as a JPEG or PDF.", nil)
	case errors.Is(err, expenses.ErrFileType):
		return problem(http.StatusUnsupportedMediaType, "UNSUPPORTED_TYPE", "Send the licence as a photo (JPEG, PNG or WebP) or a PDF.", nil)
	}
	return err
}

// keepFile reads a person's upload, checks and stores it under licences/, and answers its key and type. The upload
// is removed whatever happens.
func (s *Service) keepFile(ctx context.Context, a Actor, token string) (string, string, error) {
	if s.files == nil {
		return "", "", errLicenceStorage
	}
	quarantine := expenses.QuarantineKey(a.ID, token)
	defer func() {
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := s.files.Delete(dctx, s.bucket, quarantine); err != nil && !errors.Is(err, r2.ErrNotFound) {
			slog.WarnContext(dctx, "could not remove an uploaded licence file", "error", err)
		}
	}()
	data, err := s.files.Get(ctx, s.bucket, quarantine, expenses.MaxBillBytes)
	switch {
	case errors.Is(err, r2.ErrNotFound):
		return "", "", errLicenceMissing
	case errors.Is(err, r2.ErrTooLarge):
		return "", "", fileProblem(expenses.ErrFileTooLarge)
	case err != nil:
		return "", "", fmt.Errorf("read uploaded licence: %w", err)
	}
	out, contentType, err := expenses.ReadyFile(ctx, data)
	if err != nil {
		return "", "", fileProblem(err)
	}
	name, err := randomHex()
	if err != nil {
		return "", "", err
	}
	key := "licences/" + name + map[string]string{"application/pdf": ".pdf", "image/jpeg": ".jpg"}[contentType]
	if err := s.files.Put(ctx, s.bucket, key, out, contentType, "private, no-store"); err != nil {
		return "", "", fmt.Errorf("store licence file: %w", err)
	}
	return key, contentType, nil
}

func licenceAudit(vendor string, l LicenceInput) map[string]any {
	return map[string]any{"vendor": vendor, "number": l.Number, "standard": l.Standard, "covers": l.Covers, "valid_from": l.ValidFrom,
		"valid_until": l.ValidUntil, "file": l.FileName}
}

// SaveLicence adds a licence to a vendor (licenceID empty) or saves over the version the editor read, then answers the
// vendor as it is now.
func (s *Service) SaveLicence(ctx context.Context, a Actor, vendorID, licenceID string, in LicenceInput) (Vendor, error) {
	if !mayChangeLicences(a) {
		return Vendor{}, errLicenceForbidden
	}
	if !auth.IsUUID(vendorID) || (licenceID != "" && !auth.IsUUID(licenceID)) {
		return Vendor{}, errLicenceNotHere
	}
	in, from, until, bad := cleanLicence(in)
	if len(bad) > 0 {
		return Vendor{}, fieldsProblem(bad)
	}
	self := licenceID
	if self == "" {
		self = noID
	}
	if other, err := s.q.VendorLicenceNumberTaken(ctx, dbq.VendorLicenceNumberTakenParams{Number: in.Number, Self: self}); err == nil {
		return Vendor{}, fieldsProblem(map[string]string{"number": "This licence number is already on " + other + "."})
	} else if !noRows(err) {
		return Vendor{}, fmt.Errorf("check the licence number: %w", err)
	}
	// The file is stored first, so the save never waits on storage inside its transaction; a save that then fails
	// removes the new file again below.
	var key, contentType string
	if in.FileToken != "" {
		if !auth.IsUUID(a.ID) {
			return Vendor{}, errLicenceForbidden
		}
		k, t, err := s.keepFile(ctx, a, in.FileToken)
		if err != nil {
			return Vendor{}, err
		}
		key, contentType = k, t
		if strings.TrimSpace(in.FileName) == "" {
			in.FileName = "Licence"
		}
		in.FileName = expenses.CleanFileName(in.FileName)
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		vendor, err := q.GetVendor(ctx, vendorID)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		var before map[string]any
		action := audit.ActionLicenceAdded
		if licenceID == "" {
			var by *string
			if auth.IsUUID(a.ID) {
				by = &a.ID
			}
			if key == "" {
				in.FileName = ""
			}
			if _, err := q.InsertVendorLicence(ctx, dbq.InsertVendorLicenceParams{VendorID: vendorID, Number: in.Number, Standard: in.Standard,
				Covers: in.Covers, ValidFrom: dateOf(from), ValidUntil: dateOf(until), FileKey: optional(key), FileType: optional(contentType),
				FileName: optional(in.FileName), CreatedBy: by, ByName: a.Name}); err != nil {
				return err
			}
		} else {
			old, err := q.LockVendorLicence(ctx, dbq.LockVendorLicenceParams{ID: licenceID, VendorID: vendorID})
			if noRows(err) {
				return errLicenceNotHere
			}
			if err != nil {
				return err
			}
			if int(old.Version) != in.Version {
				return errLicenceStale
			}
			before = licenceAudit(vendor.Name, LicenceInput{Number: old.Number, Standard: old.Standard, Covers: old.Covers,
				ValidFrom: dayText(old.ValidFrom), ValidUntil: dayText(old.ValidUntil), FileName: old.FileName})
			before["file_key"] = old.FileKey // a replaced file stays in storage; the audit row is how to find it
			// The file kept stays unless a new one is sent or it is taken off (the old file stays in storage: a record).
			fk, ft, fn := old.FileKey, old.FileType, old.FileName
			switch {
			case key != "":
				fk, ft, fn = key, contentType, in.FileName
			case in.RemoveFile:
				fk, ft, fn = "", "", ""
			}
			in.FileName = fn
			n, err := q.UpdateVendorLicence(ctx, dbq.UpdateVendorLicenceParams{ID: licenceID, Version: int32(in.Version), Number: in.Number, //nolint:gosec // a version is small
				Standard: in.Standard, Covers: in.Covers, ValidFrom: dateOf(from), ValidUntil: dateOf(until), FileKey: optional(fk),
				FileType: optional(ft), FileName: optional(fn), ByName: a.Name})
			if err != nil {
				return err
			}
			if n == 0 {
				return errLicenceStale
			}
			action = audit.ActionLicenceChanged
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: audit.EntityVendor, EntityID: vendorID,
			Before: before, After: licenceAudit(vendor.Name, in)})
	})
	if err != nil {
		if key != "" {
			if derr := s.files.Delete(context.WithoutCancel(ctx), s.bucket, key); derr != nil && !errors.Is(derr, r2.ErrNotFound) {
				slog.WarnContext(ctx, "could not remove a licence file whose save failed", "error", derr)
			}
		}
		if uniqueViolation(err) {
			return Vendor{}, fieldsProblem(map[string]string{"number": "This licence number was just added to a vendor. Check it and try again."})
		}
		var p *httpapi.Problem
		if errors.As(err, &p) {
			return Vendor{}, err
		}
		return Vendor{}, fmt.Errorf("save licence: %w", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("BIS licence %s saved by %s", in.Number, a.Name), "vendor", vendorID)
	return s.Get(ctx, a, vendorID)
}

// RemoveLicence marks a licence removed at the version read. It stays in the record and the audit log.
func (s *Service) RemoveLicence(ctx context.Context, a Actor, vendorID, licenceID string, version int) (Vendor, error) {
	if !mayChangeLicences(a) {
		return Vendor{}, errLicenceForbidden
	}
	if !auth.IsUUID(vendorID) || !auth.IsUUID(licenceID) {
		return Vendor{}, errLicenceNotHere
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		vendor, err := q.GetVendor(ctx, vendorID)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		old, err := q.LockVendorLicence(ctx, dbq.LockVendorLicenceParams{ID: licenceID, VendorID: vendorID})
		if noRows(err) {
			return errLicenceNotHere
		}
		if err != nil {
			return err
		}
		n, err := q.RemoveVendorLicence(ctx, dbq.RemoveVendorLicenceParams{ID: licenceID, Version: int32(version), ByName: a.Name}) //nolint:gosec // a version is small
		if err != nil {
			return err
		}
		if n == 0 {
			return errLicenceStale
		}
		before := licenceAudit(vendor.Name, LicenceInput{Number: old.Number, Standard: old.Standard, Covers: old.Covers,
			ValidFrom: dayText(old.ValidFrom), ValidUntil: dayText(old.ValidUntil), FileName: old.FileName})
		before["file_key"] = old.FileKey
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionLicenceRemoved, Entity: audit.EntityVendor,
			EntityID: vendorID, Before: before,
			After: map[string]any{"vendor": vendor.Name, "number": old.Number, "removed": true}})
	})
	if err != nil {
		var p *httpapi.Problem
		if errors.As(err, &p) {
			return Vendor{}, err
		}
		return Vendor{}, fmt.Errorf("remove licence: %w", err)
	}
	return s.Get(ctx, a, vendorID)
}

// OpenLicenceFile reads a licence's file for whoever may see licences.
func (s *Service) OpenLicenceFile(ctx context.Context, a Actor, vendorID, licenceID string) (LicenceFile, error) {
	if !mayReadLicences(a) {
		return LicenceFile{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if !auth.IsUUID(vendorID) || !auth.IsUUID(licenceID) {
		return LicenceFile{}, errLicenceNotHere
	}
	if s.files == nil {
		return LicenceFile{}, errLicenceStorage
	}
	row, err := s.q.VendorLicenceFile(ctx, dbq.VendorLicenceFileParams{ID: licenceID, VendorID: vendorID})
	if noRows(err) || (err == nil && row.FileKey == "") {
		return LicenceFile{}, errLicenceNotHere
	}
	if err != nil {
		return LicenceFile{}, fmt.Errorf("read licence: %w", err)
	}
	data, err := s.files.Get(ctx, s.bucket, row.FileKey, expenses.MaxBillBytes)
	if errors.Is(err, r2.ErrNotFound) {
		return LicenceFile{}, errLicenceNotHere
	}
	if err != nil {
		return LicenceFile{}, fmt.Errorf("read licence file: %w", err)
	}
	ext := ".jpg"
	if row.FileType == "application/pdf" {
		ext = ".pdf"
	}
	return LicenceFile{Bytes: data, ContentType: row.FileType, FileName: "licence" + ext}, nil
}
