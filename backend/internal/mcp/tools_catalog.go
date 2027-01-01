package mcp

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// Products and sizes (Phase 18, F2a): reads, and drafts shoppers never see until the product is published.

// idArg reads an id input; a malformed id gets plain words instead of a route's 404.
func idArg(args map[string]any, key, what string) (string, error) {
	id := argString(args, key)
	if !uuidShape.MatchString(id) {
		return "", plainError(key + " must be the " + what + "'s id, as the list or get tool returns it.")
	}
	return id, nil
}

// intArg reads a whole number input (JSON numbers arrive as float64).
func intArg(args map[string]any, key string) (int, bool) {
	f, ok := args[key].(float64)
	if !ok || f != math.Trunc(f) {
		return 0, false
	}
	return int(f), true
}

// paiseArg reads money typed in rupees (1499 or 1499.50) as paise, the API's unit.
func paiseArg(args map[string]any, key string) (int64, bool) {
	f, ok := args[key].(float64)
	if !ok || f < 0 {
		return 0, false
	}
	return int64(math.Round(f * 100)), true
}

func rupees(p int64) string { return catalog.FormatRupees(p) }

// productHead is what a preview needs about a product: its name, lock version and sizes.
type productHead struct {
	Name     string `json:"name"`
	Version  int    `json:"version"`
	Variants []struct {
		ID     string `json:"id"`
		SKU    string `json:"sku"`
		Size   string `json:"size"`
		Colour string `json:"colour"`
		Status string `json:"status"` // active or archived
		// Stock and barcode, for the stock tools' previews (F3b).
		StockOnHand int `json:"stock_on_hand"`
		Reserved    int `json:"reserved"`
		Barcode     *struct {
			Code string `json:"code"`
		} `json:"barcode"`
	} `json:"variants"`
}

func readProduct(ctx context.Context, s *Server, id string) (productHead, json.RawMessage, error) {
	var p productHead
	raw, err := s.get(ctx, "/products/"+id, nil)
	if err != nil {
		return p, nil, err
	}
	return p, raw, json.Unmarshal(raw, &p)
}

// andList writes "M, L and XL".
func andList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// sizeWords names a product's sizes for a preview: "M, L and XL".
func (p productHead) sizeWords(ids []string) string {
	var names []string
	for _, id := range ids {
		for _, v := range p.Variants {
			if v.ID != id {
				continue
			}
			n := strings.TrimSpace(v.Size + " " + v.Colour)
			if n == "" {
				n = v.SKU
			}
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return "no size of it"
	}
	return andList(names)
}

var productIDInput = text("The product's id, from list_products.", 36)

var listProductsCard = Card{
	Name: "list_products", Title: "List products", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Lists NORAVÉ products with their status, stock and sizes, newest change first, searchable by name or SKU.",
	When:    "Use it to find a product's id; get_product reads one product in full.",
	Returns: "a page of products (20 by default, 100 at most) and the total.",
	Screen:  "Products.",
	Input: object(nil, map[string]any{
		"q":          text("Words or an SKU to search for.", 100),
		"status":     map[string]any{"type": "string", "enum": []string{"all", "draft", "active", "archived"}, "description": "Only products in this state; all by default."},
		"stock":      map[string]any{"type": "string", "enum": []string{"all", "ok", "low", "none"}, "description": "Only products with this much stock."},
		"for":        map[string]any{"type": "string", "enum": []string{"all", "men", "women", "everyone"}, "description": "Only products on this side of the store, everyone's pieces included; everyone lists only the ones on both sides."},
		"sub_brand":  text("Only this sub-brand's products: its id from get_sub_brands.", 36),
		"collection": text("Only products in this category: its id from list_collections, or none for products in no category.", 36),
		"trash":      map[string]any{"type": "boolean", "description": "true lists deleted products, which restore_deleted brings back."},
		"page":       map[string]any{"type": "integer", "minimum": 1, "description": "Page number, from 1."},
		"size":       map[string]any{"type": "integer", "enum": []int{10, 20, 50, 100}, "description": "Products per page."},
	}),
	Covers: []string{"GET /products"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		q := url.Values{}
		for _, k := range []string{"q", "status", "stock", "for", "sub_brand", "collection"} {
			if v := argString(args, k); v != "" {
				q.Set(k, v)
			}
		}
		if t, _ := args["trash"].(bool); t {
			q.Set("view", "trash")
		}
		for _, k := range []string{"page", "size"} {
			if n, ok := intArg(args, k); ok {
				q.Set(k, strconv.Itoa(n))
			}
		}
		return s.get(ctx, "/products", q)
	},
}

var getProductCard = Card{
	Name: "get_product", Title: "Read a product", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads one product in full: every field of the product editor, its sizes with SKU and stock, and its version for saving.",
	When:    "Read it before update_product or any change, and send back its version. include adds prices per size, versions, changes (draft against live) or looks.",
	Returns: "the product, and each extra asked for under its own name. Money is in paise (149900 is ₹1,499).",
	Screen:  "Products, open the product.",
	Input: object([]string{"id"}, map[string]any{
		"id":      productIDInput,
		"include": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": []string{"prices", "versions", "changes", "looks"}}, "description": "Extras to add: prices, versions, changes, looks."},
	}),
	Covers: []string{"GET /products/{id}", "GET /variants/{id}/prices", "GET /products/{id}/versions", "GET /products/{id}/diff", "GET /products/{id}/looks"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "product")
		if err != nil {
			return nil, err
		}
		head, raw, err := readProduct(ctx, s, id)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"product": raw}
		include, _ := args["include"].([]any)
		for _, x := range include {
			var extra json.RawMessage
			switch x {
			case "prices":
				prices := map[string]json.RawMessage{}
				for _, v := range head.Variants {
					p, err := s.get(ctx, "/variants/"+v.ID+"/prices", nil)
					if err != nil {
						return nil, err
					}
					prices[v.ID] = p
				}
				out["prices"] = prices
				continue
			case "versions":
				extra, err = s.get(ctx, "/products/"+id+"/versions", nil)
			case "changes":
				extra, err = s.get(ctx, "/products/"+id+"/diff", nil)
			case "looks":
				extra, err = s.get(ctx, "/products/"+id+"/looks", nil)
			default:
				continue
			}
			if err != nil {
				return nil, err
			}
			out[x.(string)] = extra
		}
		return out, nil
	},
}

var createProductCard = Card{
	Name: "create_product", Title: "Make a new product", Part: "Catalog", Kind: Draft, Perm: auth.PermCatalogManage,
	Does:    "Makes a new product as a draft with its name, SKU start and sub-brand; shoppers do not see it until it is published.",
	When:    "Use it for a product that does not exist yet; duplicate_product copies one that does. Then fill it with update_product and make its sizes with update_sizes.",
	Returns: "the new product with its id and version.",
	Rules:   "Run check_words on the name first.",
	Next:    "Ask who it is for (men, women or everyone; it starts as men) and save it as made_for with update_product, then offer to fill in its details, sizes and prices.",
	Screen:  "Products, New product.",
	Input: object([]string{"name", "sku_prefix"}, map[string]any{
		"name":         text("The product's name as shoppers read it.", 120),
		"sku_prefix":   text("How its SKUs start, for example NRV-BLT.", 20),
		"sub_brand_id": text("Its sub-brand's id from get_sub_brands, if it has one.", 36),
	}),
	Covers: []string{"POST /products"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		return s.call(ctx, http.MethodPost, "/products", nil, map[string]any{"name": argString(args, "name"), "sku_prefix": argString(args, "sku_prefix"), "sub_brand_id": argString(args, "sub_brand_id")})
	},
}

var updateProductCard = Card{
	Name: "update_product", Title: "Change a product", Part: "Catalog", Kind: Draft, Perm: auth.PermCatalogManage,
	Does:    "Saves changes to a product's fields into its draft: name, address, description, details and questions, SEO, size chart, fit note, Wear it with picks, Made for, tax and label facts, sub-brand and more.",
	When:    "Read it with get_product first and send its version with only the fields that change, named as get_product names them. Sizes use update_sizes, prices schedule_price; publish makes it live.",
	Returns: "the product as saved, with its new version. If someone saved in between, it says so; read it again.",
	Rules:   "Store text is Markdown. Run check_words on every text first. Photos use set_product_photos; the lookbook is not changed here.",
	Next:    "Tell the person it is saved as a draft, and offer publish.",
	Screen:  "Products, open the product, edit the field, Save.",
	Input: object([]string{"id", "version", "changes"}, map[string]any{
		"id":      productIDInput,
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "The product's version from get_product."},
		"changes": map[string]any{"type": "object", "description": "Only the fields that change, for example {\"seo_title\": \"...\"}; null clears a field. pairs is the Wear it with list: up to 4 product ids, in the order the store shows them. made_for is men, women or everyone."},
	}),
	Covers: []string{"PATCH /products/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "product")
		if err != nil {
			return nil, err
		}
		v, ok := intArg(args, "version")
		changes, isObj := args["changes"].(map[string]any)
		if !ok || !isObj || len(changes) == 0 {
			return nil, plainError("Send the product's version from get_product and at least one field in changes.")
		}
		body := map[string]any{}
		for k, val := range changes {
			body[k] = val
		}
		body["version"] = v
		return s.call(ctx, http.MethodPatch, "/products/"+id, nil, body)
	},
}

var setProductPhotosCard = Card{
	Name: "set_product_photos", Title: "Choose a product's photos", Part: "Catalog", Kind: Draft, Perm: auth.PermCatalogManage,
	Does:    "Sets which photos from the media library a product shows and in what order; the first is the main photo.",
	When:    "Send the whole list: read get_product first and keep the photos not asked to change. upload_photo and finish_upload add new photos to the library and give their ids.",
	Returns: "the product as saved, with its photos.",
	Rules:   "At most 10 photos, each once. On a live product the new photos wait in its draft until publish.",
	Next:    "Offer publish to show the photos to shoppers.",
	Screen:  "Products, open the product, Photos.",
	Input: object([]string{"id", "photo_ids"}, map[string]any{
		"id":        productIDInput,
		"photo_ids": map[string]any{"type": "array", "maxItems": 10, "items": map[string]any{"type": "string"}, "description": "Every photo's id from the media library, main photo first; an empty list takes all photos off."},
	}),
	Covers: []string{"PUT /products/{id}/images"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "product")
		if err != nil {
			return nil, err
		}
		// A list that is not all ids would shrink to fewer photos and quietly take the rest off, so it is refused.
		raw, isList := args["photo_ids"].([]any)
		ids := stringList(raw)
		if !isList || len(ids) != len(raw) {
			return nil, plainError("Send photo_ids as a list of photo ids from the media library, main photo first.")
		}
		return s.call(ctx, http.MethodPut, "/products/"+id+"/images", nil, map[string]any{"asset_ids": ids})
	},
}

var draftSEOCard = Card{
	Name: "draft_seo", Title: "Draft search words with AI", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogManage,
	Does:    "Drafts a product's or collection's search title and description with AI from its own facts, checked against the house rules. Nothing is saved.",
	When:    "Before saving seo_title and seo_description with update_product or save_collection. write starts fresh; rephrase, shorter and luxury work on the current words, or on title and description when sent. It can take up to a minute and uses the AI plan, so call it once and only when asked for search words.",
	Returns: "the drafted title and description, and problems when an answer still breaks a house rule.",
	Rules:   "Show the draft to the person; save it only when they want it, after check_words.",
	Next:    "Offer to save it with update_product (seo_title, seo_description) or save_collection.",
	Screen:  "Products or Collections, open it, Search, the AI button.",
	Input: object([]string{"kind", "id", "action"}, map[string]any{
		"kind":        map[string]any{"type": "string", "enum": []string{"product", "collection"}, "description": "product or collection."},
		"id":          text("The product's or collection's id.", 36),
		"action":      map[string]any{"type": "string", "enum": []string{"write", "rephrase", "shorter", "luxury"}, "description": "write, rephrase, shorter or luxury."},
		"title":       text("rephrase, shorter or luxury: the title to work on, if not the saved one.", 200),
		"description": text("rephrase, shorter or luxury: the description to work on, if not the saved one.", 400),
	}),
	Covers: []string{"POST /products/{id}/seo-draft", "POST /collections/{id}/seo-draft"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		kind := argString(args, "kind")
		if kind != "product" && kind != "collection" {
			return nil, plainError("kind must be product or collection.")
		}
		id, err := idArg(args, "id", kind)
		if err != nil {
			return nil, err
		}
		body := map[string]any{"action": argString(args, "action")}
		for _, k := range []string{"title", "description"} {
			if _, ok := args[k]; ok {
				body[k] = argString(args, k)
			}
		}
		return s.call(ctx, http.MethodPost, "/"+kind+"s/"+id+"/seo-draft", nil, body)
	},
}

var duplicateProductCard = Card{
	Name: "duplicate_product", Title: "Copy a product", Part: "Catalog", Kind: Draft, Perm: auth.PermCatalogManage,
	Does:    "Makes a draft copy of a product, with its fields and sizes, to start a similar one. With for_side it is the women's or men's own version, with its sizes, size chart, fit note, picks and search words still to choose.",
	When:    "Use it when the person wants a new product like an existing one; create_product starts from nothing. Use for_side when a piece comes in different sizes for men and women. One piece with the same sizes for both is not copied: set its made_for to everyone.",
	Returns: "the new draft product with its id.",
	Next:    "Offer to change the copy's name, address and SKUs with update_product.",
	Screen:  "Products, open the product, Duplicate.",
	Input: object([]string{"id"}, map[string]any{
		"id":       productIDInput,
		"for_side": map[string]any{"type": "string", "enum": []string{"men", "women"}, "description": "Make the version for this side of the store. Leave it out for a plain copy."},
	}),
	Covers: []string{"POST /products/{id}/duplicate"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "product")
		if err != nil {
			return nil, err
		}
		q := url.Values{}
		if side := argString(args, "for_side"); side != "" {
			q.Set("for", side)
		}
		return s.call(ctx, http.MethodPost, "/products/"+id+"/duplicate", q, nil)
	},
}

var updateSizesCard = Card{
	Name: "update_sizes", Title: "Change a product's sizes", Part: "Catalog", Kind: Draft, Perm: auth.PermCatalogManage,
	Does:    "Changes a product's sizes: make sizes and colours with their SKUs and first price, put the sizes in order, or change one size's low stock line.",
	When:    "Read the product with get_product first for the size ids. Later prices use schedule_price.",
	Returns: "the sizes as saved.",
	Rules:   "action make takes sizes (and colours); order takes ids; set takes size_id with low_stock_threshold. Whether a size is sold is set_size_selling, which asks first.",
	Next:    "Offer publish once the product is ready.",
	Screen:  "Products, open the product, Sizes.",
	Input: object([]string{"id", "action"}, map[string]any{
		"id":                  productIDInput,
		"action":              map[string]any{"type": "string", "enum": []string{"make", "order", "set"}, "description": "make, order or set."},
		"sizes":               map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 30, "description": "make: the sizes, for example [\"S\",\"M\",\"L\"]."},
		"colours":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 10, "description": "make: the colours, if the product has them."},
		"skus":                map[string]any{"type": "object", "description": "make: an SKU per size, keyed size or size|colour, for example {\"M\": \"NRV-BLT-M\"}; left out SKUs are made from the product's SKU start."},
		"price_rupees":        map[string]any{"type": "number", "minimum": 0, "description": "make: the first price in rupees, for example 1499."},
		"mrp_rupees":          map[string]any{"type": "number", "minimum": 0, "description": "make: the MRP in rupees."},
		"ids":                 map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 100, "description": "order: every size id in the new order."},
		"size_id":             text("set: the size's id from get_product.", 36),
		"low_stock_threshold": map[string]any{"type": "integer", "minimum": 0, "description": "make or set: stock at or under this shows as low."},
	}),
	Covers: []string{"POST /products/{id}/variants/generate", "PUT /products/{id}/variants/order", "PATCH /variants/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "product")
		if err != nil {
			return nil, err
		}
		threshold, hasThreshold := intArg(args, "low_stock_threshold")
		switch argString(args, "action") {
		case "make":
			body := map[string]any{"sizes": args["sizes"], "colours": args["colours"], "skus": args["skus"]}
			if p, ok := paiseArg(args, "price_rupees"); ok {
				body["price_paise"] = p
			}
			if p, ok := paiseArg(args, "mrp_rupees"); ok {
				body["mrp_paise"] = p
			}
			if hasThreshold {
				body["low_stock_threshold"] = threshold
			}
			return s.call(ctx, http.MethodPost, "/products/"+id+"/variants/generate", nil, body)
		case "order":
			return s.call(ctx, http.MethodPut, "/products/"+id+"/variants/order", nil, map[string]any{"ids": args["ids"]})
		case "set":
			sid, err := idArg(args, "size_id", "size")
			if err != nil {
				return nil, err
			}
			if !hasThreshold {
				return nil, plainError("set takes low_stock_threshold; set_size_selling starts or stops selling a size.")
			}
			return s.call(ctx, http.MethodPatch, "/variants/"+sid, nil, map[string]any{"low_stock_threshold": threshold})
		}
		return nil, plainError("action must be make, order or set.")
	},
}

// sizeSelling reads the product and the size whose selling changes, for set_size_selling's preview and run.
func sizeSelling(ctx context.Context, s *Server, args map[string]any) (string, string, error) {
	id, err := idArg(args, "id", "product")
	if err != nil {
		return "", "", err
	}
	sid, err := idArg(args, "size_id", "size")
	if err != nil {
		return "", "", err
	}
	sell, ok := args["sell"].(bool)
	if !ok {
		return "", "", plainError("Send sell: true to sell the size, false to stop.")
	}
	p, _, err := readProduct(ctx, s, id)
	if err != nil {
		return "", "", err
	}
	for _, v := range p.Variants {
		if v.ID != sid {
			continue
		}
		if sell == (v.Status == "active") {
			return "", "", plainError("Size " + p.sizeWords([]string{sid}) + " of " + p.Name + " already is " + map[bool]string{true: "sold", false: "not sold"}[sell] + ".")
		}
		if sell {
			return sid, "Sell " + p.sizeWords([]string{sid}) + " of " + p.Name + " again: shoppers can buy it as soon as the product is live.", nil
		}
		return sid, "Stop selling " + p.sizeWords([]string{sid}) + " of " + p.Name + ": if the product is live, shoppers can no longer buy this size, at once.", nil
	}
	return "", "", plainError("This size is not one of " + p.Name + "'s; get_product lists its sizes.")
}

var setSizeSellingCard = Card{
	Name: "set_size_selling", Title: "Start or stop selling a size", Part: "Catalog", Kind: Confirm, Everyday: true, Perm: auth.PermCatalogManage,
	Does:    "Starts or stops selling one size of a product. On a live product it changes what shoppers can buy at once.",
	When:    "get_product gives the size ids and whether each is sold.",
	Returns: "the size as saved.",
	Screen:  "Products, open the product, Sizes, the size's Sold switch.",
	Input: object([]string{"id", "size_id", "sell"}, map[string]any{
		"id":      productIDInput,
		"size_id": text("The size's id from get_product.", 36),
		"sell":    map[string]any{"type": "boolean", "description": "true sells the size, false stops it."},
	}),
	Covers: []string{"GET /products/{id}", "PATCH /variants/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, words, err := sizeSelling(ctx, s, args)
		return words, err
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		sid, _, err := sizeSelling(ctx, s, args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPatch, "/variants/"+sid, nil, map[string]any{"status": map[bool]string{true: "active", false: "archived"}[args["sell"] == true]})
	},
}
