package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/vendors"
)

// Vendors and their BIS licences (Phase 18, F6b3b), through the Vendors screen's own routes. Purchase orders:
// tools_purchases.go.

var vendorViews = map[string]moneyView{
	"list": {"/vendors", []string{"q", "active", "page", "size"}, "Vendors"},
	"one":  {"/vendors/", []string{"id"}, "Vendors, open the vendor"},
}

var getVendorsCard = Card{
	Name: "get_vendors", Title: "Read vendors", Part: "Expenses", Kind: Read, Perm: auth.PermVendorsView,
	Does:    "Reads the makers and suppliers NORAVÉ buys from: the list, or one with its spend, purchase orders and BIS licences.",
	When:    "view list (q, active, page, size) or one (id). Read a vendor before save_vendor or save_licence and send back its version.",
	Returns: "what the screen shows; one vendor's licence files each with a link that opens in the person's signed in browser. Spend, purchase orders and licences are left out for a role that does not see them.",
	Next:    "save_vendor to add or change one; save_purchase_order to order from one.",
	Screen:  "Vendors.",
	Input: object(nil, map[string]any{
		"view":   map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(vendorViews)), "description": "What to read; list when left out."},
		"id":     text("one: the vendor's id.", 36),
		"q":      text("list: words to find in the name, GSTIN, phone or what they make.", 100),
		"active": map[string]any{"type": "string", "enum": []string{"yes", "no"}, "description": "list: only switched on (yes) or switched off (no) vendors."},
		"page":   map[string]any{"type": "integer", "minimum": 1, "description": "list: page number, from 1."},
		"size":   map[string]any{"type": "integer", "enum": []int{10, 20, 50, 100}, "description": "list: vendors per page."},
	}),
	Covers: []string{"GET /vendors", "GET /vendors/{id}", "GET /vendors/{id}/licences/{licence}/file"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		name := trimmed(args, "view")
		if name == "" {
			name = "list"
		}
		v, ok := vendorViews[name]
		if !ok {
			return nil, plainError("view is list or one.")
		}
		q, err := viewQuery(args, name+" view", v.args)
		if err != nil {
			return nil, err
		}
		if name == "list" {
			return s.get(ctx, v.path, q)
		}
		id, err := idArg(args, "id", "vendor")
		if err != nil {
			return nil, err
		}
		raw, err := s.get(ctx, v.path+id, nil)
		if err != nil {
			return nil, err
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, err
		}
		licences, _ := out["licences"].([]any)
		for _, l := range licences {
			if m, ok := l.(map[string]any); ok && m["file_kind"] != "" {
				lid, _ := m["id"].(string)
				m["file_link"] = s.Issuer + "/v1/vendors/" + id + "/licences/" + lid + "/file"
			}
		}
		return out, nil
	},
}

// vendorHead is what a preview says about a saved vendor, and whether the person may change it.
type vendorHead struct {
	Name              string            `json:"name"`
	Version           int               `json:"version"`
	CanChange         bool              `json:"can_change"`
	CanChangeLicences bool              `json:"can_change_licences"`
	Licences          []vendors.Licence `json:"licences"`
	raw               json.RawMessage
}

func readVendor(ctx context.Context, s *Server, id string) (vendorHead, error) {
	var v vendorHead
	raw, err := s.get(ctx, "/vendors/"+id, nil)
	if err != nil {
		return v, err
	}
	v.raw = raw
	return v, json.Unmarshal(raw, &v)
}

// vendorForm is a new vendor's fields, or the saved vendor with only the changes laid over it.
func vendorForm(ctx context.Context, s *Server, args map[string]any) (string, vendorHead, vendors.Input, error) {
	var head vendorHead
	fields, _ := args["fields"].(map[string]any)
	if len(fields) == 0 {
		return "", head, vendors.Input{}, plainError("Send fields: name, gstin, makes, phone, email, notes, active; for a change only what changes.")
	}
	if _, ok := fields["version"]; ok {
		return "", head, vendors.Input{}, plainError("version is set by this tool; leave it out of fields.")
	}
	merged := maps.Clone(fields)
	id := ""
	if argString(args, "id") != "" {
		var err error
		if id, err = idArg(args, "id", "vendor"); err != nil {
			return "", head, vendors.Input{}, err
		}
		if head, err = readVendor(ctx, s, id); err != nil {
			return "", head, vendors.Input{}, err
		}
		if !head.CanChange {
			return "", head, vendors.Input{}, plainError("Only owners, admins and finance change vendors.")
		}
		var was vendors.Input
		if err := json.Unmarshal(head.raw, &was); err != nil {
			return "", head, vendors.Input{}, err
		}
		if merged, err = asMap(was); err != nil {
			return "", head, vendors.Input{}, err
		}
		maps.Copy(merged, fields)
		if merged["version"], err = versionOf(args, head.Version, "get_vendors one"); err != nil {
			return "", head, vendors.Input{}, err
		}
	}
	in, err := strictForm[vendors.Input](merged, "vendor form")
	return id, head, in, err
}

var saveVendorCard = Card{
	Name: "save_vendor", Title: "Add or change a vendor", Part: "Expenses", Kind: Confirm, Perm: auth.PermVendorsManage,
	Does:    "Adds a maker or supplier, or changes one: name, GSTIN, what they make, phone, email, notes, or switching them off.",
	When:    "New: fields with at least the name. A change: id, its version from get_vendors one and only the fields that change. A lead becomes a vendor through vendor_from_lead instead.",
	Returns: "the vendor as saved.",
	Rules:   "A vendor is switched off (active false), never removed; a switched off one takes no new purchase order.",
	Next:    "Say what was saved.",
	Screen:  "Vendors, Add vendor, or open the vendor and Edit.",
	Input: object([]string{"fields"}, map[string]any{
		"id":      text("A change: the vendor's id.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "A change: the version get_vendors one gave."},
		"fields":  map[string]any{"type": "object", "description": "name, gstin, makes (what they make), phone, email, notes, active (true or false)."},
	}),
	Covers: []string{"GET /vendors/{id}", "POST /vendors", "PUT /vendors/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, head, in, err := vendorForm(ctx, s, args)
		if err != nil {
			return "", err
		}
		if id == "" {
			return "Add the vendor " + in.Name + ".", nil
		}
		fields, _ := args["fields"].(map[string]any)
		if a, ok := fields["active"].(bool); ok && len(fields) == 1 {
			return map[bool]string{true: "Switch on ", false: "Switch off "}[a] + head.Name + map[bool]string{true: ".", false: ": it takes no new purchase order."}[a], nil
		}
		return "Change the vendor " + head.Name + ": " + strings.Join(slices.Sorted(maps.Keys(fields)), ", ") + ".", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, _, in, err := vendorForm(ctx, s, args)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return s.call(ctx, http.MethodPost, "/vendors", nil, in)
		}
		return s.call(ctx, http.MethodPut, "/vendors/"+id, nil, in)
	},
}

var vendorFromLeadCard = Card{
	Name: "vendor_from_lead", Title: "Make a vendor from a lead", Part: "Expenses", Kind: Confirm, Perm: auth.PermVendorsManage,
	Does:    "Makes a vendor from a lead: its name, phone and what it makes, linked back to the lead.",
	When:    "When a lead found by get_leads or find_leads becomes a maker NORAVÉ buys from. A lead already made into a vendor answers that vendor.",
	Returns: "the vendor.",
	Rules:   "Needs Vendors and Leads rights, so owners and admins do it.",
	Next:    "save_vendor to add the GSTIN or email.",
	Screen:  "Leads, open the lead, Make vendor.",
	Input: object([]string{"lead_id"}, map[string]any{
		"lead_id": text("The lead's id.", 36),
	}),
	Covers: []string{"GET /leads/{id}", "POST /vendors/from-lead/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "lead_id", "lead")
		if err != nil {
			return "", err
		}
		raw, err := s.get(ctx, "/leads/"+id, nil)
		if err != nil {
			return "", err
		}
		var l struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &l); err != nil {
			return "", err
		}
		return "Make a vendor from the lead \"" + l.Name + "\", with its name, phone and what it makes.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "lead_id", "lead")
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/vendors/from-lead/"+id, nil, nil)
	},
}

var uploadLicenceFileCard = Card{
	Name: "upload_licence_file", Title: "Upload a BIS licence file", Part: "Expenses", Kind: Direct, Perm: auth.PermVendorsManage,
	Does:    "Starts adding a BIS licence's photo or PDF: gives a signed address to send the file to, or takes a small one inline.",
	When:    "Send content_type and size_bytes (the file's exact size), then PUT the file's bytes to upload_url with exactly the headers given, within 15 minutes, for example curl -T licence.pdf -H 'Content-Type: application/pdf' '<upload_url>'. An app that cannot send a file may put one under 700 KB in data_base64.",
	Returns: "the upload's id, upload_url and headers; its id goes in save_licence file_token.",
	Rules:   "JPEG, PNG, WebP or PDF, 10 MB at most; iPhone HEIC photos cannot be read.",
	Next:    "save_licence with file_token.",
	Screen:  "Vendors, open the vendor, BIS licences, Add or Edit, Add the file.",
	Input: object([]string{"content_type"}, map[string]any{
		"content_type": map[string]any{"type": "string", "enum": []string{"image/jpeg", "image/png", "image/webp", "application/pdf"}, "description": "The file's type."},
		"size_bytes":   map[string]any{"type": "integer", "minimum": 1, "description": "The file's exact size in bytes."},
		"data_base64":  map[string]any{"type": "string", "maxLength": maxInlinePhoto/3*4 + 64, "description": "Only for a file under 700 KB from an app that cannot send one: its bytes in base64."},
	}),
	Covers: []string{"POST /vendors/licence-files"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		kind := argString(args, "content_type")
		inline := argString(args, "data_base64")
		if inline == "" {
			size, ok := intArg(args, "size_bytes")
			if !ok {
				return nil, plainError("Send size_bytes, the file's exact size.")
			}
			return s.call(ctx, http.MethodPost, "/vendors/licence-files", nil, map[string]any{"content_type": kind, "size_bytes": size})
		}
		if _, after, ok := strings.Cut(inline, ";base64,"); ok { // a data: address as some apps write it
			inline = after
		}
		data, err := base64.StdEncoding.DecodeString(inline)
		if err != nil {
			return nil, plainError("data_base64 is not valid base64.")
		}
		if len(data) > maxInlinePhoto {
			return nil, plainError("This file is too large to send inline. Leave out data_base64 to get an upload address for it.")
		}
		raw, err := s.call(ctx, http.MethodPost, "/vendors/licence-files", nil, map[string]any{"content_type": kind, "size_bytes": len(data)})
		if err != nil {
			return nil, err
		}
		var t vendors.LicenceTicket
		if err := json.Unmarshal(raw, &t); err != nil {
			return nil, err
		}
		if err := s.putFile(ctx, t.UploadURL, t.Headers, data); err != nil {
			return nil, err
		}
		return map[string]any{"file_token": t.ID, "next": "Send file_token to save_licence."}, nil
	},
}

// licenceForm is a new licence's fields, or the saved licence with only the changes laid over it.
func licenceForm(ctx context.Context, s *Server, args map[string]any) (string, string, vendorHead, *vendors.Licence, vendors.LicenceInput, error) {
	var head vendorHead
	vid, err := idArg(args, "vendor_id", "vendor")
	if err != nil {
		return "", "", head, nil, vendors.LicenceInput{}, err
	}
	fields, _ := args["fields"].(map[string]any)
	if len(fields) == 0 {
		return "", "", head, nil, vendors.LicenceInput{}, plainError("Send fields: number, standard, covers, valid_from, valid_until, file_token with file_name, or remove_file.")
	}
	if _, ok := fields["version"]; ok {
		return "", "", head, nil, vendors.LicenceInput{}, plainError("version is set by this tool; leave it out of fields.")
	}
	if head, err = readVendor(ctx, s, vid); err != nil {
		return "", "", head, nil, vendors.LicenceInput{}, err
	}
	if !head.CanChangeLicences {
		return "", "", head, nil, vendors.LicenceInput{}, plainError("Only owners, admins and finance change BIS licences.")
	}
	merged := maps.Clone(fields)
	lid := argString(args, "id")
	var was *vendors.Licence
	if lid != "" {
		if lid, err = idArg(args, "id", "licence"); err != nil {
			return "", "", head, nil, vendors.LicenceInput{}, err
		}
		i := slices.IndexFunc(head.Licences, func(l vendors.Licence) bool { return l.ID == lid })
		if i < 0 {
			return "", "", head, nil, vendors.LicenceInput{}, plainError("This vendor has no licence with this id; get_vendors one lists them.")
		}
		was = &head.Licences[i]
		now := vendors.LicenceInput{Number: was.Number, Standard: was.Standard, Covers: was.Covers, ValidFrom: was.ValidFrom, ValidUntil: was.ValidUntil}
		if merged, err = asMap(now); err != nil {
			return "", "", head, nil, vendors.LicenceInput{}, err
		}
		maps.Copy(merged, fields)
		if merged["version"], err = versionOf(args, was.Version, "get_vendors one"); err != nil {
			return "", "", head, nil, vendors.LicenceInput{}, err
		}
	}
	if t, _ := merged["file_token"].(string); t != "" && !billUpload.MatchString(t) {
		return "", "", head, nil, vendors.LicenceInput{}, plainError("file_token is the id upload_licence_file gave.")
	}
	in, err := strictForm[vendors.LicenceInput](merged, "licence form")
	return vid, lid, head, was, in, err
}

var saveLicenceCard = Card{
	Name: "save_licence", Title: "Add or change a BIS licence", Part: "Expenses", Kind: Confirm, Perm: auth.PermVendorsManage,
	Does:    "Adds a maker's BIS licence (needed before ordering footwear from them), or changes one: number, standard, what it covers, the days it is valid, its file.",
	When:    "New: vendor_id and fields. A change: also id and version from get_vendors one, and only the fields that change. A file comes first through upload_licence_file.",
	Returns: "the vendor with its licences.",
	Rules:   "Days like 2026-12-07. A licence number is on one vendor only.",
	Next:    "Say until when the maker is licensed.",
	Screen:  "Vendors, open the vendor, BIS licences, Add or Edit.",
	Input: object([]string{"vendor_id", "fields"}, map[string]any{
		"vendor_id": text("The vendor's id.", 36),
		"id":        text("A change: the licence's id.", 36),
		"version":   map[string]any{"type": "integer", "minimum": 1, "description": "A change: the licence's version get_vendors one gave."},
		"fields":    map[string]any{"type": "object", "description": "number, standard (for example IS 15844), covers (what it covers), valid_from, valid_until, file_token with file_name (from upload_licence_file), remove_file (true to take the file off)."},
	}),
	Covers: []string{"GET /vendors/{id}", "POST /vendors/{id}/licences", "PUT /vendors/{id}/licences/{licence}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, lid, head, was, in, err := licenceForm(ctx, s, args)
		if err != nil {
			return "", err
		}
		if in.Number == "" || in.ValidFrom == "" || in.ValidUntil == "" {
			return "", plainError("A licence needs its number, standard, valid_from and valid_until.")
		}
		valid := " valid " + dayWords(in.ValidFrom) + " to " + dayWords(in.ValidUntil)
		if lid == "" {
			return "Add the BIS licence " + in.Number + " to " + head.Name + "," + valid + ".", nil
		}
		return "Change the BIS licence " + was.Number + " of " + head.Name + ": it will be " + in.Number + "," + valid + ".", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		vid, lid, _, _, in, err := licenceForm(ctx, s, args)
		if err != nil {
			return nil, err
		}
		if lid == "" {
			return s.call(ctx, http.MethodPost, "/vendors/"+vid+"/licences", nil, in)
		}
		return s.call(ctx, http.MethodPut, "/vendors/"+vid+"/licences/"+lid, nil, in)
	},
}

var removeLicenceCard = Card{
	Name: "remove_licence", Title: "Remove a BIS licence", Part: "Expenses", Kind: Confirm, Perm: auth.PermVendorsManage,
	Does:    "Removes a BIS licence typed by mistake from a vendor.",
	When:    "Only for a licence that was wrong. One that ran out stays as the record; add the new one with save_licence.",
	Returns: "the vendor with its licences.",
	Screen:  "Vendors, open the vendor, BIS licences, the licence's Remove.",
	Input: object([]string{"vendor_id", "id", "version"}, map[string]any{
		"vendor_id": text("The vendor's id.", 36),
		"id":        text("The licence's id.", 36),
		"version":   map[string]any{"type": "integer", "minimum": 1, "description": "The licence's version get_vendors one gave."},
	}),
	Covers: []string{"GET /vendors/{id}", "POST /vendors/{id}/licences/{licence}/remove"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, head, l, err := licenceToRemove(ctx, s, args)
		if err != nil {
			return "", err
		}
		return "Remove the BIS licence " + l.Number + " from " + head.Name + ". Footwear from them then asks first when ordered, unless another licence is in force.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		vid, _, l, err := licenceToRemove(ctx, s, args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/vendors/"+vid+"/licences/"+l.ID+"/remove", nil, map[string]any{"version": l.Version})
	},
}

func licenceToRemove(ctx context.Context, s *Server, args map[string]any) (string, vendorHead, vendors.Licence, error) {
	var head vendorHead
	vid, err := idArg(args, "vendor_id", "vendor")
	if err != nil {
		return "", head, vendors.Licence{}, err
	}
	lid, err := idArg(args, "id", "licence")
	if err != nil {
		return "", head, vendors.Licence{}, err
	}
	if head, err = readVendor(ctx, s, vid); err != nil {
		return "", head, vendors.Licence{}, err
	}
	if !head.CanChangeLicences {
		return "", head, vendors.Licence{}, plainError("Only owners, admins and finance change BIS licences.")
	}
	i := slices.IndexFunc(head.Licences, func(l vendors.Licence) bool { return l.ID == lid })
	if i < 0 {
		return "", head, vendors.Licence{}, plainError("This vendor has no licence with this id; get_vendors one lists them.")
	}
	if _, err := versionOf(args, head.Licences[i].Version, "get_vendors one"); err != nil {
		return "", head, vendors.Licence{}, err
	}
	return vid, head, head.Licences[i], nil
}
