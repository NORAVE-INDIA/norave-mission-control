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
		Name  string `json:"name"`
		Title string `json:"title"`             // a look has a title
		File  string `json:"original_filename"` // a photo has its file name
	}
	err = json.Unmarshal(raw, &r)
	if r.Name == "" {
		r.Name = r.Title
	}
	if r.Name == "" {
		r.Name = r.File
	}
	return r.Name, err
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
	return done(s.call(ctx, k.method, k.path+id+k.tail, nil, body))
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
	for _, n := range []string{"product", "collection", "look", "size_chart", "sub_brand", "photo"} { // a steady order for the schema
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

// moves is a status move both products and collections make, through their own routes.
func moves(tail, effect string, version, note bool) map[string]verbKind {
	return map[string]verbKind{
		"product":    {path: "/products/", what: "the product", tail: tail, method: http.MethodPost, version: version, note: note, effect: effect},
		"collection": {path: "/collections/", what: "the collection", tail: tail, method: http.MethodPost, version: version, note: note, effect: effect},
	}
}

var publishCard = makeVerb(Card{
	Name: "publish", Title: "Publish", Part: "Catalog", Everyday: true, Perm: auth.PermPublishRun,
	Does:    "Publishes a product or a collection: its saved draft changes go live on the store, and a draft appears for shoppers.",
	When:    "Read it with get_product or get_collection include changes first to see what goes live, and send its version.",
	Returns: "the record as published, with its live version. If someone saved in between, it says so; read it again.",
	Next:    "Say what went live.",
	Screen:  "Products or Collections, open it, Publish.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/publish", "GET /collections/{id}", "POST /collections/{id}/publish"},
}, true, true, moves("/publish", "its saved changes go live for shoppers.", true, true))

var unpublishCard = makeVerb(Card{
	Name: "unpublish", Title: "Unpublish", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Takes a product or a collection off the store: shoppers no longer see it, and it stays in Mission Control as a draft.",
	When:    "Use archive instead for one that is finished for good.",
	Returns: "the record as it now stands.",
	Screen:  "Products or Collections, open it, Unpublish.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/unpublish", "GET /collections/{id}", "POST /collections/{id}/unpublish"},
}, true, false, moves("/unpublish", "shoppers stop seeing it.", true, false))

var archiveCard = makeVerb(Card{
	Name: "archive", Title: "Archive", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Archives a product or a collection that is finished: it leaves the store and the everyday lists, and its history stays.",
	When:    "unarchive brings it back; unpublish only hides it for a while.",
	Returns: "the record as it now stands.",
	Screen:  "Products or Collections, open it, Archive.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/archive", "GET /collections/{id}", "POST /collections/{id}/archive"},
}, true, false, moves("/archive", "it leaves the store and the everyday lists.", true, false))

var unarchiveCard = makeVerb(Card{
	Name: "unarchive", Title: "Unarchive", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Brings an archived product or collection back as a draft, ready to publish again.",
	When:    "Use publish afterwards to show it to shoppers.",
	Returns: "the record as it now stands.",
	Screen:  "Products or Collections, Archived, open it, Unarchive.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/unarchive", "GET /collections/{id}", "POST /collections/{id}/unarchive"},
}, true, false, moves("/unarchive", "it comes back as a draft.", true, false))

var discardChangesCard = makeVerb(Card{
	Name: "discard_changes", Title: "Throw away changes", Part: "Catalog", Perm: auth.PermPublishRun,
	Does:    "Throws away a product's or collection's unpublished changes, so it matches what shoppers see again.",
	When:    "Read get_product or get_collection include changes first: those changes are lost.",
	Returns: "the record as it now stands.",
	Screen:  "Products or Collections, open it, Discard changes.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/discard-changes", "GET /collections/{id}", "POST /collections/{id}/discard-changes"},
}, false, false, moves("/discard-changes", "its unpublished changes are lost.", false, false))

var deleteCard = makeVerb(Card{
	Name: "delete", Title: "Delete", Part: "Catalog", Perm: auth.PermCatalogManage,
	Does:    "Deletes a product, a collection or a photo (to the bin, restore_deleted brings it back), a look, a size chart or a sub-brand.",
	When:    "A live collection is unpublished first. A size chart or sub-brand still in use is refused with which products use it; a photo still in use is refused with how many places use it.",
	Returns: "that it is deleted.",
	Screen:  "Products, Collections, Lookbook, Size charts, Sub-brands or Media, Delete.",
	Covers: []string{"GET /products/{id}", "DELETE /products/{id}", "GET /collections/{id}", "DELETE /collections/{id}", "GET /looks/{id}", "DELETE /looks/{id}",
		"GET /size-charts", "DELETE /size-charts/{id}", "GET /sub-brands", "DELETE /sub-brands/{id}", "GET /media/{id}", "DELETE /media/{id}"},
}, false, false, map[string]verbKind{
	"product":    {path: "/products/", what: "the product", method: http.MethodDelete, effect: "it goes to the bin and leaves the store."},
	"collection": {path: "/collections/", what: "the collection", method: http.MethodDelete, effect: "it goes to the bin."},
	"look":       {path: "/looks/", what: "the look", method: http.MethodDelete, effect: "it leaves the lookbook; only adding its photo again brings it back."},
	"size_chart": {path: "/size-charts/", list: "/size-charts", what: "the size chart", method: http.MethodDelete, effect: "it is gone for good."},
	"sub_brand":  {path: "/sub-brands/", list: "/sub-brands", what: "the sub-brand", method: http.MethodDelete, effect: "it leaves the list and cannot be picked again."},
	"photo":      {path: "/media/", what: "the photo", method: http.MethodDelete, effect: "it goes to the deleted photos."},
})

var restoreDeletedCard = makeVerb(Card{
	Name: "restore_deleted", Title: "Bring back from the bin", Part: "Catalog", Perm: auth.PermCatalogManage,
	Does:    "Brings a deleted product or collection back from the bin as a draft, or a deleted photo back to the media library.",
	When:    "list_products, list_collections or get_media with trash true lists the bin. If a product's or collection's address was taken meanwhile, send a new slug.",
	Returns: "the record as it now stands.",
	Screen:  "Products or Collections, Bin, Restore; Media, Deleted, Restore.",
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/restore", "GET /collections/{id}", "POST /collections/{id}/restore", "GET /media/{id}", "POST /media/{id}/restore"},
}, false, false, withPhoto(moves("/restore", "it comes back as a draft.", false, false)))

// withPhoto adds photos to restore_deleted's kinds.
func withPhoto(k map[string]verbKind) map[string]verbKind {
	k["photo"] = verbKind{path: "/media/", what: "the photo", tail: "/restore", method: http.MethodPost, effect: "it comes back to the media library."}
	return k
}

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

// versionedName reads a product's or collection's name for restore_version's preview, and refuses when the
// current_version sent is not the one now.
func versionedName(ctx context.Context, s *Server, args map[string]any) (string, error) {
	kind := argString(args, "kind")
	id, err := idArg(args, "id", kind)
	if err != nil {
		return "", err
	}
	raw, err := s.get(ctx, "/"+kind+"s/"+id, nil)
	if err != nil {
		return "", err
	}
	var r struct {
		Name    string `json:"name"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", err
	}
	if v, ok := intArg(args, "current_version"); !ok || v != r.Version {
		return "", plainError(fmt.Sprintf("%s changed since it was read, or current_version is missing: read it again and send current_version %d.", r.Name, r.Version))
	}
	return r.Name, nil
}

// restoreRecordVersion brings back an old version of a product or collection as its draft (restore_version), with the
// lock version the person read, so a change saved since the preview is refused, never overwritten.
func restoreRecordVersion(ctx context.Context, s *Server, args map[string]any, n int) (any, error) {
	kind := argString(args, "kind")
	id, err := idArg(args, "id", kind)
	if err != nil {
		return nil, err
	}
	v, _ := intArg(args, "current_version")
	return s.call(ctx, http.MethodPost, "/"+kind+"s/"+id+"/versions/"+strconv.Itoa(n)+"/restore", nil, map[string]any{"version": v})
}
