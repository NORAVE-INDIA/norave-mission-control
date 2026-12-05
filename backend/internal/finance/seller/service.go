package seller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Service reads and saves the seller details. It keeps no state.
type Service struct {
	db        auth.DB
	q         *dbq.Queries
	mediaBase string
	now       func() time.Time
}

// NewService builds the service. mediaBase is the public address in front of media keys (may be empty).
func NewService(d auth.DB, mediaBase string, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), mediaBase: strings.TrimRight(mediaBase, "/"), now: now}
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// Get reads the page: the current details, the next invoice number and the history.
func (s *Service) Get(ctx context.Context) (Seller, error) {
	out := Seller{FY: gst.FinancialYear(s.now()), States: gst.States(), Versions: []Version{}, Defaults: Defaults}
	prefix := "NRV"
	row, err := s.q.CurrentSellerProfile(ctx)
	switch {
	case noRows(err):
	case err != nil:
		return Seller{}, fmt.Errorf("read seller details: %w", err)
	default:
		p := s.profileOf(row)
		out.Profile = &p
		prefix = p.SeriesPrefix
	}
	next, err := s.next(ctx, s.q, prefix, out.FY)
	if err != nil {
		return Seller{}, err
	}
	out.NextNumber = gst.InvoiceNumber(prefix, out.FY, next)
	vs, err := s.q.ListSellerVersions(ctx)
	if err != nil {
		return Seller{}, fmt.Errorf("list seller versions: %w", err)
	}
	for _, v := range vs {
		out.Versions = append(out.Versions, Version{
			Version: int(v.Version), TradeName: v.TradeName, GSTIN: v.Gstin, SeriesPrefix: v.SeriesPrefix,
			HasSignature: v.SignatureID != nil, CreatedByName: v.CreatedByName, CreatedAt: v.CreatedAt.UTC(),
		})
	}
	return out, nil
}

// next is the number the series would give its next invoice this year.
func (s *Service) next(ctx context.Context, q *dbq.Queries, prefix, fy string) (int, error) {
	n, err := q.InvoiceCounter(ctx, dbq.InvoiceCounterParams{Prefix: prefix, Fy: fy})
	if noRows(err) {
		return 1, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read invoice counter: %w", err)
	}
	return int(n), nil
}

func (s *Service) profileOf(r dbq.CurrentSellerProfileRow) Profile {
	p := Profile{
		ID: r.ID, Version: int(r.Version), LegalName: r.LegalName, TradeName: r.TradeName, GSTIN: r.Gstin,
		StateCode: deref(r.StateCode), StateName: gst.StateName(deref(r.StateCode)), PAN: deref(r.Pan),
		AddressLine1: r.AddressLine1, AddressLine2: r.AddressLine2, City: r.City, Pincode: r.Pincode, Email: r.Email, Phone: r.Phone,
		LogoAssetID: r.LogoAssetID, SignatoryName: r.SignatoryName, SignatoryTitle: r.SignatoryTitle, SeriesPrefix: r.SeriesPrefix,
		Terms: r.Terms, Footer: r.Footer, CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt.UTC(),
	}
	if key := media.PickOrigKey(r.LogoVariants, 640); key != "" && s.mediaBase != "" {
		u := media.PublicURL(s.mediaBase, key)
		p.LogoURL = &u
	}
	if r.SignatureID != nil && r.SignatureWidth != nil && r.SignatureHeight != nil {
		p.Signature = &SignatureInfo{ID: *r.SignatureID, Width: int(*r.SignatureWidth), Height: int(*r.SignatureHeight), Method: deref(r.SignatureMethod)}
	}
	return p
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Save checks the form and adds a new version. Nothing changes when the form matches the current version.
func (s *Service) Save(ctx context.Context, actor Actor, in Input) (Seller, error) {
	in, g, bad := in.Clean()
	if len(bad) > 0 {
		return Seller{}, problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", bad)
	}
	logo, sig := nonEmpty(in.LogoAssetID), nonEmpty(in.SignatureID)
	if (logo != nil && !auth.IsUUID(*logo)) || (sig != nil && !auth.IsUUID(*sig)) {
		return Seller{}, problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", map[string]string{"logo_asset_id": "Choose the logo again."})
	}
	var version int
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.LockSellerProfiles(ctx); err != nil {
			return err
		}
		before, err := q.CurrentSellerProfile(ctx)
		hasBefore := err == nil
		if err != nil && !noRows(err) {
			return err
		}
		if sig != nil {
			ok, err := q.SellerSignatureExists(ctx, *sig)
			if err != nil {
				return err
			}
			if !ok {
				return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", map[string]string{"signature_id": "Sign again, that signature was not found."})
			}
		}
		if hasBefore && same(before, in, logo, sig) {
			version = int(before.Version)
			return nil
		}
		var by *string
		if auth.IsUUID(actor.ID) {
			by = &actor.ID
		}
		row, err := q.InsertSellerProfile(ctx, dbq.InsertSellerProfileParams{
			LegalName: in.LegalName, TradeName: in.TradeName, Gstin: g.Number, AddressLine1: in.AddressLine1, AddressLine2: in.AddressLine2,
			City: in.City, Pincode: in.Pincode, Email: in.Email, Phone: in.Phone, LogoAssetID: logo, SignatureID: sig,
			SignatoryName: in.SignatoryName, SignatoryTitle: in.SignatoryTitle, SeriesPrefix: in.SeriesPrefix, Terms: in.Terms, Footer: in.Footer,
			CreatedBy: by, CreatedByName: actor.Name,
		})
		if err != nil {
			return err
		}
		version = int(row.Version)
		if logo != nil {
			if err := media.Use(ctx, q, media.Usage{
				AssetID: *logo, Entity: "seller_profile", EntityID: row.ID, Field: "logo",
				Label: fmt.Sprintf("Invoices: seller logo, version %d", row.Version),
			}); err != nil {
				if errors.Is(err, media.ErrNotUsable) {
					return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", map[string]string{"logo_asset_id": "That logo is no longer in the media library. Choose another."})
				}
				return err
			}
		}
		after := map[string]any{"name": in.TradeName, "version": row.Version, "gstin": g.Number, "series_prefix": in.SeriesPrefix, "signature": sig != nil, "logo": logo != nil}
		var prev map[string]any
		if hasBefore {
			prev = map[string]any{"name": before.TradeName, "version": before.Version, "gstin": before.Gstin, "series_prefix": before.SeriesPrefix, "signature": before.SignatureID != nil, "logo": before.LogoAssetID != nil}
		}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionSellerSaved, Entity: audit.EntitySeller, EntityID: row.ID, Before: prev, After: after,
		})
	})
	if err != nil {
		return Seller{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Seller details saved by %s, version %d", actor.Name, version))
	return s.Get(ctx)
}

func nonEmpty(p *string) *string {
	if p == nil || strings.TrimSpace(*p) == "" {
		return nil
	}
	v := strings.TrimSpace(*p)
	return &v
}

func eq(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// same reports whether the cleaned form matches the current version, so saving again adds nothing.
func same(b dbq.CurrentSellerProfileRow, in Input, logo, sig *string) bool {
	return b.LegalName == in.LegalName && b.TradeName == in.TradeName && b.Gstin == in.GSTIN && b.AddressLine1 == in.AddressLine1 &&
		b.AddressLine2 == in.AddressLine2 && b.City == in.City && b.Pincode == in.Pincode && b.Email == in.Email && b.Phone == in.Phone &&
		eq(b.LogoAssetID, logo) && eq(b.SignatureID, sig) && b.SignatoryName == in.SignatoryName && b.SignatoryTitle == in.SignatoryTitle &&
		b.SeriesPrefix == in.SeriesPrefix && b.Terms == in.Terms && b.Footer == in.Footer
}

// AddSignature cleans a signature picture and keeps it. It is used once a version names it.
func (s *Service) AddSignature(ctx context.Context, actor Actor, method string, data []byte) (SignatureInfo, error) {
	if method != "drawn" && method != "typed" && method != "uploaded" {
		return SignatureInfo{}, problem(http.StatusBadRequest, "VALIDATION", "Please check the highlighted fields.", map[string]string{"method": "Draw, type or upload the signature."})
	}
	png, w, h, sum, err := CleanSignature(data)
	if err != nil {
		msg := strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		return SignatureInfo{}, problem(http.StatusUnprocessableEntity, "SIGNATURE_REFUSED", msg, map[string]string{"file": msg})
	}
	var by *string
	if auth.IsUUID(actor.ID) {
		by = &actor.ID
	}
	var info SignatureInfo
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		row, err := q.InsertSellerSignature(ctx, dbq.InsertSellerSignatureParams{
			Png: png, Sha256: sum, Width: int32(w), Height: int32(h), Method: method, CreatedBy: by, CreatedByName: actor.Name, //nolint:gosec // at most 1200 by 600
		})
		if err != nil {
			return err
		}
		info = SignatureInfo{ID: row.ID, Width: int(row.Width), Height: int(row.Height), Method: row.Method}
		return audit.Record(ctx, q, audit.Entry{
			ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionSignatureAdded, Entity: audit.EntitySeller, EntityID: row.ID,
			After: map[string]any{"name": "Invoice signature", "method": method},
		})
	})
	if err != nil {
		return SignatureInfo{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Invoice signature added by %s, %s", actor.Name, method))
	return info, nil
}

// SignaturePNG returns a signature picture by id.
func (s *Service) SignaturePNG(ctx context.Context, id string) ([]byte, string, error) {
	if !auth.IsUUID(id) {
		return nil, "", problem(http.StatusNotFound, "NOT_FOUND", "That signature was not found.", nil)
	}
	row, err := s.q.GetSellerSignature(ctx, id)
	if noRows(err) {
		return nil, "", problem(http.StatusNotFound, "NOT_FOUND", "That signature was not found.", nil)
	}
	if err != nil {
		return nil, "", err
	}
	return row.Png, row.Sha256, nil
}
