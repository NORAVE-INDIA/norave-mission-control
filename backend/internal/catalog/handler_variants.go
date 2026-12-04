package catalog

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/go-chi/chi/v5"
)

type generateBody struct {
	Sizes             []string          `json:"sizes"`
	Colours           []string          `json:"colours"`
	SKUs              map[string]string `json:"skus"`
	LowStockThreshold *int              `json:"low_stock_threshold"`
	PricePaise        int64             `json:"price_paise"`
	MRPPaise          int64             `json:"mrp_paise"`
}

func (h *handler) generateVariants(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req generateBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.GenerateVariants(ctx, actorOf(r), id, GenerateInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

type orderBody struct {
	IDs *[]string `json:"ids" validate:"required"`
}

func (h *handler) putVariantOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req orderBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.SetVariantOrder(ctx, actorOf(r), id, *req.IDs); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	p, err := h.s.GetProduct(ctx, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, p)
}

type variantBody struct {
	LowStockThreshold *int    `json:"low_stock_threshold"`
	Status            *string `json:"status"`
}

func (h *handler) patchVariant(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "variant")
	if !ok {
		return
	}
	var req variantBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	v, err := h.s.UpdateVariant(ctx, actorOf(r), id, UpdateVariantInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, v)
}

func (h *handler) listPrices(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "variant")
	if !ok {
		return
	}
	page, size, p := pageParams(r, smallSizes, 10)
	if p != nil {
		httpapi.Fail(w, r, p)
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.ListPrices(ctx, id, page, size)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

type priceBody struct {
	VariantIDs []string   `json:"variant_ids"`
	Kind       string     `json:"kind"`
	PricePaise int64      `json:"price_paise"`
	MRPPaise   int64      `json:"mrp_paise"`
	StartsAt   *time.Time `json:"starts_at"`
	EndsAt     *time.Time `json:"ends_at"`
	Note       string     `json:"note"`
}

func (h *handler) setPrices(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req priceBody
	if !decodeBody(w, r, &req) {
		return
	}
	in := SetPriceInput{
		VariantIDs: req.VariantIDs, Kind: req.Kind, PricePaise: req.PricePaise, MRPPaise: req.MRPPaise,
		StartsAt: req.StartsAt, EndsAt: req.EndsAt, Note: req.Note, RequestKey: strings.TrimSpace(r.Header.Get("Idempotency-Key")),
	}
	ctx, cancel := deadline(r)
	defer cancel()
	rows, err := h.s.SetPrices(ctx, actorOf(r), id, in)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, map[string]any{"created": rows})
}

func (h *handler) endSale(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "price")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.EndSale(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"ended": true})
}

func (h *handler) cancelPrice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "price")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.CancelPrice(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) listMovements(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "variant")
	if !ok {
		return
	}
	page, size, p := pageParams(r, smallSizes, 10)
	if p != nil {
		httpapi.Fail(w, r, p)
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.ListMovements(ctx, id, page, size)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

type adjustBody struct {
	Mode     string `json:"mode"`
	Quantity int    `json:"quantity"`
	Reason   string `json:"reason"`
	Note     string `json:"note"`
}

func (h *handler) adjustStock(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "variant")
	if !ok {
		return
	}
	var req adjustBody
	if !decodeBody(w, r, &req) {
		return
	}
	in := AdjustInput{Mode: req.Mode, Quantity: req.Quantity, Reason: req.Reason, Note: req.Note, RequestKey: strings.TrimSpace(r.Header.Get("Idempotency-Key"))}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.AdjustStock(ctx, actorOf(r), id, in)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}

type receiveBody struct {
	Items []ReceiveItem `json:"items" validate:"required,min=1,max=200,dive"`
}

// receiveStock saves Stock in by scanning: every counted size's pieces in one go (S17).
func (h *handler) receiveStock(w http.ResponseWriter, r *http.Request) {
	var req receiveBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.ReceiveStock(ctx, actorOf(r), req.Items, strings.TrimSpace(r.Header.Get("Idempotency-Key")))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, out)
}

type countBody struct {
	Items []CountItem `json:"items" validate:"required,min=1,max=300,dive"`
	// Apply false answers the comparison only; true sets each counted size to its count.
	Apply bool `json:"apply"`
}

// countStock compares a stock count with Mission Control's stock, or applies it (Phase 3).
func (h *handler) countStock(w http.ResponseWriter, r *http.Request) {
	var req countBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.CountStock(ctx, actorOf(r), req.Items, req.Apply, strings.TrimSpace(r.Header.Get("Idempotency-Key")))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, out)
}

type barcodeBody struct {
	Code    string `json:"code" validate:"max=40"`
	InHouse bool   `json:"inhouse"`
}

func (h *handler) giveBarcode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "variant")
	if !ok {
		return
	}
	var req barcodeBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.GiveBarcode(ctx, actorOf(r), id, BarcodeInput(req))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, b)
}

func (h *handler) giveInHouseToMissing(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	n, err := h.s.GiveInHouseToMissing(ctx, actorOf(r), id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]int{"given": n})
}

type sizeBarcodesBody struct {
	Sizes []SizeBarcode `json:"sizes" validate:"required,min=1,max=100,dive"`
}

// giveBarcodes saves Scan sizes in order: every scanned size of one product in one go.
func (h *handler) giveBarcodes(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req sizeBarcodesBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.GiveBarcodes(ctx, actorOf(r), id, req.Sizes)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"barcodes": out})
}

// printLabels answers the barcode stickers of the chosen sizes as a PDF (S17c).
func (h *handler) printLabels(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "product")
	if !ok {
		return
	}
	var req LabelRequest
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	out, err := h.s.PrintLabels(ctx, actorOf(r), id, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", out.FileName))
	w.Header().Set("Content-Length", strconv.Itoa(len(out.Bytes)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out.Bytes)
}

func (h *handler) lookupBarcode(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	b, err := h.s.LookupBarcode(ctx, chi.URLParam(r, "code"))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, b)
}
