package orders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The piece arrives (Phase 5b4, PHASE-5B-RETURNS-PLAN.md). The people who pack and send scan a returned piece's
// barcode (or pick its line on the order) and say it is fine, so it goes back in stock with a "return" movement, or
// not fine (worn, tags off, damaged, something else), so it stays out with a note and a photo. The first check tells
// the store the request is with us. A check is never changed after: a mistake is put right with Adjust stock.

// ReturnCheckWhys are why a returned piece is not fine, in plain words for the screen and the audit log.
var ReturnCheckWhys = map[string]string{
	"worn":     "Worn",
	"tags_off": "Tags taken off",
	"damaged":  "Damaged",
	"other":    "Something else",
}

// comingBack are the steps of a request whose pieces may be checked in: approved (the shopper may send it without a
// pickup), the pickup booked, on its way, or already with us.
var comingBack = map[string]bool{"approved": true, "pickup_booked": true, "on_its_way": true, "arrived": true}

// ReturnComingBack reports whether a request's pieces may be checked in now, for a connected app's preview.
func ReturnComingBack(state string) bool { return comingBack[state] }

// ReturnCheckInput is one check: the line, fine or not, how many, and for a piece that is not fine why and a note.
// Key is the screen's key for this one tap, so a second tap or a retry records nothing twice.
type ReturnCheckInput struct {
	Line     string `json:"line"`
	Outcome  string `json:"outcome"`
	Quantity int    `json:"quantity"`
	Why      string `json:"why"`
	Note     string `json:"note"`
	Key      string `json:"key"`
}

// ReturnChecked is what a check says: the request's step and how many of the line are still to check.
type ReturnChecked struct {
	State string `json:"state"`
	Left  int32  `json:"left"`
}

// ReturnCheck is one check on the order page.
type ReturnCheck struct {
	ID       string    `json:"id"`
	Quantity int32     `json:"quantity"`
	Fine     bool      `json:"fine"`
	Why      string    `json:"why"`
	Note     string    `json:"note"`
	Photo    bool      `json:"photo"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
}

// ReturnPieceMatch is a line a scanned barcode found: the order, the request, the piece and how many are left.
type ReturnPieceMatch struct {
	OrderID     string `json:"order_id"`
	OrderNumber string `json:"order_number"`
	Number      string `json:"number"`
	Line        string `json:"line"`
	Name        string `json:"name"`
	Size        string `json:"size"`
	Colour      string `json:"colour"`
	Left        int32  `json:"left"`
}

// piece is one piece of a request with its checks.
func piece(p dbq.OrderReturnPiecesRow, checks []dbq.OrderReturnChecksRow) ReturnPiece {
	out := ReturnPiece{Line: p.LineID, Name: v(p.ProductName), Size: v(p.Size), Colour: p.Colour, Quantity: v(p.Quantity),
		Reason: v(p.Reason), NewSize: v(p.NewSize), Left: v(p.Quantity), Checks: []ReturnCheck{}, Outcome: v(p.Outcome), RefundPaise: v(p.RefundPaise)}
	for _, c := range checks {
		if c.LineID == p.LineID {
			out.Checks = append(out.Checks, ReturnCheck{ID: c.ID, Quantity: c.Quantity, Fine: c.Fine, Why: c.Why, Note: c.Note,
				Photo: c.Photo, By: c.CheckedByName, At: c.CreatedAt})
			out.Left -= c.Quantity
		}
	}
	out.Left = max(out.Left, 0)
	return out
}

func (in ReturnCheckInput) clean() (ReturnCheckInput, error) {
	out := ReturnCheckInput{Line: strings.ToLower(strings.TrimSpace(in.Line)), Outcome: strings.TrimSpace(in.Outcome), Quantity: in.Quantity,
		Why: strings.TrimSpace(in.Why), Note: strings.TrimSpace(in.Note), Key: strings.ToLower(strings.TrimSpace(in.Key))}
	bad := map[string]string{}
	switch out.Outcome {
	case "fine":
		out.Why, out.Note = "", "" // a fine piece needs no reason
	case "not_fine":
		if _, ok := ReturnCheckWhys[out.Why]; !ok {
			bad["why"] = "Choose what is wrong with it."
		}
		switch n := utf8.RuneCountInString(out.Note); {
		case n > 300:
			bad["note"] = "Keep the note to 300 letters."
		case n < 3 && out.Why == "other":
			bad["note"] = "Say what is wrong, in a few words."
		}
	default:
		bad["outcome"] = "Choose fine or not fine."
	}
	if out.Quantity < 1 || out.Quantity > 10 {
		bad["quantity"] = "Choose how many pieces."
	}
	if !uuidRe.MatchString(out.Key) {
		bad["key"] = "Open the check again, then save."
	}
	if len(bad) > 0 {
		return out, fieldProblem(bad)
	}
	return out, nil
}

// FindReturnPieces finds the pieces of a scanned or typed barcode still to check on requests coming back, the
// oldest request first. Who may: orders.fulfil (the route checks it).
func (s *Service) FindReturnPieces(ctx context.Context, raw string) ([]ReturnPieceMatch, error) {
	code, err := catalog.NormalizeBarcode(raw)
	if err != nil {
		return nil, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "BAD_BARCODE", Message: catalog.BarcodeMessage(err),
			Fields: map[string]string{"code": catalog.BarcodeMessage(err)}}
	}
	owner, err := s.q.BarcodeOwner(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, problem(http.StatusNotFound, "NOT_FOUND", "No size has this barcode yet.")
	}
	if err != nil {
		return nil, fmt.Errorf("barcode owner: %w", err)
	}
	rows, err := s.q.ReturnPiecesToCheck(ctx, owner.VariantID)
	if err != nil {
		return nil, fmt.Errorf("return pieces to check: %w", err)
	}
	out := make([]ReturnPieceMatch, 0, len(rows))
	for _, r := range rows {
		out = append(out, ReturnPieceMatch{OrderID: r.OrderID, OrderNumber: v(r.OrderNumber), Number: v(r.Number), Line: r.LineID,
			Name: v(r.ProductName), Size: v(r.Size), Colour: r.Colour, Left: v(r.Quantity) - r.Checked})
	}
	return out, nil
}

// CheckReturnPiece checks in pieces of one line of a request coming back: fine ones go back in stock, others stay out
// with why, a note and an optional photo. The first check tells the store the request is with us. A second tap or a
// retry with the same key records nothing twice. Who may: orders.fulfil (owners, admins and operations).
func (s *Service) CheckReturnPiece(ctx context.Context, a Actor, id, number string, in ReturnCheckInput, photo []byte) (ReturnChecked, error) {
	number = strings.ToUpper(strings.TrimSpace(number))
	if !uuidRe.MatchString(id) || !returnNumberRe.MatchString(number) {
		return ReturnChecked{}, notFound()
	}
	id = strings.ToLower(id)
	in, err := in.clean()
	if err != nil {
		return ReturnChecked{}, err
	}
	if len(photo) > 0 && in.Outcome == "fine" {
		return ReturnChecked{}, photoField("A photo is kept only for a piece that is not fine.")
	}
	if !uuidRe.MatchString(in.Line) {
		return ReturnChecked{}, notFound()
	}
	line, err := s.q.ReturnLineForCheck(ctx, dbq.ReturnLineForCheckParams{OrderID: id, Number: number, LineID: in.Line})
	if errors.Is(err, pgx.ErrNoRows) {
		return ReturnChecked{}, notFound()
	}
	if err != nil {
		return ReturnChecked{}, fmt.Errorf("return line: %w", err)
	}
	if kept, err := s.q.ReturnCheckKept(ctx, dbq.ReturnCheckKeptParams{RequestKey: in.Key, LineID: in.Line}); err != nil {
		return ReturnChecked{}, fmt.Errorf("check kept: %w", err)
	} else if kept {
		return ReturnChecked{State: v(line.State), Left: max(v(line.Quantity)-line.Checked, 0)}, nil
	}
	state := v(line.State)
	if !comingBack[state] {
		return ReturnChecked{}, problem(http.StatusConflict, "NOT_COMING_BACK", "This request is not coming back to us, so its pieces are not checked in.")
	}
	if left := v(line.Quantity) - line.Checked; int32(in.Quantity) > left { //nolint:gosec // 1 to 10, checked above
		return ReturnChecked{}, alreadyChecked(left)
	}

	var key *string
	if len(photo) > 0 {
		if s.files == nil {
			return ReturnChecked{}, problem(http.StatusServiceUnavailable, "PHOTOS_NOT_SET_UP", "Photos cannot be kept yet, storage is not set up.")
		}
		clean, err := cleanPhoto(photo)
		if err != nil {
			return ReturnChecked{}, err
		}
		k := "orders/" + id + "/return-" + number + "-" + strconv.FormatInt(time.Now().UnixNano(), 10) + ".jpg"
		// The file first: a photo stored but not linked is removed below, a link to a missing file could not be.
		if err := s.files.Put(ctx, s.bucket, k, clean, "image/jpeg", photoCache); err != nil {
			return ReturnChecked{}, fmt.Errorf("store the photo: %w", err)
		}
		key = &k
	}
	drop := func() {
		if key != nil {
			s.dropPhoto(ctx, *key)
		}
	}
	if state != "arrived" {
		if err := s.tellStoreArrived(ctx, a, id, number, v(line.OrderNumber)); err != nil {
			drop()
			return ReturnChecked{}, err
		}
		state = "arrived"
	}

	var left int32
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.LockReturnLine(ctx, in.Line); err != nil {
			return err
		}
		checked, err := q.ReturnLineChecked(ctx, in.Line)
		if err != nil {
			return err
		}
		left = v(line.Quantity) - checked
		// The same tap a moment ago (two at once both passed the look before the lock): done, not "already checked".
		if kept, err := q.ReturnCheckKept(ctx, dbq.ReturnCheckKeptParams{RequestKey: in.Key, LineID: in.Line}); err != nil {
			return err
		} else if kept {
			return errKeptAlready
		}
		if int32(in.Quantity) > left { //nolint:gosec // 1 to 10
			return alreadyChecked(left)
		}
		var by, why *string
		if auth.IsUUID(a.ID) {
			by = &a.ID
		}
		if in.Why != "" {
			why = &in.Why
		}
		if _, err := q.InsertReturnCheck(ctx, dbq.InsertReturnCheckParams{OrderID: id, RequestID: line.RequestID, LineID: in.Line,
			VariantID: line.VariantID, Quantity: int32(in.Quantity), Fine: in.Outcome == "fine", Why: why, Note: in.Note, //nolint:gosec // 1 to 10
			PhotoKey: key, RequestKey: in.Key, CheckedBy: by, CheckedByName: nameOf(a)}); errors.Is(err, pgx.ErrNoRows) {
			// The key was used on another line: nothing is saved, so the tap must not hear it worked.
			return problem(http.StatusConflict, "KEY_USED", "Open the check again, then save.")
		} else if err != nil {
			return err
		}
		left -= int32(in.Quantity) //nolint:gosec // 1 to 10
		if in.Outcome == "fine" {
			if _, err := q.ReturnToStock(ctx, dbq.ReturnToStockParams{VariantID: line.VariantID, Quantity: int32(in.Quantity), OrderID: id, //nolint:gosec // 1 to 10
				Actor: nameOf(a), Note: "Returned, " + number, RequestKey: in.Key}); err != nil {
				return fmt.Errorf("return to stock: %w", err)
			}
		}
		after := map[string]any{"number": v(line.OrderNumber), "return": number, "piece": pieceName(line), "quantity": in.Quantity, "fine": in.Outcome == "fine"}
		if in.Outcome != "fine" {
			after["why"], after["note"], after["photo"] = ReturnCheckWhys[in.Why], in.Note, key != nil
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionReturnPieceChecked, Entity: "order", EntityID: id, After: after})
	})
	if errors.Is(err, errKeptAlready) {
		drop()
		return ReturnChecked{State: state, Left: max(left, 0)}, nil
	}
	if err != nil {
		drop()
		return ReturnChecked{}, err
	}
	words := "back in stock"
	if in.Outcome != "fine" {
		words = "kept out, " + strings.ToLower(ReturnCheckWhys[in.Why])
	}
	slog.InfoContext(ctx, fmt.Sprintf("Return %s on %s checked by %s, %d %s %s", number, v(line.OrderNumber), a.Name, in.Quantity, pieceName(line), words))
	return ReturnChecked{State: state, Left: left}, nil
}

// errKeptAlready ends a check whose tap was already kept: nothing is written twice.
var errKeptAlready = errors.New("check already kept")

func alreadyChecked(left int32) error {
	if left <= 0 {
		return problem(http.StatusConflict, "ALREADY_CHECKED", "Every piece of this line is checked already.")
	}
	return problem(http.StatusConflict, "ALREADY_CHECKED", fmt.Sprintf("Only %d of these pieces is left to check.", left))
}

func pieceName(l dbq.ReturnLineForCheckRow) string {
	return strings.TrimSpace(strings.Join([]string{v(l.ProductName), v(l.Size), l.Colour}, " "))
}

// tellStoreArrived asks the store to move the request to "with us". A request already there is fine.
func (s *Service) tellStoreArrived(ctx context.Context, a Actor, id, number, order string) error {
	if s.post == nil {
		return problem(http.StatusServiceUnavailable, "STORE_NOT_SET_UP", "Mission Control cannot reach the store yet, so the piece cannot be checked in here.")
	}
	body, err := json.Marshal(map[string]string{"actor": "mc:" + strings.ToLower(a.ID)})
	if err != nil {
		return err
	}
	code, _, err := s.post(ctx, "/internal/v1/orders/"+id+"/returns/"+number+"/arrived", body)
	if err != nil && code == 0 {
		slog.WarnContext(ctx, "The store did not hear a return reached us", "order", order, "return", number, "error", err)
		return problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store did not answer. Try again: nothing is counted twice.")
	}
	switch code {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return problem(http.StatusConflict, "RETURN_MOVED", "This request moved on a moment ago. Open the order again to see where it is.")
	case http.StatusUnauthorized, http.StatusBadRequest:
		// A setup fault, not a passing one: trying again will not help.
		slog.ErrorContext(ctx, "The store refused a returned piece", "order", order, "return", number, "status", code)
		return problem(http.StatusBadGateway, "STORE_REFUSED", "The store refused this. Check the store connection in Integrations, then try again.")
	default:
		slog.WarnContext(ctx, "The store could not take a returned piece", "order", order, "return", number, "status", code)
		return problem(http.StatusServiceUnavailable, "STORE_UNREACHABLE", "The store could not take this just now. Try again: nothing is counted twice.")
	}
}

// ReturnCheckPhoto answers the photo of a check of a piece that was not fine, as JPEG bytes.
func (s *Service) ReturnCheckPhoto(ctx context.Context, id, check string) ([]byte, error) {
	if s.files == nil || !uuidRe.MatchString(id) || !uuidRe.MatchString(check) {
		return nil, notFound()
	}
	key, err := s.q.ReturnCheckPhoto(ctx, dbq.ReturnCheckPhotoParams{OrderID: id, ID: check})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && key == nil) {
		return nil, problem(http.StatusNotFound, "NOT_FOUND", "This photo is not there.")
	}
	if err != nil {
		return nil, fmt.Errorf("return check photo: %w", err)
	}
	return s.files.Get(ctx, s.bucket, *key, maxPhotoStored)
}
