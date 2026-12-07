package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// The shared verbs (Phase 18, plan section 7): one tool per verb, each taking a kind and an id, so the list stays
// short as kinds arrive (collections in F2b, looks and photos later). Each asks the person first, and the route the
// verb calls checks the kind's own permission as the screens do.

// verbKind is one kind a verb works on: the route it calls, and the words for a preview.
type verbKind struct {
	path    string // the record's path, for example /products/
	list    string // for a kind with no route of its own to read: its list, to find the name in
	what    string // "the product"
	tail    string // the route after the id, for example /publish; empty for the record itself
	method  string
	version bool // the route takes the version the person read
	note    bool // the route takes a note for the version history
	effect  string
}

type verb struct {
	card  Card
	kinds map[string]verbKind
}

// recordName reads a record's name for a preview: from its own route, or from its list when it has none.
func recordName(ctx context.Context, s *Server, k verbKind, id string) (string, error) {
	if k.list != "" {
		return listedName(ctx, s, k.list, id)
	}
	raw, err := s.get(ctx, k.path+id, nil)
	if err != nil {
		return "", err
	}
	var r struct {
		Name string `json:"name"`
	}
	return r.Name, json.Unmarshal(raw, &r)
}

func (v verb) kindOf(args map[string]any) (verbKind, string, error) {
	k, ok := v.kinds[argString(args, "kind")]
	if !ok {
		return verbKind{}, "", plainError("kind must be one this tool lists.")
	}
	id, err := idArg(args, "id", "record")
	return k, id, err
}

func (v verb) preview(ctx context.Context, s *Server, args map[string]any) (string, error) {
	k, id, err := v.kindOf(args)
	if err != nil {
		return "", err
	}
	name, err := recordName(ctx, s, k, id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s %s, %s: %s", v.card.Title, k.what, name, k.effect), nil
}

func (v verb) run(ctx context.Context, s *Server, args map[string]any) (any, error) {
	k, id, err := v.kindOf(args)
	if err != nil {
		return nil, err
	}
	var body map[string]any
	if k.version || k.note {
		body = map[string]any{}
		if k.version {
			n, ok := intArg(args, "version")
			if !ok {
				return nil, plainError("Send the version get_product returned, so a change made since is not overwritten.")
			}
			body["version"] = n
		}
		if k.note {
			body["note"] = argString(args, "note")
		}
	}
	if slug := argString(args, "slug"); slug != "" && k.tail == "/restore" {
		body = map[string]any{"slug": slug}
	}
	raw, err := s.call(ctx, k.method, k.path+id+k.tail, nil, body)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return "Done.", nil
	}
	return raw, nil
}

// verbInput is a verb's inputs; withVersion adds the version (and note) its routes need.
func verbInput(kinds []string, withVersion, withNote bool) map[string]any {
	props := map[string]any{
		"kind": map[string]any{"type": "string", "enum": kinds, "description": "What kind of record."},
		"id":   text("The record's id, from its list or get tool.", 36),
	}
	if withVersion {
		props["version"] = map[string]any{"type": "integer", "minimum": 1, "description": "The version the get tool returned, so a change made since is not overwritten."}
	}
	if withNote {
		props["note"] = text("A short note for the version history.", 200)
	}
	req := []string{"kind", "id"}
	if withVersion {
		req = append(req, "version")
	}
	return object(req, props)
}

func makeVerb(c Card, withVersion, withNote bool, kinds map[string]verbKind) Card {
	names := make([]string, 0, len(kinds))
	for _, n := range []string{"product", "size_chart", "sub_brand"} { // a steady order for the schema
		if _, ok := kinds[n]; ok {
			names = append(names, n)
		}
	}
	v := verb{card: c, kinds: kinds}
	c.Kind = Confirm
	c.Input = verbInput(names, withVersion, withNote)
	c.Preview = v.preview
	c.Run = v.run
	return c
}

func productMove(tail, effect string, version, note bool) map[string]verbKind {
	return map[string]verbKind{"product": {path: "/products/", what: "the product", tail: tail, method: http.MethodPost, version: version, note: note, effect: effect}}
}

var publishCard = makeVerb(Card{
	Name: "publish", Title: "Publish", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Publishes a product: its saved draft changes go live on the store, and a draft product appears for shoppers.",
	When:    "Read it with get_product include changes first to see what goes live, and send its version.",
	Returns: "the product as published, with its live version. If someone saved in between, it says so; read it again.",
	Next:    "Say what went live.",
	Screen:  "Products, open the product, Publish.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/publish"},
}, true, true, productMove("/publish", "its saved changes go live for shoppers.", true, true))

var unpublishCard = makeVerb(Card{
	Name: "unpublish", Title: "Unpublish", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Takes a product off the store: shoppers no longer see it, and it stays in Mission Control as a draft.",
	When:    "Use archive instead for a product that is finished for good.",
	Returns: "the product as it now stands.",
	Screen:  "Products, open the product, Unpublish.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/unpublish"},
}, true, false, productMove("/unpublish", "shoppers stop seeing it.", true, false))

var archiveCard = makeVerb(Card{
	Name: "archive", Title: "Archive", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Archives a product that is finished: it leaves the store and the everyday lists, and its history stays.",
	When:    "unarchive brings it back; unpublish only hides it for a while.",
	Returns: "the product as it now stands.",
	Screen:  "Products, open the product, Archive.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/archive"},
}, true, false, productMove("/archive", "it leaves the store and the everyday lists.", true, false))

var unarchiveCard = makeVerb(Card{
	Name: "unarchive", Title: "Unarchive", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Brings an archived product back as a draft, ready to publish again.",
	When:    "Use publish afterwards to show it to shoppers.",
	Returns: "the product as it now stands.",
	Screen:  "Products, Archived, open the product, Unarchive.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/unarchive"},
}, true, false, productMove("/unarchive", "it comes back as a draft.", true, false))

var discardChangesCard = makeVerb(Card{
	Name: "discard_changes", Title: "Throw away changes", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Throws away a product's unpublished changes, so it matches what shoppers see again.",
	When:    "Read get_product include changes first: those changes are lost.",
	Returns: "the product as it now stands.",
	Screen:  "Products, open the product, Discard changes.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/discard-changes"},
}, false, false, productMove("/discard-changes", "its unpublished changes are lost.", false, false))

var deleteCard = makeVerb(Card{
	Name: "delete", Title: "Delete", Part: "Catalog", Perm: auth.PermCatalogManage,
	Does:    "Deletes a product (to the bin, restore_deleted brings it back), a size chart or a sub-brand.",
	When:    "A size chart or sub-brand still in use is refused with which products use it.",
	Returns: "that it is deleted.",
	Screen:  "Products, Size charts or Sub-brands, Delete.",
	Covers:  []string{"GET /products/{id}", "DELETE /products/{id}", "GET /size-charts", "DELETE /size-charts/{id}", "GET /sub-brands", "DELETE /sub-brands/{id}"},
}, false, false, map[string]verbKind{
	"product":    {path: "/products/", what: "the product", method: http.MethodDelete, effect: "it goes to the bin and leaves the store."},
	"size_chart": {path: "/size-charts/", list: "/size-charts", what: "the size chart", method: http.MethodDelete, effect: "it is gone for good."},
	"sub_brand":  {path: "/sub-brands/", list: "/sub-brands", what: "the sub-brand", method: http.MethodDelete, effect: "it leaves the list and cannot be picked again."},
})

var restoreDeletedCard = makeVerb(Card{
	Name: "restore_deleted", Title: "Bring back from the bin", Part: "Catalog", Perm: auth.PermCatalogManage,
	Does:    "Brings a deleted product back from the bin as a draft.",
	When:    "list_products trash true lists the bin. If its address was taken meanwhile, send a new slug.",
	Returns: "the product as it now stands.",
	Screen:  "Products, Bin, Restore.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/restore"},
}, false, false, productMove("/restore", "it comes back as a draft.", false, false))

func init() {
	// restore_deleted may take a new address when the old one was taken meanwhile.
	restoreDeletedCard.Input["properties"].(map[string]any)["slug"] = text("A new address, only if the old one was taken meanwhile.", 120)
}

// listedName finds a size chart's or sub-brand's name in its list (neither has a route of its own to read).
func listedName(ctx context.Context, s *Server, list, id string) (string, error) {
	raw, err := s.get(ctx, list, nil)
	if err != nil {
		return "", err
	}
	var l struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &l); err != nil {
		return "", err
	}
	for _, it := range l.Items {
		if it.ID == id {
			return it.Name, nil
		}
	}
	return "", plainError("Nothing in the list has this id; read the list again.")
}

// restoreProductVersion brings back an old version of a product as its draft (restore_version, kind product).
func restoreProductVersion(ctx context.Context, s *Server, args map[string]any, n int) (any, error) {
	id, err := idArg(args, "id", "product")
	if err != nil {
		return nil, err
	}
	head, _, err := readProduct(ctx, s, id)
	if err != nil {
		return nil, err
	}
	return s.call(ctx, http.MethodPost, "/products/"+id+"/versions/"+strconv.Itoa(n)+"/restore", nil, map[string]any{"version": head.Version})
}
