package catalog

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

type handler struct{ s *Service }

// dbTimeout bounds every catalog request, they only touch the database.
const dbTimeout = 10 * time.Second

// Routes registers every catalog route. The permission each route needs is on its line, so this is the one
// place to change who may do what.
func Routes(r chi.Router, s *Service) {
	h := &handler{s: s}
	view := r.With(auth.Require(auth.PermCatalogView))
	manage := r.With(auth.Require(auth.PermCatalogManage))
	content := r.With(auth.Require(auth.PermContentEdit))
	adjust := r.With(auth.Require(auth.PermStockAdjust))
	price := r.With(auth.Require(auth.PermPriceChange))

	view.Get("/sub-brands", h.listSubBrands)
	manage.Post("/sub-brands", h.createSubBrand)
	manage.Patch("/sub-brands/{id}", h.renameSubBrand)
	manage.Delete("/sub-brands/{id}", h.deleteSubBrand)

	// Redeem codes (Phase 7): every role sees them, owners and admins change them.
	view.Get("/discounts", h.listDiscountCodes)
	view.Get("/discounts/pickable", h.discountPickable)
	price.Get("/discounts/shoppers", h.discountShoppers)
	view.Get("/discounts/{id}", h.getDiscountCode)
	price.Post("/discounts", h.createDiscountCode)
	price.Put("/discounts/{id}", h.updateDiscountCode)
	price.Post("/discounts/{id}/active", h.setDiscountCodeActive)

	// Share links (Phase 17a): every role that sees the catalogue sees them; owners, admins and editors make them.
	view.Get("/share-links", h.listShareLinks)
	manage.Post("/share-links", h.createShareLink)
	manage.Put("/share-links/{id}", h.updateShareLink)
	manage.Post("/share-links/{id}/active", h.setShareLinkActive)
	// Who opened a link (17c): their emails, so only those who make links.
	manage.Get("/share-links/{id}/openings", h.shareLinkOpenings)

	view.Get("/size-charts", h.listSizeCharts)
	manage.Post("/size-charts", h.createSizeChart)
	view.Get("/size-charts/{id}/products", h.sizeChartUsers)
	manage.Put("/size-charts/{id}", h.updateSizeChart)
	manage.Delete("/size-charts/{id}", h.deleteSizeChart)

	view.Get("/products", h.listProducts)
	manage.Post("/products", h.createProduct)
	view.Get("/products/{id}", h.getProduct)
	manage.Patch("/products/{id}", h.patchProduct)
	manage.Put("/products/{id}/images", h.putImages)
	manage.Put("/products/{id}/lookbook", h.putLookbook)
	manage.Delete("/products/{id}", h.deleteProduct)
	manage.Post("/products/{id}/restore", h.restoreProduct)
	manage.Post("/products/{id}/duplicate", h.duplicateProduct)

	manage.Post("/products/{id}/variants/generate", h.generateVariants)
	manage.Put("/products/{id}/variants/order", h.putVariantOrder)
	manage.Patch("/variants/{id}", h.patchVariant)

	view.Get("/variants/{id}/prices", h.listPrices)
	price.Post("/products/{id}/prices", h.setPrices)
	price.Post("/prices/{id}/end", h.endSale)
	price.Delete("/prices/{id}", h.cancelPrice)

	view.Get("/variants/{id}/stock-movements", h.listMovements)
	adjust.Post("/variants/{id}/stock/adjust", h.adjustStock)
	adjust.Post("/stock/receive", h.receiveStock)
	adjust.Post("/stock/count", h.countStock)

	barcode := r.With(auth.Require(auth.PermBarcodesAssign))
	view.Get("/barcodes/{code}", h.lookupBarcode)
	barcode.Post("/variants/{id}/barcode", h.giveBarcode)
	barcode.Post("/products/{id}/barcodes/inhouse", h.giveInHouseToMissing)
	barcode.Post("/products/{id}/barcodes", h.giveBarcodes)
	barcode.Post("/products/{id}/labels", h.printLabels)

	view.Get("/collections", h.listCollections)
	manage.Post("/collections", h.createCollection)
	manage.Put("/collections/order", h.reorderCollections)
	view.Get("/collections/{id}", h.getCollection)
	manage.Patch("/collections/{id}", h.patchCollection)
	manage.Put("/collections/{id}/products", h.putCollectionProducts)
	view.Get("/products/{id}/categories", h.productCategories)
	manage.Put("/products/{id}/categories/{collectionId}", h.setProductCategory(true))
	manage.Delete("/products/{id}/categories/{collectionId}", h.setProductCategory(false))
	manage.Delete("/collections/{id}", h.deleteCollection)
	manage.Post("/collections/{id}/restore", h.restoreCollection)

	view.Get("/trending", h.getTrending)
	manage.Put("/trending/order", h.reorderTrending)
	manage.Put("/trending/rail", h.saveTrendingRail)
	manage.Put("/trending/style", h.setRailStyle)
	manage.Put("/clothing-rail/products", h.addToClothingRail)
	manage.Delete("/clothing-rail/products/{id}", h.removeFromClothingRail)
	manage.Put("/clothing-rail/order", h.reorderClothingRail)
	manage.Put("/clothing-rail/products/{id}/pictures", h.setRailPictures)
	manage.Post("/clothing-rail/products/{id}/model/upload", h.startRailModel)
	manage.Put("/clothing-rail/products/{id}/model", h.setRailModel)
	manage.Delete("/clothing-rail/products/{id}/model", h.removeRailModel)
	manage.Put("/clothing-rail/products/{id}/show", h.setRailShow)
	manage.Put("/trending/products", h.starProducts)
	manage.Put("/trending/products/{id}", h.starProduct)
	manage.Delete("/trending/products/{id}", h.unstarProduct)

	view.Get("/looks", h.listLooks)
	content.Post("/looks", h.createLook)
	content.Put("/looks/order", h.reorderLooks)
	view.Get("/looks/{id}", h.getLook)
	content.Patch("/looks/{id}", h.patchLook)
	content.Put("/looks/{id}/pins", h.putLookPins)
	content.Put("/looks/{id}/shots", h.putLookShots)
	content.Delete("/looks/{id}", h.deleteLook)
	view.Get("/products/{id}/looks", h.productLooks)

	publishRoutes(r, h)
}

func actorOf(r *http.Request) Actor {
	p, _ := auth.FromContext(r.Context())
	return Actor{ID: p.StaffID, Name: p.FullName, Role: p.Role}
}

func deadline(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), dbTimeout)
}

// pathID returns the id of the route, or answers 404 for a malformed one.
func pathID(w http.ResponseWriter, r *http.Request, what string) (string, bool) {
	id := chi.URLParam(r, "id")
	if !auth.IsUUID(id) {
		httpapi.Fail(w, r, notFound(what))
		return "", false
	}
	return id, true
}

// decodeBody reads a JSON body, answering 400 VALIDATION for field mistakes.
func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	return httpapi.DecodeStatus(w, r, dst, http.StatusBadRequest)
}

// decodeOptional is decodeBody for a body that may be left out (a restore with no new address).
func decodeOptional(w http.ResponseWriter, r *http.Request, dst any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpapi.MaxBodyBytes))
	if err != nil {
		httpapi.Error(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "The request is too large.", nil)
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return decodeBody(w, r, dst)
}

// pageParams reads page and size from the query string. sizes are the page sizes the endpoint offers.
func pageParams(r *http.Request, sizes map[int]bool, def int) (page, size int, p *httpapi.Problem) {
	page, size = 1, def
	v := r.URL.Query()
	if s := v.Get("page"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100000 {
			return 0, 0, fieldProblem("page", "Use a page number from 1.")
		}
		page = n
	}
	if s := v.Get("size"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || !sizes[n] {
			return 0, 0, fieldProblem("size", "Choose one of the offered page sizes.")
		}
		size = n
	}
	return page, size, nil
}

var (
	smallSizes = map[int]bool{10: true, 20: true, 50: true}
	listSizes  = map[int]bool{10: true, 20: true, 50: true, 100: true}
)

type nameBody struct {
	Name string `json:"name"`
}

func (h *handler) listSubBrands(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.ListSubBrands(ctx)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) createSubBrand(w http.ResponseWriter, r *http.Request) {
	var req nameBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	sb, err := h.s.CreateSubBrand(ctx, actorOf(r), req.Name)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, sb)
}

func (h *handler) renameSubBrand(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "sub brand")
	if !ok {
		return
	}
	var req nameBody
	if !decodeBody(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	sb, err := h.s.RenameSubBrand(ctx, actorOf(r), id, req.Name)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, sb)
}

func (h *handler) deleteSubBrand(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "sub brand")
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.DeleteSubBrand(ctx, actorOf(r), id); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// parseProductList reads and checks the products list query, or returns the problem to send.
func parseProductList(r *http.Request) (ProductListQuery, *httpapi.Problem) {
	v := r.URL.Query()
	q := ProductListQuery{Page: 1, Size: 20, Sort: SortUpdated, Q: strings.TrimSpace(v.Get("q"))}
	bad := map[string]string{}
	page, size, p := pageParams(r, listSizes, 20)
	if p != nil {
		for k, msg := range p.Fields {
			bad[k] = msg
		}
	}
	q.Page, q.Size = page, size
	if p != nil {
		q.Page, q.Size = 1, 20
	}
	if utf8.RuneCountInString(q.Q) > 100 {
		bad["q"] = "Search for 100 characters or fewer."
	}
	switch s := v.Get("status"); s {
	case "", "all":
	case publish.Draft, publish.Active, publish.Archived:
		q.Status = s
	default:
		bad["status"] = "Choose draft, active, archived or all."
	}
	switch s := v.Get("stock"); s {
	case "", "all":
	case "ok", "low", "none":
		q.Stock = s
	default:
		bad["stock"] = "Choose all, ok, low or none."
	}
	switch s := v.Get("for"); s {
	case "", "all":
	case MadeForMen, MadeForWomen, MadeForEveryone:
		q.For = s
	default:
		bad["for"] = "Choose men, women, everyone or all."
	}
	for name, dst := range map[string]*string{"sub_brand": &q.SubBrand, "collection": &q.Collection} {
		if s := v.Get(name); name == "collection" && s == "none" {
			q.NoCategory = true
		} else if s != "" {
			if !auth.IsUUID(s) {
				bad[name] = "Use an id from the list."
			}
			*dst = s
		}
	}
	switch s := v.Get("view"); s {
	case "", "live":
	case "trash":
		q.Trash = true
	default:
		bad["view"] = "Choose live or trash."
	}
	switch s := v.Get("sort"); s {
	case "":
	case SortUpdated, SortName, SortNameDesc, SortCreated, SortStock:
		q.Sort = s
	default:
		bad["sort"] = "Choose updated, name, name_desc, created or stock."
	}
	if len(bad) > 0 {
		return q, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the filters.", Fields: bad}
	}
	return q, nil
}
