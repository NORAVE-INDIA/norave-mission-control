package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Photos (Phase 18, F2c): the media library through the Media screen's own routes. A photo comes in the way the
// screen sends one: Mission Control hands out a signed upload address, the file goes straight to storage, and
// finish_upload checks it and makes its sizes (the same pattern as Velocity's attachments). A very small photo may
// come inline as base64 instead, for apps that cannot send a file.

// maxInlinePhoto keeps an inline photo, as base64 inside the JSON of one MCP call, under the 1 MB request limit (its
// schema allows a little more text for a data: address prefix).
const maxInlinePhoto = 700 << 10

// inlineBytes reads data_base64 (or a data: address, as some apps write it) as the file's bytes. One too large is
// refused before it is decoded; what names it in the refusal ("photo", "bill").
func inlineBytes(inline, what string) ([]byte, error) {
	if _, after, ok := strings.Cut(inline, ";base64,"); ok {
		inline = after
	}
	tooLarge := plainError("This " + what + " is too large to send inline. Leave out data_base64 to get an upload address for it.")
	// DecodedLen is at most 2 bytes over the real size, so this never refuses a file within the limit.
	if base64.StdEncoding.DecodedLen(len(inline)) > maxInlinePhoto+2 {
		return nil, tooLarge
	}
	data, err := base64.StdEncoding.DecodeString(inline)
	if err != nil {
		return nil, plainError("data_base64 is not valid base64.")
	}
	if len(data) > maxInlinePhoto {
		return nil, tooLarge
	}
	return data, nil
}

var mediaIDInput = text("The photo's id, from get_media.", 36)

var getMediaCard = Card{
	Name: "get_media", Title: "Find photos", Part: "Photos", Kind: Read, Perm: auth.PermMediaView,
	Does:    "Lists the photos in the media library, newest first, or reads one photo in full: its alt text, crops, sizes and where it is used.",
	When:    "Use it to find a photo's id for products, looks and the clothing rail. trash true lists deleted photos, which restore_deleted brings back.",
	Returns: "a page of photos (24 by default) and the total, or with id one photo and the places it is used.",
	Screen:  "Media.",
	Input: object(nil, map[string]any{
		"id":    text("One photo's id, to read it in full.", 36),
		"q":     text("Words to search for in the alt text or file name.", 100),
		"trash": map[string]any{"type": "boolean", "description": "true lists deleted photos."},
		"sort":  map[string]any{"type": "string", "enum": []string{"newest", "oldest", "name"}, "description": "Order of the list."},
		"page":  map[string]any{"type": "integer", "minimum": 1, "description": "Page number, from 1."},
		"size":  map[string]any{"type": "integer", "enum": []int{24, 48, 96}, "description": "Photos per page."},
	}),
	Covers: []string{"GET /media", "GET /media/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if argString(args, "id") != "" {
			id, err := idArg(args, "id", "photo")
			if err != nil {
				return nil, err
			}
			return s.get(ctx, "/media/"+id, nil)
		}
		q := url.Values{}
		for _, k := range []string{"q", "sort"} {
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
		return s.get(ctx, "/media", q)
	},
}

var uploadPhotoCard = Card{
	Name: "upload_photo", Title: "Upload a photo", Part: "Photos", Kind: Direct, Perm: auth.PermMediaManage,
	Does: "Starts adding a photo to the media library, or a 3D model to a piece on the clothing rail: gives a signed address to send the file to, or takes a very small photo inline.",
	When: "Send filename, content_type and size_bytes (the file's exact size). Then send the file's bytes with an HTTP PUT to upload_url, with exactly the headers given, within 5 minutes, for example " +
		"curl -T photo.png -H 'Content-Type: image/png' '<upload_url>' (add every header given). Then call finish_upload with the id and alt text. " +
		"An app that cannot send a file may put a photo of under 700 KB in data_base64 with alt_text; it is finished at once. " +
		"rail_model_product_id with size_bytes starts a 3D model (.glb) for that piece on the clothing rail; after the PUT, update_clothing_rail action model takes its upload_id.",
	Returns: "the upload's id (upload_id for a 3D model), upload_url, headers and when it runs out; inline, the finished photo.",
	Rules:   "Photos are JPEG, PNG or WebP, 15 MB at most. Clothing rail pictures and look photos are cut-outs with a see-through background (PNG). alt_text says what is in the photo for someone who cannot see it; run check_words on it.",
	Next:    "PUT the file, then finish_upload.",
	Screen:  "Media, Upload; for a 3D model, Trending, Clothing rail, the piece, 3D model.",
	Input: object(nil, map[string]any{
		"filename":              text("The file's name, for example rider-front.png.", 255),
		"content_type":          map[string]any{"type": "string", "enum": []string{"image/jpeg", "image/png", "image/webp"}, "description": "The photo's type."},
		"size_bytes":            map[string]any{"type": "integer", "minimum": 1, "description": "The file's exact size in bytes; storage refuses any other size."},
		"data_base64":           map[string]any{"type": "string", "maxLength": maxInlinePhoto/3*4 + 64, "description": "Only for a photo under 700 KB from an app that cannot send a file: its bytes in base64."},
		"alt_text":              text("With data_base64: what is in the photo, for someone who cannot see it.", 300),
		"rail_model_product_id": text("To start a 3D model instead: the piece on the clothing rail.", 36),
	}),
	Covers: []string{"POST /media/uploads", "POST /media/{id}/confirm", "POST /clothing-rail/products/{id}/model/upload"},
	Run:    uploadPhoto,
}

func uploadPhoto(ctx context.Context, s *Server, args map[string]any) (any, error) {
	size, sized := intArg(args, "size_bytes")
	if argString(args, "rail_model_product_id") != "" {
		id, err := idArg(args, "rail_model_product_id", "product")
		if err != nil {
			return nil, err
		}
		if !sized {
			return nil, plainError("Send size_bytes, the 3D model file's exact size.")
		}
		return s.call(ctx, http.MethodPost, "/clothing-rail/products/"+id+"/model/upload", nil, map[string]any{"size_bytes": size})
	}
	announce := map[string]any{"filename": argString(args, "filename"), "content_type": argString(args, "content_type"), "size_bytes": size}
	inline := argString(args, "data_base64")
	if inline == "" {
		if !sized {
			return nil, plainError("Send size_bytes, the file's exact size.")
		}
		return s.call(ctx, http.MethodPost, "/media/uploads", nil, announce)
	}
	data, err := inlineBytes(inline, "photo")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(argString(args, "alt_text")) == "" {
		return nil, plainError("Send alt_text with an inline photo: what is in it, for someone who cannot see it.")
	}
	announce["size_bytes"] = len(data)
	raw, err := s.call(ctx, http.MethodPost, "/media/uploads", nil, announce)
	if err != nil {
		return nil, err
	}
	var t struct {
		ID        string            `json:"id"`
		UploadURL string            `json:"upload_url"`
		Headers   map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	if err := s.putFile(ctx, t.UploadURL, t.Headers, data); err != nil {
		// Drop the upload, so a retry while storage is down never fills the person's 20 waiting uploads.
		_, _ = s.call(ctx, http.MethodDelete, "/media/uploads/"+t.ID, nil, nil)
		return nil, err
	}
	return s.call(ctx, http.MethodPost, "/media/"+t.ID+"/confirm", nil, map[string]any{"alt_text": argString(args, "alt_text")})
}

// putFile sends an inline photo to the signed address Mission Control just gave, as the screen's browser would.
func (s *Server) putFile(ctx context.Context, to string, headers map[string]string, data []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, to, bytes.NewReader(data))
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := s.Upload.Do(req)
	if err != nil {
		return fmt.Errorf("mcp: send inline photo: %w", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("mcp: send inline photo: storage answered %d", res.StatusCode)
	}
	return nil
}

var finishUploadCard = Card{
	Name: "finish_upload", Title: "Finish an upload", Part: "Photos", Kind: Direct, Perm: auth.PermMediaManage,
	Does:    "Finishes a photo sent to its upload address: checks it, makes its sizes and adds it to the media library with its alt text. cancel true drops an upload not wanted.",
	When:    "After upload_photo and the PUT. A refused photo says why; upload it again once fixed.",
	Returns: "the photo as it now stands in the library, with its id for products, looks and the clothing rail.",
	Rules:   "alt_text says what is in the photo for someone who cannot see it, in plain words; run check_words on it first.",
	Screen:  "Media, Upload.",
	Input: object([]string{"id"}, map[string]any{
		"id":       text("The upload's id, from upload_photo.", 36),
		"alt_text": text("What is in the photo, for someone who cannot see it.", 300),
		"cancel":   map[string]any{"type": "boolean", "description": "true drops the upload instead."},
	}),
	Covers: []string{"POST /media/{id}/confirm", "DELETE /media/uploads/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "upload")
		if err != nil {
			return nil, err
		}
		if c, _ := args["cancel"].(bool); c {
			return done(s.call(ctx, http.MethodDelete, "/media/uploads/"+id, nil, nil))
		}
		return s.call(ctx, http.MethodPost, "/media/"+id+"/confirm", nil, map[string]any{"alt_text": argString(args, "alt_text")})
	},
}

// photoName reads a photo's file name for a preview.
func photoName(ctx context.Context, s *Server, id string) (string, error) {
	return recordName(ctx, s, verbKind{path: "/media/"}, id)
}

var cropShape = map[string]any{"type": []string{"object", "null"}, "properties": map[string]any{
	"x": map[string]any{"type": "number", "minimum": 0, "maximum": 1}, "y": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
	"w": map[string]any{"type": "number", "minimum": 0, "maximum": 1}, "h": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
}}

var updateMediaCard = Card{
	Name: "update_media", Title: "Change a photo", Part: "Photos", Kind: Confirm, Everyday: true, Perm: auth.PermMediaManage,
	Does:    "Changes a photo's alt text or its crops (the square, 4:5 and wide shapes the store uses), everywhere the photo is used.",
	When:    "Read it with get_media id first. A crop is x, y, w and h as fractions of the photo from 0 to 1, keeping its shape in the photo's pixels (w times the width to h times the height is 1:1, 4:5 or 16:9; get_media gives the size); null puts that shape back to the centred crop. Shapes not sent stay.",
	Returns: "the photo as it now stands.",
	Rules:   "Run check_words on the alt text first.",
	Screen:  "Media, open the photo.",
	Input: object([]string{"id"}, map[string]any{
		"id":       mediaIDInput,
		"alt_text": text("What is in the photo, for someone who cannot see it.", 300),
		"crops": map[string]any{"type": "object", "description": "Shapes to change: 1x1, 4x5 or 16x9.", "additionalProperties": false,
			"properties": map[string]any{"1x1": cropShape, "4x5": cropShape, "16x9": cropShape}},
	}),
	Covers: []string{"GET /media/{id}", "PATCH /media/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, body, err := mediaChange(args)
		if err != nil {
			return "", err
		}
		name, err := photoName(ctx, s, id)
		if err != nil {
			return "", err
		}
		var parts []string
		if alt, ok := body["alt_text"]; ok {
			parts = append(parts, fmt.Sprintf("alt text to %q", alt))
		}
		if crops, ok := body["crops"].(map[string]any); ok {
			for _, r := range []string{"1x1", "4x5", "16x9"} {
				if _, ok := crops[r]; ok {
					parts = append(parts, "the "+r+" crop")
				}
			}
		}
		return "Change the photo " + name + ": " + strings.Join(parts, ", ") + ". It changes at once everywhere the photo is used.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, body, err := mediaChange(args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPatch, "/media/"+id, nil, body)
	},
}

// mediaChange is update_media's change, with only what the call sends.
func mediaChange(args map[string]any) (string, map[string]any, error) {
	id, err := idArg(args, "id", "photo")
	if err != nil {
		return "", nil, err
	}
	body := map[string]any{}
	if alt, ok := args["alt_text"].(string); ok {
		body["alt_text"] = alt
	}
	if crops, ok := args["crops"].(map[string]any); ok && len(crops) > 0 {
		body["crops"] = crops
	}
	if len(body) == 0 {
		return "", nil, plainError("Send alt_text, crops or both.")
	}
	return id, body, nil
}

var lookFitCard = Card{
	Name: "look_fit", Title: "Fit a photo to the look frame", Part: "Photos", Kind: Confirm, Everyday: true, Adds: true, Perm: auth.PermMediaManage,
	Does:    "Makes a look photo from a cut-out of the model: places the model on the tall see-through look frame, as a new photo in the library. The original stays as it is.",
	When:    "Before save_look, when a cut-out is not yet two wide by three tall. place is optional: height is the share of the frame the model fills, x and y its centre, each from 0 to 1; left out, the house place is used.",
	Returns: "the new fitted photo, whose id save_look takes.",
	Rules:   "The photo must be the model cut out on a see-through background (PNG).",
	Screen:  "Media, open the photo, Fit to the look frame.",
	Input: object([]string{"id"}, map[string]any{
		"id": mediaIDInput,
		"place": map[string]any{"type": "object", "description": "Where the model goes in the frame.", "properties": map[string]any{
			"height": map[string]any{"type": "number", "minimum": 0, "maximum": 1}, "x": map[string]any{"type": "number", "minimum": 0, "maximum": 1}, "y": map[string]any{"type": "number", "minimum": 0, "maximum": 1},
		}},
	}),
	Covers: []string{"GET /media/{id}", "GET /media/{id}/look-fit", "POST /media/{id}/look-fit"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, place, err := lookPlace(ctx, s, args)
		if err != nil {
			return "", err
		}
		name, err := photoName(ctx, s, id)
		if err != nil {
			return "", err
		}
		h, _ := place["height"].(float64)
		return fmt.Sprintf("Make a look photo from %s: the model fills %.0f%% of the frame's height. It is added to the media library as a new photo; the original stays.", name, h*100), nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, place, err := lookPlace(ctx, s, args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/media/"+id+"/look-fit", nil, map[string]any{"place": place})
	},
}

// lookPlace is the place sent, over the house place the frame reads for this photo (which also refuses a photo that
// cannot be fitted, with the reason).
func lookPlace(ctx context.Context, s *Server, args map[string]any) (string, map[string]any, error) {
	id, err := idArg(args, "id", "photo")
	if err != nil {
		return "", nil, err
	}
	raw, err := s.get(ctx, "/media/"+id+"/look-fit", nil)
	if err != nil {
		return "", nil, err
	}
	var fit struct {
		Place map[string]any `json:"place"`
	}
	if err := json.Unmarshal(raw, &fit); err != nil {
		return "", nil, err
	}
	if fit.Place == nil {
		fit.Place = map[string]any{}
	}
	if p, ok := args["place"].(map[string]any); ok {
		for _, k := range []string{"height", "x", "y"} {
			if v, ok := p[k].(float64); ok {
				fit.Place[k] = v
			}
		}
	}
	return id, fit.Place, nil
}
