package publish

import (
	"strings"
	"testing"
)

func TestStatusMachineEveryPair(t *testing.T) {
	allowed := map[[2]string]string{
		{Draft, ActPublish}:      Active,
		{Active, ActPublish}:     Active,
		{Active, ActUnpublish}:   Draft,
		{Draft, ActArchive}:      Archived,
		{Active, ActArchive}:     Archived,
		{Archived, ActUnarchive}: Draft,
	}
	for _, from := range States() {
		for _, act := range Actions() {
			want, ok := allowed[[2]string{from, act}]
			got, gotOK := Next(from, act)
			if ok != gotOK || got != want {
				t.Errorf("%s + %s: got %q %v, want %q %v", from, act, got, gotOK, want, ok)
			}
		}
	}
	if _, ok := Next("deleted", ActPublish); ok {
		t.Error("an unknown state must be refused")
	}
}

func TestDiffTextNumberList(t *testing.T) {
	a := map[string]any{"name": "Hat", "description": "Old", "gst_rate_percent": float64(5), "extra": "ignored"}
	b := map[string]any{"name": "Hat", "description": "New", "gst_rate_percent": float64(12), "extra": "changed"}
	res := Diff(ProductFields, a, b)
	if len(res.Changes) != 2 || res.Changes[0].Field != "description" || res.Changes[1].Field != "gst_rate_percent" {
		t.Fatalf("changes: %+v", res.Changes)
	}
	if res.UnchangedCount != len(ProductFields)-2 {
		t.Errorf("unchanged %d", res.UnchangedCount)
	}
	if got := Diff(ProductFields, a, a); len(got.Changes) != 0 {
		t.Errorf("equal sides must give no changes, got %+v", got.Changes)
	}
}

func TestDiffEmptyEqualsMissing(t *testing.T) {
	a := map[string]any{"seo_title": "", "image_asset_ids": []any{}}
	b := map[string]any{}
	if got := Diff(ProductFields, a, b); len(got.Changes) != 0 {
		t.Errorf("empty and missing are the same, got %+v", got.Changes)
	}
}

func TestDiffImagesAddRemoveMove(t *testing.T) {
	a := map[string]any{"image_asset_ids": []any{"a", "b", "c"}, "image_alts": map[string]any{"a": "A", "b": "B", "c": "C"}}
	b := map[string]any{"image_asset_ids": []any{"c", "a", "d"}, "image_alts": map[string]any{"a": "A", "c": "C", "d": "D"}}
	res := Diff(ProductFields, a, b)
	if len(res.Changes) != 1 {
		t.Fatalf("changes: %+v", res.Changes)
	}
	im := res.Changes[0].Images
	if len(im.Added) != 1 || im.Added[0].AssetID != "d" || im.Added[0].AltText != "D" {
		t.Errorf("added %+v", im.Added)
	}
	if len(im.Removed) != 1 || im.Removed[0].AssetID != "b" || im.Removed[0].AltText != "B" {
		t.Errorf("removed %+v", im.Removed)
	}
	if len(im.Moved) != 2 {
		t.Errorf("moved %+v", im.Moved)
	}
}

func TestDiffListShowsNames(t *testing.T) {
	a := map[string]any{"product_ids": []any{"p1"}, "product_names": map[string]any{"p1": "Hat"}}
	b := map[string]any{"product_ids": []any{"p1", "p2"}, "product_names": map[string]any{"p1": "Hat", "p2": "Belt"}}
	res := Diff(CollectionFields, a, b)
	after := res.Changes[0].After.([]any)
	if len(after) != 2 || after[1] != "Belt" {
		t.Errorf("after %v", after)
	}
}

func TestDiffSingleImageAndBool(t *testing.T) {
	res := Diff(CollectionFields, map[string]any{"cover_asset_id": "x", "cover_alt": "X"}, map[string]any{"cover_asset_id": ""})
	if len(res.Changes) != 1 || len(res.Changes[0].Images.Removed) != 1 {
		t.Errorf("cover removal: %+v", res.Changes)
	}
	res = Diff(ProductFields, map[string]any{"uses_size": false}, map[string]any{"uses_size": true})
	if res.Changes[0].Before != "No" || res.Changes[0].After != "Yes" {
		t.Errorf("bool: %+v", res.Changes[0])
	}
}

func TestEncodeLimit(t *testing.T) {
	if _, err := Encode(map[string]any{"description": strings.Repeat("x", 70000)}); err == nil {
		t.Error("a snapshot over 64 KB must be refused")
	}
	if _, err := Encode(map[string]any{"description": "ok"}); err != nil {
		t.Error(err)
	}
}

func TestSubsetDropsUnknownKeys(t *testing.T) {
	got := Subset(ProductFields, map[string]any{"name": "x", "password": "y"})
	if _, ok := got["password"]; ok || got["name"] != "x" {
		t.Errorf("subset: %v", got)
	}
}

func TestDetailsShowAsPlainLinesInTheHistory(t *testing.T) {
	f := Field{Key: "details", Label: "Details", Kind: KindText, NamesKey: "details_text"}
	snap := map[string]any{"details": []any{map[string]any{"label": "Material", "value": "Wool felt"}}, "details_text": "Material: Wool felt"}
	if got := shown(f, snap); got != "Material: Wool felt" {
		t.Errorf("shown = %v", got)
	}
}
