package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Collections and share links (Phase 18, F2b): collections save as drafts until publish; a share link is a private
// address on the store, so making, changing or switching one asks the person first.

var collectionIDInput = text("The collection's id, from list_collections.", 36)

var listCollectionsCard = Card{
	Name: "list_collections", Title: "List collections", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Lists NORAVÉ collections in their store order, with their status and how many products each holds.",
	When:    "Use it to find a collection's id; get_collection reads one in full.",
	Returns: "a page of collections (20 by default, 100 at most) and the total.",
	Screen:  "Collections.",
	Input: object(nil, map[string]any{
		"q":     text("Words to search for in the name.", 100),
		"trash": map[string]any{"type": "boolean", "description": "true lists deleted collections, which restore_deleted brings back."},
		"page":  map[string]any{"type": "integer", "minimum": 1, "description": "Page number, from 1."},
		"size":  map[string]any{"type": "integer", "enum": []int{10, 20, 50, 100}, "description": "Collections per page."},
	}),
	Covers: []string{"GET /collections"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		q := url.Values{}
		if v := argString(args, "q"); v != "" {
			q.Set("q", v)
		}
		if t, _ := args["trash"].(bool); t {
			q.Set("view", "trash")
		}
		for _, k := range []string{"page", "size"} {
			if n, ok := intArg(args, k); ok {
				q.Set(k, strconv.Itoa(n))
			}
		}
		return s.get(ctx, "/collections", q)
	},
}

var getCollectionCard = Card{
	Name: "get_collection", Title: "Read a collection", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads one collection in full: its words, SEO, cover, its products in order, what stops it being published, and its version for saving.",
	When:    "Read it before save_collection, set_collection_products or publish, and send back its version. include adds versions or changes (draft against live).",
	Returns: "the collection, and each extra asked for under its own name.",
	Screen:  "Collections, open the collection.",
	Input: object([]string{"id"}, map[string]any{
		"id":      collectionIDInput,
		"include": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": []string{"versions", "changes"}}, "description": "Extras to add: versions, changes."},
	}),
	Covers: []string{"GET /collections/{id}", "GET /collections/{id}/versions", "GET /collections/{id}/diff"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "collection")
		if err != nil {
			return nil, err
		}
		raw, err := s.get(ctx, "/collections/"+id, nil)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"collection": raw}
		include, _ := args["include"].([]any)
		for _, x := range include {
			name, _ := x.(string)
			tail := map[string]string{"versions": "/versions", "changes": "/diff"}[name]
			if tail == "" {
				continue
			}
			extra, err := s.get(ctx, "/collections/"+id+tail, nil)
			if err != nil {
				return nil, err
			}
			out[name] = extra
		}
		return out, nil
	},
}

var saveCollectionCard = Card{
	Name: "save_collection", Title: "Make or change a collection", Part: "Catalog", Kind: Draft, Perm: auth.PermCatalogManage,
	Does:    "Makes a new collection as a draft from its name, or saves changes to one into its draft: name, address, description, SEO, cover photo.",
	When:    "New: send only name. A change: read it with get_collection and send id, version and only the fields that change in changes. Its products use set_collection_products; publish makes it live.",
	Returns: "the collection as saved, with its id and new version. If someone saved in between, it says so; read it again.",
	Rules:   "Store text is Markdown. Run check_words on every text first.",
	Next:    "Tell the person it is saved as a draft, and offer publish.",
	Screen:  "Collections, New collection, or open the collection and Save.",
	Input: object(nil, map[string]any{
		"name":    text("New collection: its name as shoppers read it.", 100),
		"id":      text("A change: the collection's id from list_collections.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "A change: the version from get_collection."},
		"changes": map[string]any{"type": "object", "description": "A change: only the fields that change, named as get_collection names them (name, slug, description, seo_title, seo_description, cover_asset_id); null clears one."},
	}),
	Covers: []string{"POST /collections", "PATCH /collections/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if argString(args, "id") == "" {
			return s.call(ctx, http.MethodPost, "/collections", nil, map[string]any{"name": argString(args, "name")})
		}
		id, err := idArg(args, "id", "collection")
		if err != nil {
			return nil, err
		}
		v, ok := intArg(args, "version")
		changes, isObj := args["changes"].(map[string]any)
		if !ok || !isObj || len(changes) == 0 {
			return nil, plainError("Send the collection's version from get_collection and at least one field in changes.")
		}
		body := map[string]any{}
		for k, val := range changes {
			body[k] = val
		}
		body["version"] = v
		return s.call(ctx, http.MethodPatch, "/collections/"+id, nil, body)
	},
}

var setCollectionProductsCard = Card{
	Name: "set_collection_products", Title: "Set a collection's products", Part: "Catalog", Kind: Draft, Perm: auth.PermCatalogManage,
	Does:    "Sets which products a collection holds and in what order, into its draft.",
	When:    "Send the whole list in the order shoppers should see it: read get_collection first and change only what was asked. publish makes the new list live.",
	Returns: "the collection as saved.",
	Next:    "Offer publish to make the new list live.",
	Screen:  "Collections, open the collection, Products.",
	Input: object([]string{"id", "product_ids"}, map[string]any{
		"id":          collectionIDInput,
		"product_ids": map[string]any{"type": "array", "maxItems": 500, "items": map[string]any{"type": "string"}, "description": "Every product's id, in order; an empty list leaves the collection empty."},
	}),
	Covers: []string{"PUT /collections/{id}/products"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "collection")
		if err != nil {
			return nil, err
		}
		ids := stringList(args["product_ids"])
		if ids == nil {
			ids = []string{}
		}
		return s.call(ctx, http.MethodPut, "/collections/"+id+"/products", nil, map[string]any{"product_ids": ids})
	},
}

var productCategoriesCard = Card{
	Name: "product_categories", Title: "Read a product's categories", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Lists every category with whether this product is in it, whether it is in it on the store, and whether that waits for the category to be published.",
	When:    "Use it to find a live product that is in no category, or before set_product_category.",
	Returns: "every category with in, on_store and waiting.",
	Screen:  "Products, open the product, Where it shows.",
	Input:   object([]string{"id"}, map[string]any{"id": productIDInput}),
	Covers:  []string{"GET /products/{id}/categories"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "product")
		if err != nil {
			return nil, err
		}
		return s.get(ctx, "/products/"+id+"/categories", nil)
	},
}

var setProductCategoryCard = Card{
	Name: "set_product_category", Title: "Put a product in a category", Part: "Catalog", Kind: Draft, Perm: auth.PermCatalogManage,
	Does:    "Puts one product at the end of a category, or takes it out, without sending the category's whole list.",
	When:    "A live category keeps the change in its draft: offer publish for the category to make it live.",
	Returns: "every category with this product's place in it.",
	Next:    "Offer publish for the category when waiting is true.",
	Screen:  "Products, open the product, Where it shows.",
	Input: object([]string{"id", "collection_id", "in"}, map[string]any{
		"id":            productIDInput,
		"collection_id": collectionIDInput,
		"in":            map[string]any{"type": "boolean", "description": "true puts the product in the category, false takes it out."},
	}),
	Covers: []string{"PUT /products/{id}/categories/{collectionId}", "DELETE /products/{id}/categories/{collectionId}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "product")
		if err != nil {
			return nil, err
		}
		col, err := idArg(args, "collection_id", "collection")
		if err != nil {
			return nil, err
		}
		in, ok := args["in"].(bool)
		if !ok {
			return nil, plainError("Send in: true to put the product in the category, or false to take it out.")
		}
		method := http.MethodDelete
		if in {
			method = http.MethodPut
		}
		return s.call(ctx, method, "/products/"+id+"/categories/"+col, nil, nil)
	},
}

var getShareLinksCard = Card{
	Name: "get_share_links", Title: "Read share links", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Lists the private links that share the lookbook or a collection: their key, whether they ask for an email, when they end and whether they work now. With an id and openings, who opened that link.",
	When:    "A link's store address is /s/ followed by its key.",
	Returns: "the links; openings come with emails masked and what each person looked at.",
	Rules:   "Only owners, admins and editors read openings.",
	Screen:  "Share links, open the link, Openings.",
	Input: object(nil, map[string]any{
		"id":       text("One link's id, for its openings.", 36),
		"openings": map[string]any{"type": "boolean", "description": "true, with id, lists who opened the link."},
	}),
	Covers: []string{"GET /share-links", "GET /share-links/{id}/openings"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if on, _ := args["openings"].(bool); !on {
			return s.get(ctx, "/share-links", nil)
		}
		id, err := idArg(args, "id", "link")
		if err != nil {
			return nil, err
		}
		raw, err := s.get(ctx, "/share-links/"+id+"/openings", nil)
		if err != nil {
			return nil, err
		}
		return json.RawMessage(maskEmails(raw)), nil
	},
}

type savedLink struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Gate    bool       `json:"gate"`
	EndsAt  *time.Time `json:"ends_at"`
	Version int        `json:"version"`
}

// shareLink finds one link in the list (there is no route for one link).
func shareLink(ctx context.Context, s *Server, id string) (savedLink, error) {
	raw, err := s.get(ctx, "/share-links", nil)
	if err != nil {
		return savedLink{}, err
	}
	var l struct {
		Items []savedLink `json:"items"`
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return savedLink{}, err
	}
	for _, it := range l.Items {
		if it.ID == id {
			return it, nil
		}
	}
	return savedLink{}, plainError("No share link has this id; read get_share_links again.")
}

// shareBody is what save_share_link sends. A change starts from the link as saved, so what is not sent stays.
func shareBody(ctx context.Context, s *Server, args map[string]any) (id string, body map[string]any, ends *time.Time, err error) {
	var cur savedLink
	if argString(args, "id") != "" {
		if id, err = idArg(args, "id", "link"); err != nil {
			return "", nil, nil, err
		}
		if cur, err = shareLink(ctx, s, id); err != nil {
			return "", nil, nil, err
		}
	}
	ends = cur.EndsAt
	if _, sent := args["ends_at"]; sent {
		if ends, err = timeArg(args, "ends_at", true); err != nil {
			return "", nil, nil, err
		}
	}
	gate := cur.Gate
	if g, sent := args["gate"].(bool); sent {
		gate = g
	}
	name := cur.Name
	if n := argString(args, "name"); n != "" {
		name = n
	}
	body = map[string]any{"name": name, "gate": gate, "ends_at": ends}
	if id == "" {
		body["kind"], body["collection_id"] = argString(args, "kind"), argString(args, "collection_id")
	} else {
		body["version"] = cur.Version
	}
	return id, body, ends, nil
}

var saveShareLinkCard = Card{
	Name: "save_share_link", Title: "Make or change a share link", Part: "Catalog", Kind: Confirm, Perm: auth.PermCatalogManage,
	Does:    "Makes a private link that shares the lookbook or one collection, or changes a link's name, email ask and end date.",
	When:    "New: send name, kind and, for a collection, collection_id. A change: send id and only what changes; an empty ends_at makes it never end.",
	Returns: "the link with its key; its store address is /s/ followed by the key.",
	Next:    "Give the person the address to share.",
	Screen:  "Share links, New link, or open the link and Save.",
	Input: object(nil, map[string]any{
		"id":            text("A change: the link's id from get_share_links.", 36),
		"name":          text("A name only the team sees, for example who it is for.", 200),
		"kind":          map[string]any{"type": "string", "enum": []string{"lookbook", "collection"}, "description": "New link: what it shares."},
		"collection_id": text("New link of kind collection: the collection's id.", 36),
		"gate":          map[string]any{"type": "boolean", "description": "true asks visitors for their email before they see it."},
		"ends_at":       text("When it stops working: a date like 2027-01-15 (the end of that day, IST) or a full time; leave it out and it never ends.", 40),
	}),
	Covers: []string{"GET /share-links", "POST /share-links", "PUT /share-links/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, body, ends, err := shareBody(ctx, s, args)
		if err != nil {
			return "", err
		}
		ask := "anyone with the address"
		if body["gate"] == true {
			ask = "visitors who give their email"
		}
		if id != "" {
			return fmt.Sprintf("Change the share link %s: open to %s, %s.", body["name"], ask, whenWords(ends, "never ends")), nil
		}
		what := "the lookbook"
		if body["kind"] == "collection" {
			what = "a collection"
		}
		return fmt.Sprintf("Make a share link %s for %s: open to %s, %s.", body["name"], what, ask, whenWords(ends, "never ends")), nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, body, _, err := shareBody(ctx, s, args)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return s.call(ctx, http.MethodPost, "/share-links", nil, body)
		}
		return s.call(ctx, http.MethodPut, "/share-links/"+id, nil, body)
	},
}

var setShareLinkActiveCard = Card{
	Name: "set_share_link_active", Title: "Switch a share link on or off", Part: "Catalog", Kind: Confirm, Perm: auth.PermCatalogManage,
	Does:    "Switches a share link off, so its address stops working at once, or on again.",
	When:    "Find the link's id with get_share_links. A link is never deleted, only switched off.",
	Returns: "the link as it now stands.",
	Screen:  "Share links, the link's switch.",
	Input: object([]string{"id", "active"}, map[string]any{
		"id":     text("The link's id from get_share_links.", 36),
		"active": map[string]any{"type": "boolean", "description": "true switches it on, false off."},
	}),
	Covers: []string{"GET /share-links", "POST /share-links/{id}/active"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "id", "link")
		if err != nil {
			return "", err
		}
		l, err := shareLink(ctx, s, id)
		if err != nil {
			return "", err
		}
		if on, _ := args["active"].(bool); on {
			return "Switch on the share link " + l.Name + ": its address works again.", nil
		}
		return "Switch off the share link " + l.Name + ": its address stops working at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "link")
		if err != nil {
			return nil, err
		}
		on, _ := args["active"].(bool)
		return s.call(ctx, http.MethodPost, "/share-links/"+id+"/active", nil, map[string]any{"active": on})
	},
}
