package expenses

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"log/slog"
	"net/http"

	"github.com/disintegration/imaging"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/billread"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// readSide is the longest side of the picture sent to be read: enough for a bill's print, small enough to send quickly.
const readSide = 1600

var (
	errReadOff = problem(http.StatusServiceUnavailable, "READ_OFF", "Reading bills needs the Groq key in Integrations. Type it in meanwhile.", nil)
	errReadPDF = problem(http.StatusUnprocessableEntity, "PDF_NOT_READ", "A PDF bill is kept but not read. Take a photo or screenshot of it to read it.", nil)
)

// BillReader reads a bill photo; billread.Reader in the app, a fake in tests.
type BillReader interface {
	Ready(ctx context.Context) bool
	Read(ctx context.Context, jpeg []byte, categories []string) (billread.Raw, error)
}

// WithReader lets Scan a bill (9e2) read bills.
func (s *Service) WithReader(r BillReader) *Service {
	s.reader = r
	return s
}

// scanReady says whether Scan a bill can work now: storage for the photo and a Groq key to read it.
func (s *Service) scanReady(ctx context.Context) bool {
	return s.files != nil && s.reader != nil && s.reader.Ready(ctx)
}

// ReadBill reads the person's own waiting bill (a photo) and answers what it shows, every field checked. Nothing is
// saved: the person checks the filled form and saves it themselves.
func (s *Service) ReadBill(ctx context.Context, a Actor, billID string) (billread.Reading, error) {
	if err := s.mayManage(a); err != nil {
		return billread.Reading{}, err
	}
	if s.reader == nil {
		return billread.Reading{}, errReadOff
	}
	if !auth.IsUUID(billID) {
		return billread.Reading{}, errBillNotHere
	}
	row, err := s.q.WaitingBillFile(ctx, dbq.WaitingBillFileParams{ID: billID, StaffID: a.ID})
	if noRows(err) {
		return billread.Reading{}, errBillNotHere
	}
	if err != nil {
		return billread.Reading{}, fmt.Errorf("find bill: %w", err)
	}
	if row.ContentType != jpegType {
		return billread.Reading{}, errReadPDF
	}
	data, err := s.files.Get(ctx, s.bucket, row.FileKey, MaxBillBytes)
	if errors.Is(err, r2.ErrNotFound) {
		return billread.Reading{}, errBillNotHere
	}
	if err != nil {
		return billread.Reading{}, fmt.Errorf("read bill file: %w", err)
	}
	// The same two-at-a-time limit as reading an upload, so many scans at once cannot exhaust the server's memory.
	select {
	case decodeSlots <- struct{}{}:
	case <-ctx.Done():
		return billread.Reading{}, ctx.Err()
	}
	small, err := shrinkForReading(data)
	<-decodeSlots
	if err != nil {
		return billread.Reading{}, err
	}
	cats, err := s.q.ExpenseCategories(ctx)
	if err != nil {
		return billread.Reading{}, err
	}
	names := make([]string, 0, len(cats))
	known := make([]billread.Category, 0, len(cats))
	for _, c := range cats {
		names = append(names, c.Name)
		known = append(known, billread.Category{ID: c.ID, Name: c.Name})
	}
	raw, err := s.reader.Read(ctx, small, names)
	switch {
	case ctx.Err() != nil:
		return billread.Reading{}, ctx.Err() // the tab was closed or the time ran out: nothing to report
	case errors.Is(err, billread.ErrNoKey):
		return billread.Reading{}, errReadOff
	case errors.Is(err, billread.ErrRefusedKey):
		slog.ErrorContext(ctx, "Groq refused the saved key while reading a bill", "bill", billID)
		return billread.Reading{}, problem(http.StatusBadGateway, "READ_FAILED", "Groq did not accept the saved key. The owner can check it in Integrations. Type the bill in meanwhile.", nil)
	case errors.Is(err, billread.ErrBusy):
		return billread.Reading{}, problem(http.StatusServiceUnavailable, "READ_BUSY", "Reading is busy right now. Try again in a minute, or type it in.", nil)
	case err != nil:
		slog.ErrorContext(ctx, "A bill could not be read", "bill", billID, "error", err)
		return billread.Reading{}, problem(http.StatusBadGateway, "READ_FAILED", "This bill could not be read. Type it in, or try a clearer photo.", nil)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Bill read for %s", a.Name), "bill", billID)
	return billread.Check(raw, s.now(), known), nil
}

// shrinkForReading makes the stored JPEG at most readSide on its longest side.
func shrinkForReading(data []byte) ([]byte, error) {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errBillType
	}
	if b := img.Bounds(); max(b.Dx(), b.Dy()) > readSide {
		img = imaging.Fit(img, readSide, readSide, imaging.Lanczos)
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 80}); err != nil {
		return nil, fmt.Errorf("encode bill for reading: %w", err)
	}
	return out.Bytes(), nil
}
