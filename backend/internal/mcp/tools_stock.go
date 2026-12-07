package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Stock and barcodes (Phase 18, F3). Changing a barcode once it is set is the screens' fresh code step, so the tool
// is an Approval: the person approves it on the NORAVÉ page with their code.

// barcodeReasons are the Barcodes page's own words for each reason.
var barcodeReasons = map[string]string{"moved_to_gs1": "Moved to GS1", "printed_wrong": "Label printed wrong", "supplier": "Supplier code", "other": "Other"}

var changeBarcodeCard = Card{
	Name: "change_barcode", Title: "Change a barcode", Part: "Stock", Kind: Approval, Perm: auth.PermBarcodesReplace,
	Does:    "Changes or retires the barcode of one size once it is set: a new code, NORAVÉ's own code, or none.",
	When:    "variant_id is the size's id (get_product sizes). last4 is the last four digits of the code it has now, so the right size changes. Send code for a new code, inhouse true for NORAVÉ's own, or retire true for none.",
	Returns: "the size's barcode as it now stands.",
	Rules:   "Printed labels with the old code stop matching; say so, so new ones are printed.",
	Next:    "Give the person the page to open; once they approved it there, call again with confirm_key.",
	Screen:  "Barcodes, find the size, Change barcode.",
	Input: object([]string{"variant_id", "reason", "last4"}, map[string]any{
		"variant_id": text("The size's id.", 36),
		"reason":     map[string]any{"type": "string", "enum": []string{"moved_to_gs1", "printed_wrong", "supplier", "other"}, "description": "Why it changes."},
		"note":       text("A short note for the history.", 200),
		"last4":      map[string]any{"type": "string", "pattern": "^[0-9]{4}$", "description": "The last four digits of the code the size has now."},
		"code":       text("The new code, for example a GS1 code of 13 digits.", 40),
		"inhouse":    map[string]any{"type": "boolean", "description": "true gives NORAVÉ's own code instead."},
		"retire":     map[string]any{"type": "boolean", "description": "true takes the code away and leaves none."},
	}),
	Covers: []string{"GET /variants/{id}/barcodes", "GET /barcodes", "POST /variants/{id}/barcode/change"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "variant_id", "size")
		if err != nil {
			return "", err
		}
		if args["retire"] != true && args["inhouse"] != true && argString(args, "code") == "" {
			return "", plainError("Say what the size gets instead: code for a new code, inhouse true for NORAVÉ's own, or retire true for none.")
		}
		name, err := barcodeSize(ctx, s, id)
		if err != nil {
			return "", err
		}
		to := "the code " + argString(args, "code")
		switch {
		case args["retire"] == true:
			to = "no barcode"
		case args["inhouse"] == true:
			to = "NORAVÉ's own code"
		}
		why := barcodeReasons[argString(args, "reason")]
		if why == "" {
			return "", plainError("reason must be one this tool lists.")
		}
		return "Change the barcode of " + name + ", the one ending " + argString(args, "last4") + ", to " + to + ". Reason: " + why + ". Labels printed with the old code stop matching.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "variant_id", "size")
		if err != nil {
			return nil, err
		}
		retire, _ := args["retire"].(bool)
		inhouse, _ := args["inhouse"].(bool)
		return s.call(ctx, http.MethodPost, "/variants/"+id+"/barcode/change", nil, map[string]any{
			"reason": argString(args, "reason"), "note": argString(args, "note"), "last4": argString(args, "last4"),
			"code": argString(args, "code"), "inhouse": inhouse, "retire": retire,
		})
	},
}

// barcodeSize names a size by its product, size and current code, from the Barcodes page's own list.
func barcodeSize(ctx context.Context, s *Server, variantID string) (string, error) {
	raw, err := s.get(ctx, "/variants/"+variantID+"/barcodes", nil)
	if err != nil {
		return "", err
	}
	var h struct {
		Items []struct {
			Code   string `json:"code"`
			Kind   string `json:"kind"`
			Status string `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return "", err
	}
	for _, it := range h.Items {
		if it.Status != "active" {
			continue
		}
		raw, err := s.get(ctx, "/barcodes", url.Values{"tab": {it.Kind}, "q": {it.Code}})
		if err != nil {
			return "", err
		}
		var page struct {
			Items []struct {
				VariantID   string `json:"variant_id"`
				ProductName string `json:"product_name"`
				Size        string `json:"size"`
			} `json:"items"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return "", err
		}
		for _, r := range page.Items {
			if r.VariantID == variantID {
				return r.ProductName + ", " + r.Size, nil
			}
		}
	}
	return "", plainError("This size has no barcode yet, so there is nothing to change; a size with none is given one on the Barcodes page.")
}
