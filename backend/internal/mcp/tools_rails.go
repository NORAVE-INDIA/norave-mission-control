package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// The home page rails, the lookbook and store order (Phase 18, F2b). Each change reaches the store at once, so each
// asks the person first. The clothing rail's 3D model waits for the photo tools (F2c).

// productNames names products for a preview, in the order given.
func productNames(ctx context.Context, s *Server, ids []string) (string, error) {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if !uuidShape.MatchString(id) {
			return "", plainError("Send each product by its id, as list_products returns it.")
		}
		p, _, err := readProduct(ctx, s, id)
		if err != nil {
			return "", err
		}
		names = append(names, p.Name)
	}
	return andList(names), nil
}

// sideInput is the side of the store a rail belongs to; left out, the men's, as before there were two.
var sideInput = map[string]any{"type": "string", "enum": []string{"men", "women"}, "description": "Whose rail: men (the usual one) or women (the women's side of the store)."}

// sideArg is the side as a query for the route, and as words for a preview.
func sideArg(args map[string]any) (url.Values, string) {
	if argString(args, "side") == "women" {
		return url.Values{"side": {"women"}}, "women's trending rail"
	}
	return nil, "trending rail"
}

// orderNames reads the names behind each id of a list that reorder puts in order.
func orderNames(ctx context.Context, s *Server, kind string, side url.Values) (map[string]string, error) {
	path, q := "/trending", side
	switch kind {
	case "collections":
		path, q = "/collections", url.Values{"size": {"100"}} // shortcut: the preview refuses past 100 collections; page through when the house has more
	case "looks":
		path = "/looks"
	}
	raw, err := s.get(ctx, path, q)
	if err != nil {
		return nil, err
	}
	type row struct {
		ID        string `json:"id"`
		ProductID string `json:"product_id"`
		Name      string `json:"name"`
		Title     string `json:"title"`
	}
	var all struct {
		Items    []row `json:"items"`
		Looks    []row `json:"looks"`
		Clothing []row `json:"clothing"`
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	rows := map[string][]row{"collections": all.Items, "trending": all.Items, "looks": all.Looks, "clothing_rail": all.Clothing}[kind]
	out := map[string]string{}
	for _, r := range rows { // each list fills only one of id or product_id, and one of name or title
		out[r.ID+r.ProductID] = r.Name + r.Title
	}
	return out, nil
}

var getRailsCard = Card{
	Name: "get_rails", Title: "Read the home page rails", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads one side's trending rail, men or women (its products in order, heading, on or off, hanging or clothing style) and the clothing rail's pieces with their pictures.",
	When:    "Read it before update_trending, update_clothing_rail or reorder.",
	Returns: "the rail's settings, its products and the clothing pieces; on_store says whether shoppers see each one.",
	Screen:  "Trending, the Men and Women tabs.",
	Input:   object(nil, map[string]any{"side": sideInput}),
	Covers:  []string{"GET /trending"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		q, _ := sideArg(args)
		return s.get(ctx, "/trending", q)
	},
}

var updateTrendingCard = Card{
	Name: "update_trending", Title: "Change the trending rail", Part: "Catalog", Kind: Confirm, Everyday: true, Perm: auth.PermCatalogManage,
	Does:    "Changes the trending rail of the men's or the women's side: add products, take one off, switch it on or off with its eyebrow and heading, or switch the men's between the hanging and clothing style.",
	When:    "Read get_rails first, with the same side. A piece for women cannot hang on the men's rail, nor the other way; one for everyone may hang on both. action add takes product_ids, remove product_id, rail any of enabled, eyebrow and heading (the rest stay), style style. reorder puts it in order.",
	Returns: "that it is done, or the rail as it now stands.",
	Rules:   "Run check_words on the eyebrow and heading first.",
	Screen:  "Trending.",
	Input: object([]string{"action"}, map[string]any{
		"action":      map[string]any{"type": "string", "enum": []string{"add", "remove", "rail", "style"}, "description": "What to change."},
		"side":        sideInput,
		"product_ids": map[string]any{"type": "array", "maxItems": 50, "items": map[string]any{"type": "string"}, "description": "add: the products to put on the rail."},
		"product_id":  text("remove: the product to take off.", 36),
		"enabled":     map[string]any{"type": "boolean", "description": "rail: true shows the rail on the home page."},
		"eyebrow":     text("rail: the small line above the heading.", 200),
		"heading":     text("rail: the rail's heading.", 400),
		"style":       map[string]any{"type": "string", "enum": []string{"hanging", "clothing"}, "description": "style: the hanging rail or the clothing rail."},
	}),
	Covers: []string{"GET /trending", "GET /products/{id}", "PUT /trending/products", "DELETE /trending/products/{id}", "PUT /trending/rail", "PUT /trending/style"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		return words(trendingStep(ctx, s, args, false))
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		return trendingStep(ctx, s, args, true)
	},
}

// trendingStep words a trending change for the preview, or makes it.
func trendingStep(ctx context.Context, s *Server, args map[string]any, do bool) (any, error) {
	side, rail := sideArg(args)
	switch argString(args, "action") {
	case "add":
		ids := stringList(args["product_ids"])
		names, err := productNames(ctx, s, ids)
		if err != nil || names == "" {
			return "", orPlain(err, "Send product_ids, the products to add.")
		}
		if do {
			return done(s.call(ctx, http.MethodPut, "/trending/products", side, map[string]any{"ids": ids}))
		}
		return "Add " + names + " to the " + rail + ". Shoppers see it at once.", nil
	case "remove":
		id, err := idArg(args, "product_id", "product")
		if err != nil {
			return "", err
		}
		names, err := productNames(ctx, s, []string{id})
		if err != nil {
			return "", err
		}
		if do {
			return done(s.call(ctx, http.MethodDelete, "/trending/products/"+id, side, nil))
		}
		return "Take " + names + " off the " + rail + ". Shoppers see it at once.", nil
	case "rail":
		raw, err := s.get(ctx, "/trending", side)
		if err != nil {
			return "", err
		}
		var t struct {
			Rail map[string]any `json:"rail"`
		}
		if err := json.Unmarshal(raw, &t); err != nil {
			return "", err
		}
		body := map[string]any{"enabled": t.Rail["enabled"], "eyebrow": t.Rail["eyebrow"], "heading": t.Rail["heading"]}
		for _, k := range []string{"enabled", "eyebrow", "heading"} {
			if v, ok := args[k]; ok {
				body[k] = v
			}
		}
		if do {
			return done(s.call(ctx, http.MethodPut, "/trending/rail", side, body))
		}
		shown := "hidden from the front page"
		if body["enabled"] == true {
			shown = "shown on the front page"
		}
		return fmt.Sprintf("Set the %s: eyebrow %s, heading %s, %s. Shoppers see it at once.", rail, orNone(body["eyebrow"]), orNone(body["heading"]), shown), nil
	case "style":
		if side != nil {
			return "", plainError("Only the men's rail has two styles. The women's rail is always the hanging one.")
		}
		style := map[string]string{"hanging": "the hanging rail", "clothing": "the clothing rail"}[argString(args, "style")]
		if style == "" {
			return "", plainError("style must be hanging or clothing.")
		}
		if do {
			return done(s.call(ctx, http.MethodPut, "/trending/style", nil, map[string]any{"style": argString(args, "style")}))
		}
		return "Show the trending products on the home page as " + style + ". Shoppers see it at once.", nil
	}
	return "", plainError("action must be add, remove, rail or style.")
}

var updateClothingRailCard = Card{
	Name: "update_clothing_rail", Title: "Change the clothing rail", Part: "Catalog", Kind: Confirm, Everyday: true, Perm: auth.PermCatalogManage,
	StillAsks: func(args map[string]any) bool {
		return argString(args, "action") == "model" && argString(args, "upload_id") == ""
	},
	Does:    "Changes the clothing rail: add pieces, take one off, set a piece's pictures (how it hangs, its front, back and side cut-outs), its 3D model, or whether the store shows its pictures or its 3D model.",
	When:    "Read get_rails first. action add takes product_ids, remove product_id, pictures product_id with any of hang, front, back and side (the rest stay), model product_id with the upload_id from upload_photo rail_model_product_id (empty takes the model away), show product_id and show. reorder puts it in order.",
	Returns: "that it is done, or the piece as it now stands.",
	Rules:   "Pictures are cut-outs with a see-through background (PNG), by photo id from the media library; an empty one takes that picture away.",
	Screen:  "Trending, Clothing rail.",
	Input: object([]string{"action"}, map[string]any{
		"action":      map[string]any{"type": "string", "enum": []string{"add", "remove", "pictures", "model", "show"}, "description": "What to change."},
		"product_ids": map[string]any{"type": "array", "maxItems": 50, "items": map[string]any{"type": "string"}, "description": "add: the pieces to put on the rail."},
		"product_id":  text("remove, pictures or show: the piece.", 36),
		"hang":        map[string]any{"type": "string", "enum": []string{"hanger", "strap", "photo"}, "description": "pictures: a hanger, a leather strap, or the hanger in the photo."},
		"front":       text("pictures: the front cut-out's photo id.", 40),
		"back":        text("pictures: the back cut-out's photo id.", 40),
		"side":        text("pictures: the side cut-out's photo id.", 40),
		"show":        map[string]any{"type": "string", "enum": []string{"pictures", "model"}, "description": "show: its pictures or its 3D model."},
		"upload_id":   text("model: the 3D model's upload_id from upload_photo; empty takes the model away.", 40),
		"filename":    text("model: the 3D model file's name, shown in Mission Control.", 255),
	}),
	Covers: []string{"GET /trending", "GET /products/{id}", "PUT /clothing-rail/products", "DELETE /clothing-rail/products/{id}", "PUT /clothing-rail/products/{id}/pictures",
		"PUT /clothing-rail/products/{id}/model", "DELETE /clothing-rail/products/{id}/model", "PUT /clothing-rail/products/{id}/show"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		return words(clothingStep(ctx, s, args, false))
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		return clothingStep(ctx, s, args, true)
	},
}

// clothingStep words a clothing rail change for the preview, or makes it.
func clothingStep(ctx context.Context, s *Server, args map[string]any, do bool) (any, error) {
	action := argString(args, "action")
	if action == "add" {
		ids := stringList(args["product_ids"])
		names, err := productNames(ctx, s, ids)
		if err != nil || names == "" {
			return "", orPlain(err, "Send product_ids, the pieces to add.")
		}
		if do {
			return done(s.call(ctx, http.MethodPut, "/clothing-rail/products", nil, map[string]any{"ids": ids}))
		}
		return "Add " + names + " to the clothing rail. Shoppers see it at once.", nil
	}
	id, err := idArg(args, "product_id", "product")
	if err != nil {
		return "", err
	}
	name, err := productNames(ctx, s, []string{id})
	if err != nil {
		return "", err
	}
	path := "/clothing-rail/products/" + id
	switch action {
	case "remove":
		if do {
			return done(s.call(ctx, http.MethodDelete, path, nil, nil))
		}
		return "Take " + name + " off the clothing rail. Shoppers see it at once.", nil
	case "pictures":
		body, err := railPictures(ctx, s, id, args)
		if err != nil {
			return "", err
		}
		if do {
			return done(s.call(ctx, http.MethodPut, path+"/pictures", nil, body))
		}
		return "Change the pictures of " + name + " on the clothing rail. Shoppers see them at once.", nil
	case "model":
		up, sent := args["upload_id"].(string)
		if !sent {
			return "", plainError("Send upload_id, the 3D model from upload_photo, or an empty one to take the model away.")
		}
		if do && up == "" {
			return done(s.call(ctx, http.MethodDelete, path+"/model", nil, nil))
		}
		if do {
			return done(s.call(ctx, http.MethodPut, path+"/model", nil, map[string]any{"upload_id": up, "filename": argString(args, "filename")}))
		}
		if up == "" {
			return "Take the 3D model of " + name + " off the clothing rail. Shoppers see its pictures at once.", nil
		}
		return "Give " + name + " on the clothing rail the 3D model just uploaded. Shoppers see it at once where the piece shows its model.", nil
	case "show":
		show := argString(args, "show")
		words := map[string]string{"pictures": "its pictures", "model": "its 3D model"}[show]
		if words == "" {
			return "", plainError("show must be pictures or model.")
		}
		if do {
			return done(s.call(ctx, http.MethodPut, path+"/show", nil, map[string]any{"show": show}))
		}
		return "Show " + name + " on the clothing rail with " + words + ". Shoppers see it at once.", nil
	}
	return "", plainError("action must be add, remove, pictures, model or show.")
}

// railPictures keeps a piece's pictures that the call does not change.
func railPictures(ctx context.Context, s *Server, id string, args map[string]any) (map[string]any, error) {
	raw, err := s.get(ctx, "/trending", nil)
	if err != nil {
		return nil, err
	}
	type pic struct {
		AssetID string `json:"asset_id"`
	}
	var t struct {
		Clothing []struct {
			ProductID string `json:"product_id"`
			Pictures  struct {
				Hang  string `json:"hang"`
				Front *pic   `json:"front"`
				Back  *pic   `json:"back"`
				Side  *pic   `json:"side"`
			} `json:"pictures"`
		} `json:"clothing"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	for _, c := range t.Clothing {
		if c.ProductID != id {
			continue
		}
		at := func(p *pic) string {
			if p == nil {
				return ""
			}
			return p.AssetID
		}
		body := map[string]any{"hang": c.Pictures.Hang, "front": at(c.Pictures.Front), "back": at(c.Pictures.Back), "side": at(c.Pictures.Side)}
		for _, k := range []string{"hang", "front", "back", "side"} {
			if v, ok := args[k]; ok {
				body[k] = v
			}
		}
		return body, nil
	}
	return nil, plainError("This piece is not on the clothing rail; add it first.")
}

var getLooksCard = Card{
	Name: "get_looks", Title: "Read the lookbook", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads the lookbook's looks in order: each photo, title, line and whose Lookbook it is in (men, women or both). It also gives its kind (a cut_out for the runway, or a whole scene, which can carry closer photos), whether it shows, how many products are tagged and why the store may hide it. With an id, one look with its tagged products and where each pin sits.",
	When:    "Read it before save_look, set_look_pins or reorder.",
	Returns: "the looks, or one look with its pins (x and y from 0 to 1 across and down the photo).",
	Screen:  "Lookbook.",
	Input:   object(nil, map[string]any{"id": text("One look's id, for its pins.", 36)}),
	Covers:  []string{"GET /looks", "GET /looks/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if argString(args, "id") == "" {
			return s.get(ctx, "/looks", nil)
		}
		id, err := idArg(args, "id", "look")
		if err != nil {
			return nil, err
		}
		return s.get(ctx, "/looks/"+id, nil)
	},
}

var saveLookCard = Card{
	Name: "save_look", Title: "Add or change a look", Part: "Catalog", Kind: Confirm, Everyday: true, Adds: true, Perm: auth.PermContentEdit,
	Does:    "Adds a look to the lookbook from a photo in the media library, or changes a look's title, line, side, the point of its photo that stays in view, or whether shoppers see it.",
	When:    "New: send asset_id (and a title). kind cut_out (the usual one) must be the model cut out on a see-through background (PNG), a tall portrait two wide by three tall; kind scene is a whole photograph, for the men's or the women's Lookbook, never both. A change: send id with any of title, line, side, focus_x, focus_y and visible. A look shows only once a product is tagged on it with set_look_pins; a scene takes closer photos with set_look_photos.",
	Returns: "the look as it now stands, with why the store may hide it.",
	Rules:   "Run check_words on the title and the line first. A look for women takes only pieces for women or everyone.",
	Screen:  "Lookbook, Add a look, or open the look.",
	Input: object(nil, map[string]any{
		"asset_id": text("New look: the photo's id from the media library.", 36),
		"kind":     map[string]any{"type": "string", "enum": []string{"cut_out", "scene"}, "description": "New look: a cut-out for the runway or a whole scene."},
		"side":     map[string]any{"type": "string", "enum": []string{"men", "women", "both"}, "description": "Whose Lookbook it is in; a new look without it is men's."},
		"line":     text("A change: one short line under the title.", 200),
		"focus_x":  map[string]any{"type": "integer", "minimum": 0, "maximum": 100, "description": "A change: the point of the photo that stays in view, in percent across."},
		"focus_y":  map[string]any{"type": "integer", "minimum": 0, "maximum": 100, "description": "A change: the same point, in percent down."},
		"id":       text("A change: the look's id from get_looks.", 36),
		"title":    text("The look's title.", 200),
		"visible":  map[string]any{"type": "boolean", "description": "A change: true shows it to shoppers, false hides it."},
	}),
	Covers: []string{"POST /looks", "GET /looks/{id}", "PATCH /looks/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		if argString(args, "id") == "" {
			if argString(args, "asset_id") == "" {
				return "", plainError("Send asset_id for a new look, or id to change one.")
			}
			return "Add a look to the lookbook, " + titleWords(args) + ". It shows once a product is tagged on it.", nil
		}
		id, err := idArg(args, "id", "look")
		if err != nil {
			return "", err
		}
		name, err := recordName(ctx, s, verbKind{path: "/looks/"}, id)
		if err != nil {
			return "", err
		}
		if len(lookChange(args)) == 0 {
			return "", plainError("Send what to change on the look: title, line, side, focus_x, focus_y or visible.")
		}
		out := "Change the look " + name + ":"
		for _, k := range []string{"title", "line"} {
			if _, ok := args[k]; ok {
				out += " " + k + " " + orNone(argString(args, k)) + "."
			}
		}
		if side := map[string]string{"men": "the men's Lookbook", "women": "the women's Lookbook", "both": "both Lookbooks"}[argString(args, "side")]; side != "" {
			out += " in " + side + "."
		}
		_, across := args["focus_x"]
		_, down := args["focus_y"]
		if across || down {
			out += " a new point of the photo stays in view."
		}
		if v, ok := args["visible"].(bool); ok {
			out += map[bool]string{true: " shown to shoppers at once.", false: " hidden from shoppers at once."}[v]
		}
		return out, nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if argString(args, "id") == "" {
			body := map[string]any{"asset_id": argString(args, "asset_id"), "title": argString(args, "title")}
			for _, k := range []string{"side", "kind"} {
				if v := argString(args, k); v != "" {
					body[k] = v
				}
			}
			return s.call(ctx, http.MethodPost, "/looks", nil, body)
		}
		id, err := idArg(args, "id", "look")
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPatch, "/looks/"+id, nil, lookChange(args))
	},
}

// lookChange is what a save_look call changes on an existing look.
func lookChange(args map[string]any) map[string]any {
	body := map[string]any{}
	for _, k := range []string{"title", "line", "side", "focus_x", "focus_y", "visible"} {
		if v, ok := args[k]; ok {
			body[k] = v
		}
	}
	return body
}

func titleWords(args map[string]any) string {
	if t := argString(args, "title"); t != "" {
		return "titled " + t
	}
	return "with no title"
}

var setLookPinsCard = Card{
	Name: "set_look_pins", Title: "Tag products on a look", Part: "Catalog", Kind: Confirm, Everyday: true, Perm: auth.PermContentEdit,
	Does:    "Sets which products are tagged on a look's photo and where each pin sits, so shoppers can tap through to them.",
	When:    "Send every pin the look should have: read get_looks with its id first and keep the pins not asked about.",
	Returns: "the look with its pins.",
	Screen:  "Lookbook, open the look, tag products.",
	Input: object([]string{"id", "pins"}, map[string]any{
		"id": text("The look's id from get_looks.", 36),
		"pins": map[string]any{"type": "array", "items": object([]string{"product_id", "x", "y"}, map[string]any{
			"product_id": text("The tagged product's id.", 36),
			"x":          map[string]any{"type": "number", "minimum": 0, "maximum": 1, "description": "Across the photo, 0 left to 1 right."},
			"y":          map[string]any{"type": "number", "minimum": 0, "maximum": 1, "description": "Down the photo, 0 top to 1 bottom."},
		}), "description": "Every pin the look should have."},
	}),
	Covers: []string{"GET /looks/{id}", "GET /products/{id}", "PUT /looks/{id}/pins"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "id", "look")
		if err != nil {
			return "", err
		}
		name, err := recordName(ctx, s, verbKind{path: "/looks/"}, id)
		if err != nil {
			return "", err
		}
		pins, ok := args["pins"].([]any)
		if !ok {
			return "", plainError("Send pins as a list, every pin the look should have; an empty list takes them all off.")
		}
		ids := make([]string, 0, len(pins))
		for _, p := range pins {
			m, _ := p.(map[string]any)
			ids = append(ids, argString(m, "product_id"))
		}
		if len(ids) == 0 {
			return "Take every tag off the look " + name + ". Shoppers see it at once.", nil
		}
		names, err := productNames(ctx, s, ids)
		if err != nil {
			return "", err
		}
		return "Tag " + names + " on the look " + name + ". Shoppers see it at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "look")
		if err != nil {
			return nil, err
		}
		pins, ok := args["pins"].([]any)
		if !ok {
			return nil, plainError("Send pins as a list, every pin the look should have; an empty list takes them all off.")
		}
		return s.call(ctx, http.MethodPut, "/looks/"+id+"/pins", nil, map[string]any{"pins": pins})
	},
}

var reorderCard = Card{
	Name: "reorder", Title: "Put things in order", Part: "Catalog", Kind: Confirm, Everyday: true, Perm: auth.PermCatalogManage,
	Does:    "Puts the store's collections, the lookbook's looks, the trending rail or the clothing rail in a new order.",
	When:    "Send every id of that list in the new order: read list_collections, get_looks or get_rails first. A collection's own products use set_collection_products.",
	Returns: "that it is done. If the list changed meanwhile, it says so; read it again.",
	Screen:  "Collections, Lookbook or Trending, drag into order.",
	Input: object([]string{"kind", "ids"}, map[string]any{
		"kind": map[string]any{"type": "string", "enum": []string{"collections", "looks", "trending", "clothing_rail"}, "description": "Which list. looks is every look of both sides together."},
		"side": sideInput,
		"ids":  map[string]any{"type": "array", "maxItems": 500, "items": map[string]any{"type": "string"}, "description": "Every id in the list, in the new order: collection or look ids, or product ids for the rails."},
	}),
	Covers: []string{"GET /collections", "PUT /collections/order", "GET /looks", "PUT /looks/order", "GET /trending", "PUT /trending/order", "PUT /clothing-rail/order"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		kind, ids, err := reorderArgs(args)
		if err != nil {
			return "", err
		}
		side, rail := sideArg(args)
		names, err := orderNames(ctx, s, kind, side)
		if err != nil {
			return "", err
		}
		list := make([]string, 0, len(ids))
		for _, id := range ids {
			n, ok := names[id]
			if !ok {
				return "", plainError("An id is not in that list; read it again.")
			}
			list = append(list, n)
		}
		what := map[string]string{"collections": "the collections", "looks": "the looks", "trending": "the " + rail, "clothing_rail": "the clothing rail"}[kind]
		return "Put " + what + " in this order: " + andList(list) + ". Shoppers see it at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		kind, ids, err := reorderArgs(args)
		if err != nil {
			return nil, err
		}
		path := map[string]string{"collections": "/collections/order", "looks": "/looks/order", "trending": "/trending/order", "clothing_rail": "/clothing-rail/order"}[kind]
		var side url.Values
		if kind == "trending" {
			side, _ = sideArg(args)
		}
		return done(s.call(ctx, http.MethodPut, path, side, map[string]any{"ids": ids}))
	},
}

func reorderArgs(args map[string]any) (string, []string, error) {
	kind := argString(args, "kind")
	ids := stringList(args["ids"])
	if kind != "collections" && kind != "looks" && kind != "trending" && kind != "clothing_rail" {
		return "", nil, plainError("kind must be collections, looks, trending or clothing_rail.")
	}
	if len(ids) == 0 {
		return "", nil, plainError("Send ids, every id of the list in the new order.")
	}
	return kind, ids, nil
}

// done answers a route's result, or plain words when it answered nothing.
func done(raw json.RawMessage, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return "Done.", nil
	}
	return raw, nil
}

// words reads a step's preview sentence.
func words(out any, err error) (string, error) {
	w, _ := out.(string)
	return w, err
}

func orNone(v any) string {
	if t, _ := v.(string); t != "" {
		return t
	}
	return "none"
}

// orPlain keeps a route's error, or gives plain words when there was none.
func orPlain(err error, words string) error {
	if err != nil {
		return err
	}
	return plainError(words)
}
