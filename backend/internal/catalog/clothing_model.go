package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"unicode"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// A product on the clothing rail may hang as a real 3D model (S6g). The file itself is checked and stored by the
// media service; this saves which model a product uses, tells the store and keeps the audit trail.

// What a piece on the clothing rail shows on the store: its pictures (cut-outs, or its photo in a frame) or its
// 3D model. Never both.
const (
	showPictures = "pictures"
	showModel    = "model"
)

// RailModel is a piece's 3D model as the Trending page shows it.
type RailModel struct {
	Name   string `json:"name"`
	Credit string `json:"credit"`
	URL    string `json:"url"`
}

// Models checks and stores 3D model files. The media service does this; nil means storage is not set up.
type Models interface {
	CreateModelUpload(ctx context.Context, actor media.Actor, size int64) (media.ModelUpload, error)
	TakeModel(ctx context.Context, actor media.Actor, productID, uploadID string) (media.ModelFile, error)
	DropModel(ctx context.Context, key string)
}

// WithModels sets where 3D models are stored.
func (s *Service) WithModels(m Models) *Service {
	s.models = m
	return s
}

func noModels() error {
	return problem(http.StatusServiceUnavailable, "MEDIA_OFF", "3D models need media storage, which is not set up yet.")
}

func notOnClothingRail() error {
	return problem(http.StatusConflict, "NOT_ON_CLOTHING_RAIL", "Add the product to the clothing rail first, then give it its 3D model.")
}

func (s *Service) railModel(key, name *string, credit string) *RailModel {
	if key == nil || name == nil {
		return nil
	}
	return &RailModel{Name: *name, Credit: credit, URL: media.PublicURL(s.mediaBase, *key)}
}

// cleanModelName keeps the file's own name for people to recognise it; it is never used to build a key.
func cleanModelName(raw string) string {
	name := path.Base(strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"))
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, "")))
	if name == "." || name == "/" || name == "" {
		name = "3D model.glb"
	}
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	return name
}

// StartRailModel signs the link the browser uploads a product's 3D model to.
func (s *Service) StartRailModel(ctx context.Context, actor Actor, productID string, size int64) (media.ModelUpload, error) {
	if s.models == nil {
		return media.ModelUpload{}, noModels()
	}
	ids, err := s.q.ClothingRailIDs(ctx)
	if err != nil {
		return media.ModelUpload{}, err
	}
	if !contains(ids, strings.ToLower(productID)) {
		return media.ModelUpload{}, notOnClothingRail()
	}
	return s.models.CreateModelUpload(ctx, media.Actor{ID: actor.ID, Name: actor.Name}, size)
}

// SetRailModel gives a product on the clothing rail the 3D model just uploaded, or takes its model away when
// uploadID is empty. The old file is removed once the change is saved.
func (s *Service) SetRailModel(ctx context.Context, actor Actor, productID, uploadID, filename string) (*RailModel, error) {
	if s.models == nil {
		return nil, noModels()
	}
	var file media.ModelFile
	if uploadID != "" {
		f, err := s.models.TakeModel(ctx, media.Actor{ID: actor.ID, Name: actor.Name}, productID, uploadID)
		if err != nil {
			return nil, err
		}
		file = f
	}
	name := ""
	if file.Key != "" {
		name = cleanModelName(filename)
	}
	var oid, product, oldKey string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		p, err := lockProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		product = p.Name
		before, err := q.GetClothingRailModel(ctx, productID)
		if noRows(err) {
			return notOnClothingRail()
		}
		if err != nil {
			return err
		}
		oldKey = deref(before.ModelKey)
		if oldKey == file.Key {
			return nil
		}
		// A new model is what the store shows; without one the piece goes back to its pictures.
		params := dbq.UpdateClothingRailModelParams{ProductID: productID, ModelCredit: file.Credit, Show: showPictures, UpdatedByName: actor.Name}
		if file.Key != "" {
			params.ModelKey, params.ModelName, params.ModelBytes, params.Show = &file.Key, &name, &file.Bytes, showModel
		}
		if err := q.UpdateClothingRailModel(ctx, params); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionClothingRailModelSaved, audit.EntityProduct, productID,
			map[string]any{"name": product, "model": deref(before.ModelName)}, map[string]any{"name": product, "model": name})
	})
	if err != nil {
		if file.Key != "" && file.Key != oldKey {
			s.models.DropModel(ctx, file.Key)
		}
		return nil, err
	}
	if oid != "" {
		if oldKey != "" && oldKey != file.Key {
			s.models.DropModel(ctx, oldKey)
		}
		if file.Key != "" {
			slog.InfoContext(ctx, fmt.Sprintf("3D model of %s saved by %s", product, actor.Name), "file", name)
		} else {
			slog.InfoContext(ctx, fmt.Sprintf("3D model of %s taken away by %s", product, actor.Name))
		}
		s.dispatch(ctx, []string{oid})
	}
	if file.Key == "" {
		return nil, nil
	}
	return s.railModel(&file.Key, &name, file.Credit), nil
}

// SetRailShow picks whether a piece shows its pictures or its 3D model on the store. The model needs uploading
// first. Picking what is already shown changes nothing.
func (s *Service) SetRailShow(ctx context.Context, actor Actor, productID, show string) (string, error) {
	if show != showPictures && show != showModel {
		return "", fieldProblem("show", "Choose the pictures or the 3D model.")
	}
	var oid, product string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		p, err := lockProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		product = p.Name
		before, err := q.GetClothingRailModel(ctx, productID)
		if noRows(err) {
			return notOnClothingRail()
		}
		if err != nil {
			return err
		}
		if show == showModel && before.ModelKey == nil {
			return problem(http.StatusConflict, "NO_RAIL_MODEL", "Upload a 3D model first, then the store can show it.")
		}
		if before.Show == show {
			return nil
		}
		if err := q.SetClothingRailShow(ctx, dbq.SetClothingRailShowParams{ProductID: productID, Show: show, UpdatedByName: actor.Name}); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionClothingRailShowChanged, audit.EntityProduct, productID,
			map[string]any{"name": product, "show": before.Show}, map[string]any{"name": product, "show": show})
	})
	if err != nil {
		return "", err
	}
	if oid != "" {
		slog.InfoContext(ctx, fmt.Sprintf("%s now shows its %s on the clothing rail, switched by %s", product, map[string]string{showModel: "3D model", showPictures: "pictures"}[show], actor.Name))
		s.dispatch(ctx, []string{oid})
	}
	return show, nil
}
