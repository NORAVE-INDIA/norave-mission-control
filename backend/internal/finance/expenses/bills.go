package expenses

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// Bills (Phase 9, step 9c). The browser sends a bill straight to a holding place in the private bucket under the
// person's own key; ConfirmBill reads it, decides its type from its bytes, re-encodes a photo as JPEG (so no location
// or camera data survives), keeps a PDF as it is, and stores it at bills/<id>. It then waits, with no expense, until an
// expense is saved with it (attachBills, inside that save). Bills are tax records: taken off an expense they keep
// their row and file. Files go back to the browser only through Mission Control.

// Files is the private storage bills live in (the media service's private bucket).
type Files interface {
	PresignPut(ctx context.Context, bucket, key, contentType string, size int64, ttl time.Duration, now time.Time) (r2.Upload, error)
	Get(ctx context.Context, bucket, key string, max int64) ([]byte, error)
	Put(ctx context.Context, bucket, key string, body []byte, contentType, cacheControl string) error
	Delete(ctx context.Context, bucket, key string) error
}

const (
	// MaxBillBytes is the largest bill a browser may send (a phone photo or a PDF).
	MaxBillBytes = 10 << 20
	// MaxBills is the most bills one expense keeps.
	MaxBills = 10
	// billSide is the longest side a stored photo keeps: still sharp enough to read every line of a bill.
	billSide = 3000
	// billUploadTTL is how long the upload link works.
	billUploadTTL = 15 * time.Minute
	// billWait is how long a bill waits for its expense before the cleanup job removes it.
	billWait = 24 * time.Hour
	// billMaxPixels is the largest photo read (about 80 MB of memory while it is read).
	billMaxPixels = 20_000_000
	pdfType       = "application/pdf"
	jpegType      = "image/jpeg"
)

var (
	errNoStorage    = problem(http.StatusServiceUnavailable, "STORAGE_OFF", "Bills cannot be kept until file storage is set up.", nil)
	errBillTooLarge = problem(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "This file is too large for a bill. Send a smaller photo or the PDF.", nil)
	errBillType     = problem(http.StatusUnsupportedMediaType, "UNSUPPORTED_TYPE", "Send the bill as a photo (JPEG, PNG or WebP) or a PDF.", nil)
	errBillHEIC     = problem(http.StatusUnsupportedMediaType, "UNSUPPORTED_TYPE", "iPhone HEIC photos cannot be read here. Please send it as a JPEG or PDF.", nil)
	errBillMissing  = problem(http.StatusNotFound, "UPLOAD_NOT_FOUND", "The bill did not finish uploading. Please add it again.", nil)
	errBillNotHere  = problem(http.StatusNotFound, "NOT_FOUND", "That bill is not here.", nil)
	billToken       = regexp.MustCompile(`^[0-9a-f]{32}$`)
	decodeSlots     = make(chan struct{}, 2)
)

// WithFiles keeps bills in bucket.
func (s *Service) WithFiles(f Files, bucket string) *Service {
	s.files, s.bucket = f, bucket
	return s
}

// BillUploadInput is what the browser says about a bill before it sends it.
type BillUploadInput struct {
	ContentType string `json:"content_type" validate:"max=100"`
	SizeBytes   int64  `json:"size_bytes"`
}

// BillTicket is the signed link the browser sends the bill to, and the headers it must send.
type BillTicket struct {
	ID        string            `json:"id"`
	UploadURL string            `json:"upload_url"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// Bill is a bill on an expense, as the screens show it.
type Bill struct {
	ID          string     `json:"id"`
	FileName    string     `json:"file_name"`
	Kind        string     `json:"kind"` // pdf or photo
	AddedByName string     `json:"added_by_name"`
	AddedAt     *time.Time `json:"added_at"`
}

// SameFile is another expense that already has this very file.
type SameFile struct {
	ExpenseID  string `json:"expense_id"`
	VendorName string `json:"vendor_name"`
}

// WaitingBill is a checked bill waiting for its expense to be saved, and the expense it is already on, if any.
type WaitingBill struct {
	Bill
	SameAs *SameFile `json:"same_as,omitempty"`
}

// BillFile is a stored bill ready to send to the browser.
type BillFile struct {
	Bytes       []byte
	ContentType string
	FileName    string // bill.pdf or bill.jpg: the person's own file name never reaches a header
}

func billQuarantineKey(staffID, token string) string {
	return "quarantine/bills/" + staffID + "/" + token
}

func kindOf(contentType string) string {
	if contentType == pdfType {
		return "pdf"
	}
	return "photo"
}

// declaredKind checks the type the browser announces: a photo or a PDF. HEIC gets its own answer.
func declaredKind(contentType string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if t == pdfType {
		return t, nil
	}
	switch _, ref := process.KindOfType(t); ref {
	case nil:
		return t, nil
	case process.ErrHEIC:
		return "", errBillHEIC
	}
	return "", errBillType
}

// cleanFileName keeps the person's file name only to tell bills apart: its last part, printable, at most 120 letters.
func cleanFileName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	if name == "" || name == "." || name == "/" {
		return "Bill"
	}
	return name
}

func (s *Service) mayManage(a Actor) error {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesManage) {
		return problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if s.files == nil {
		return errNoStorage
	}
	// A bill belongs to the person who uploaded it until it is attached, so only a signed in person may upload.
	if !auth.IsUUID(a.ID) {
		return problem(http.StatusForbidden, "FORBIDDEN", "Only a signed in team member adds bills.", nil)
	}
	return nil
}

// CreateBillUpload signs the link the browser sends one bill to.
func (s *Service) CreateBillUpload(ctx context.Context, a Actor, in BillUploadInput) (BillTicket, error) {
	if err := s.mayManage(a); err != nil {
		return BillTicket{}, err
	}
	kind, err := declaredKind(in.ContentType)
	if err != nil {
		return BillTicket{}, err
	}
	if in.SizeBytes < 1 {
		return BillTicket{}, fieldsProblem(map[string]string{"size_bytes": "The file is empty."})
	}
	if in.SizeBytes > MaxBillBytes {
		return BillTicket{}, errBillTooLarge
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return BillTicket{}, fmt.Errorf("bill token: %w", err)
	}
	token := hex.EncodeToString(b)
	up, err := s.files.PresignPut(ctx, s.bucket, billQuarantineKey(a.ID, token), kind, in.SizeBytes, billUploadTTL, s.now())
	if err != nil {
		return BillTicket{}, fmt.Errorf("sign bill upload: %w", err)
	}
	return BillTicket{ID: token, UploadURL: up.URL, Headers: up.Headers, ExpiresAt: up.Expires.UTC().Truncate(time.Second)}, nil
}

// readyBill turns what was uploaded into what is stored: a PDF as it is, a photo upright, at most billSide on its
// longest side and re-encoded as JPEG from its pixels, so nothing but the picture survives.
func readyBill(data []byte) ([]byte, string, error) {
	t := mimetype.Detect(data).String()
	if t == pdfType {
		return data, pdfType, nil
	}
	if _, ref := process.KindOfType(t); ref == process.ErrHEIC {
		return nil, "", errBillHEIC
	}
	info, ref := process.Inspect(data)
	if ref != nil {
		return nil, "", errBillType
	}
	// Pixels are what a decode costs, not bytes: a small file can open into a huge picture.
	if info.Width*info.Height > billMaxPixels {
		return nil, "", errBillTooLarge
	}
	img, err := process.Decode(data)
	if err != nil {
		return nil, "", errBillType
	}
	if b := img.Bounds(); max(b.Dx(), b.Dy()) > billSide {
		img = imaging.Fit(img, billSide, billSide, imaging.Lanczos)
	}
	// A see-through PNG goes on white, as the bill was on paper (JPEG has no see-through, so it would turn black).
	if process.HasAlpha(img) {
		b := img.Bounds()
		img = imaging.Overlay(imaging.New(b.Dx(), b.Dy(), color.White), img, image.Pt(0, 0), 1)
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, "", fmt.Errorf("encode bill: %w", err)
	}
	return out.Bytes(), jpegType, nil
}

// ConfirmBill checks an uploaded bill and keeps it, waiting for its expense. It says when the same file is already on
// another expense (not refused: one bill may cover two expenses, but it is usually a mistake).
func (s *Service) ConfirmBill(ctx context.Context, a Actor, token, fileName string) (WaitingBill, error) {
	if err := s.mayManage(a); err != nil {
		return WaitingBill{}, err
	}
	if !billToken.MatchString(token) {
		return WaitingBill{}, errBillMissing
	}
	quarantine := billQuarantineKey(a.ID, token)
	// The upload is never needed again, whatever happens next.
	defer func() {
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := s.files.Delete(dctx, s.bucket, quarantine); err != nil && !errors.Is(err, r2.ErrNotFound) {
			slog.WarnContext(dctx, "could not remove an uploaded bill", "error", err)
		}
	}()
	data, err := s.files.Get(ctx, s.bucket, quarantine, MaxBillBytes)
	switch {
	case errors.Is(err, r2.ErrNotFound):
		return WaitingBill{}, errBillMissing
	case errors.Is(err, r2.ErrTooLarge):
		return WaitingBill{}, errBillTooLarge
	case err != nil:
		return WaitingBill{}, fmt.Errorf("read uploaded bill: %w", err)
	}
	// Two photos are read at a time at most, so many at once cannot exhaust the server's memory.
	select {
	case decodeSlots <- struct{}{}:
	case <-ctx.Done():
		return WaitingBill{}, ctx.Err()
	}
	out, contentType, err := readyBill(data)
	<-decodeSlots
	if err != nil {
		return WaitingBill{}, err
	}
	sum := sha256.Sum256(out)
	sha := hex.EncodeToString(sum[:])
	id, err := s.q.NewBillID(ctx)
	if err != nil {
		return WaitingBill{}, fmt.Errorf("bill id: %w", err)
	}
	key := "bills/" + id + map[string]string{pdfType: ".pdf", jpegType: ".jpg"}[contentType]
	name := cleanFileName(fileName)
	uploader := a.ID
	// The row first: a file is never stored without a row to find it by, and one upload makes one bill even when it
	// is confirmed twice at once (the token is unique).
	if _, err := s.q.InsertBill(ctx, dbq.InsertBillParams{ID: id, UploadToken: token, FileKey: key, ContentType: contentType,
		SizeBytes: int32(len(out)), Sha256: sha, FileName: name, UploadedBy: &uploader, ByName: a.Name}); noRows(err) { //nolint:gosec // at most MaxBillBytes
		return WaitingBill{}, errBillMissing
	} else if err != nil {
		return WaitingBill{}, fmt.Errorf("record bill: %w", err)
	}
	if err := s.files.Put(ctx, s.bucket, key, out, contentType, "private, no-store"); err != nil {
		if derr := s.q.DropWaitingBill(context.WithoutCancel(ctx), id); derr != nil {
			slog.WarnContext(ctx, "could not forget a bill that was not stored", "error", derr, "bill", id)
		}
		return WaitingBill{}, fmt.Errorf("store bill: %w", err)
	}
	now := s.now()
	w := WaitingBill{Bill: Bill{ID: id, FileName: name, Kind: kindOf(contentType), AddedByName: a.Name, AddedAt: &now}}
	// Only a hint: if it cannot be looked up, the bill is kept all the same.
	if same, err := s.q.SameFileExpense(ctx, sha); err == nil {
		w.SameAs = &SameFile{ExpenseID: same.ID, VendorName: same.VendorName}
	} else if !noRows(err) {
		slog.WarnContext(ctx, "could not look for the same bill on another expense", "error", err, "bill", id)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Bill added by %s, waiting for its expense", a.Name), "bill", id)
	return w, nil
}

// cleanBillIDs keeps each id once and refuses anything that is not one.
func cleanBillIDs(ids []string) ([]string, bool) {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !auth.IsUUID(id) {
			return nil, false
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, true
}

// attachBills takes bills off and puts waiting ones on, inside the expense's save. Only the uploader's own waiting
// bills attach; an expense keeps at most MaxBills.
func attachBills(ctx context.Context, q *dbq.Queries, a Actor, expenseID string, add, remove []string) error {
	add, okAdd := cleanBillIDs(add)
	remove, okRemove := cleanBillIDs(remove)
	if !okAdd || !okRemove {
		return fieldsProblem(map[string]string{"bills": "A bill was not found. Add it again."})
	}
	for _, id := range remove {
		if _, err := q.DetachBill(ctx, dbq.DetachBillParams{ByName: a.Name, ID: id, ExpenseID: expenseID}); noRows(err) {
			return fieldsProblem(map[string]string{"bills": "That bill is no longer on this expense. Close it and open it again."})
		} else if err != nil {
			return fmt.Errorf("take a bill off: %w", err)
		}
	}
	for _, id := range add {
		if !auth.IsUUID(a.ID) {
			return fieldsProblem(map[string]string{"bills": "Only a signed in team member adds bills."})
		}
		if _, err := q.AttachBill(ctx, dbq.AttachBillParams{ExpenseID: expenseID, ID: id, UploadedBy: a.ID}); noRows(err) {
			return fieldsProblem(map[string]string{"bills": "A bill was not found. Add it again."})
		} else if err != nil {
			return fmt.Errorf("attach a bill: %w", err)
		}
	}
	if len(add) == 0 {
		return nil
	}
	on, err := q.ExpenseBills(ctx, expenseID)
	if err != nil {
		return fmt.Errorf("count bills: %w", err)
	}
	if len(on) > MaxBills {
		return fieldsProblem(map[string]string{"bills": fmt.Sprintf("An expense keeps at most %d bills.", MaxBills)})
	}
	return nil
}

func billsOf(ctx context.Context, q *dbq.Queries, expenseID string) ([]Bill, error) {
	rows, err := q.ExpenseBills(ctx, expenseID)
	if err != nil {
		return nil, fmt.Errorf("read bills: %w", err)
	}
	out := make([]Bill, 0, len(rows))
	for _, r := range rows {
		out = append(out, Bill{ID: r.ID, FileName: r.FileName, Kind: kindOf(r.ContentType), AddedByName: r.UploadedByName, AddedAt: r.AttachedAt})
	}
	return out, nil
}

// OpenBill reads one of an expense's bills for whoever may see expenses (a bill taken off stays readable).
func (s *Service) OpenBill(ctx context.Context, a Actor, expenseID, billID string) (BillFile, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesView) {
		return BillFile{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if !auth.IsUUID(expenseID) || !auth.IsUUID(billID) {
		return BillFile{}, errBillNotHere
	}
	if s.files == nil {
		return BillFile{}, errNoStorage
	}
	row, err := s.q.ExpenseBillFile(ctx, dbq.ExpenseBillFileParams{ID: billID, ExpenseID: expenseID})
	if noRows(err) {
		return BillFile{}, errBillNotHere
	}
	if err != nil {
		return BillFile{}, fmt.Errorf("read bill: %w", err)
	}
	data, err := s.files.Get(ctx, s.bucket, row.FileKey, MaxBillBytes)
	if errors.Is(err, r2.ErrNotFound) {
		return BillFile{}, errBillNotHere
	}
	if err != nil {
		return BillFile{}, fmt.Errorf("read bill file: %w", err)
	}
	return BillFile{Bytes: data, ContentType: row.ContentType, FileName: "bill" + path.Ext(row.FileKey)}, nil
}

// CleanupBills removes, after a day, bills uploaded but never attached (the file first, then the row, so a file is
// never left without a row to find it by) and uploads never confirmed (listed from the holding place when the storage
// can list). It answers how many went and how many must wait for the next run.
func CleanupBills(ctx context.Context, q *dbq.Queries, f Files, bucket string, now time.Time) (removed, failed int, err error) {
	rows, err := q.WaitingBills(ctx, now.Add(-billWait))
	if err != nil {
		return 0, 0, fmt.Errorf("waiting bills: %w", err)
	}
	for _, r := range rows {
		if err := f.Delete(ctx, bucket, r.FileKey); err != nil && !errors.Is(err, r2.ErrNotFound) {
			slog.WarnContext(ctx, "could not remove a bill never attached", "error", err, "bill", r.ID)
			failed++
			continue
		}
		if err := q.DropWaitingBill(ctx, r.ID); err != nil {
			slog.WarnContext(ctx, "could not forget a bill never attached", "error", err, "bill", r.ID)
			failed++
			continue
		}
		removed++
	}
	// Uploads never confirmed (a tab closed first) have no row: they are found by listing the holding place.
	if l, ok := f.(interface {
		ListOlder(ctx context.Context, bucket, prefix string, before time.Time, max int) ([]string, error)
	}); ok {
		keys, err := l.ListOlder(ctx, bucket, "quarantine/bills/", now.Add(-billWait), 500)
		if err != nil {
			return removed, failed, fmt.Errorf("list unconfirmed bills: %w", err)
		}
		for _, k := range keys {
			if err := f.Delete(ctx, bucket, k); err != nil && !errors.Is(err, r2.ErrNotFound) {
				failed++
				continue
			}
			removed++
		}
	}
	return removed, failed, nil
}

// Licence files on a vendor (12d) are kept the way bills are. These share the checks, the size limit and the holding
// place (so the bills cleanup also clears a licence upload that was never saved); the caller words its own errors.
var (
	ErrFileTooLarge = errBillTooLarge
	ErrFileType     = errBillType
	ErrFileHEIC     = errBillHEIC
)

// QuarantineKey is where a person's upload waits in the private bucket.
func QuarantineKey(staffID, token string) string { return billQuarantineKey(staffID, token) }

// DeclaredKind checks the type a browser announces: a photo or a PDF.
func DeclaredKind(contentType string) (string, error) { return declaredKind(contentType) }

// CleanFileName keeps a person's file name only to tell files apart.
func CleanFileName(name string) string { return cleanFileName(name) }

// ReadyFile turns an upload into what is stored, as for a bill, two photos at a time at most.
func ReadyFile(ctx context.Context, data []byte) ([]byte, string, error) {
	select {
	case decodeSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	defer func() { <-decodeSlots }()
	return readyBill(data)
}
