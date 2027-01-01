package mcp

import (
	"context"
	"fmt"
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// setLookPhotosCard gives a scene its closer photos (WOMENS-STORE-PLAN.md, H6).
var setLookPhotosCard = Card{
	Name: "set_look_photos", Title: "Set a scene's closer photos", Part: "Catalog", Kind: Confirm, Everyday: true, Perm: auth.PermContentEdit,
	Does:    "Sets up to four closer photos beside a whole scene in the lookbook, each with the piece it shows and the point that stays in view.",
	When:    "Send every closer photo the look should have, in order: read get_looks with its id first and keep the ones not asked about. Only a look of kind scene takes them.",
	Returns: "the look with its closer photos.",
	Screen:  "Lookbook, open the look, Closer photos.",
	Input: object([]string{"id", "photos"}, map[string]any{
		"id": text("The look's id from get_looks.", 36),
		"photos": map[string]any{"type": "array", "maxItems": 4, "items": object([]string{"asset_id"}, map[string]any{
			"asset_id":   text("The photo's id from the media library.", 36),
			"product_id": text("The piece it shows, by id; leave out for none.", 36),
			"focus_x":    map[string]any{"type": "integer", "minimum": 0, "maximum": 100, "description": "The point that stays in view, in percent across; 50 when left out."},
			"focus_y":    map[string]any{"type": "integer", "minimum": 0, "maximum": 100, "description": "The same point, in percent down; 50 when left out."},
		}), "description": "Every closer photo, in order; empty takes them all off."},
	}),
	Covers: []string{"GET /looks/{id}", "PUT /looks/{id}/shots"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "id", "look")
		if err != nil {
			return "", err
		}
		name, err := recordName(ctx, s, verbKind{path: "/looks/"}, id)
		if err != nil {
			return "", err
		}
		shots, err := lookPhotos(args)
		if err != nil {
			return "", err
		}
		switch n := len(shots); n {
		case 0:
			return "Take every closer photo off the look " + name + ". Shoppers see it at once.", nil
		case 1:
			return "Give the look " + name + " one closer photo. Shoppers see it at once.", nil
		default:
			return fmt.Sprintf("Give the look %s %d closer photos. Shoppers see them at once.", name, n), nil
		}
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "look")
		if err != nil {
			return nil, err
		}
		shots, err := lookPhotos(args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPut, "/looks/"+id+"/shots", nil, map[string]any{"shots": shots})
	},
}

// lookPhotos reads the photos of a call, with the middle as the point that stays in view when none was sent.
func lookPhotos(args map[string]any) ([]map[string]any, error) {
	list, ok := args["photos"].([]any)
	if !ok {
		return nil, plainError("Send photos as a list, every closer photo the look should have; an empty list takes them all off.")
	}
	out := make([]map[string]any, 0, len(list))
	for _, raw := range list {
		m, _ := raw.(map[string]any)
		shot := map[string]any{"asset_id": argString(m, "asset_id"), "product_id": nil, "focus_x": 50, "focus_y": 50}
		if p := argString(m, "product_id"); p != "" {
			shot["product_id"] = p
		}
		for _, k := range []string{"focus_x", "focus_y"} {
			if v, ok := m[k]; ok {
				shot[k] = v
			}
		}
		out = append(out, shot)
	}
	return out, nil
}
