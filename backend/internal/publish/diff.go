package publish

import (
	"encoding/json"
	"fmt"
	"slices"
)

// ImageRef is one picture in a change.
type ImageRef struct {
	AssetID  string `json:"asset_id"`
	AltText  string `json:"alt_text"`
	ThumbURL string `json:"thumb_url,omitempty"`
}

// ImageChange says which pictures were added, removed or moved. The screen adds the thumbnails.
type ImageChange struct {
	Added   []ImageRef `json:"added"`
	Removed []ImageRef `json:"removed"`
	Moved   []ImageRef `json:"moved"`
}

// Change is one field that differs between two sides.
type Change struct {
	Field  string       `json:"field"`
	Label  string       `json:"label"`
	Kind   string       `json:"kind"`
	Before any          `json:"before"`
	After  any          `json:"after"`
	Images *ImageChange `json:"images,omitempty"`
}

// Result is the answer of a diff: the changes in table order and how many fields were the same.
type Result struct {
	Changes        []Change `json:"changes"`
	UnchangedCount int      `json:"unchanged_count"`
}

// Diff compares two snapshots field by field over the table. Keys that are not in the table are ignored, and
// an empty text, an empty list and a missing value count as the same.
func Diff(fields []Field, a, b map[string]any) Result {
	res := Result{Changes: []Change{}}
	for _, f := range fields {
		va, vb := shown(f, a), shown(f, b)
		if same(va, vb) {
			res.UnchangedCount++
			continue
		}
		c := Change{Field: f.Key, Label: f.Label, Kind: f.Kind, Before: va, After: vb}
		if f.Kind == KindImage {
			c.Images = imageChange(f, a, b)
		}
		res.Changes = append(res.Changes, c)
	}
	return res
}

// shown is the value of a field as the screen shows it: yes or no for a switch, names for a list of ids.
func shown(f Field, snap map[string]any) any {
	v := snap[f.Key]
	switch t := v.(type) {
	case string:
		// A text that is really an id (the sub brand) shows the plain name kept next to it in the snapshot.
		if f.Kind == KindText && f.NamesKey != "" {
			if n, ok := snap[f.NamesKey].(string); ok && n != "" {
				return n
			}
		}
	case bool:
		if t {
			return "Yes"
		}
		return "No"
	case []any:
		// A list kept as one text field (product details and questions) shows its plain lines.
		if f.Kind == KindText && f.NamesKey != "" {
			if n, ok := snap[f.NamesKey].(string); ok {
				return n
			}
		}
		if f.Kind == KindList && f.NamesKey != "" {
			names, _ := snap[f.NamesKey].(map[string]any)
			out := make([]any, 0, len(t))
			for _, id := range t {
				s, _ := id.(string)
				if n, ok := names[s].(string); ok && n != "" {
					out = append(out, n)
				} else {
					out = append(out, id)
				}
			}
			return out
		}
	}
	return v
}

func empty(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case []any:
		return len(t) == 0
	case []string:
		return len(t) == 0
	}
	return false
}

func same(x, y any) bool {
	if empty(x) && empty(y) {
		return true
	}
	bx, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return string(bx) == string(by)
}

// ids reads an image field as a list of asset ids (a single picture is a list of one).
func ids(v any) []string {
	switch t := v.(type) {
	case string:
		if t != "" {
			return []string{t}
		}
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func altOf(f Field, snap map[string]any, id string) string {
	switch t := snap[f.AltKey].(type) {
	case string:
		return t
	case map[string]any:
		s, _ := t[id].(string)
		return s
	}
	return ""
}

func imageChange(f Field, a, b map[string]any) *ImageChange {
	before, after := ids(a[f.Key]), ids(b[f.Key])
	ch := &ImageChange{Added: []ImageRef{}, Removed: []ImageRef{}, Moved: []ImageRef{}}
	for _, id := range after {
		if !slices.Contains(before, id) {
			ch.Added = append(ch.Added, ImageRef{AssetID: id, AltText: altOf(f, b, id)})
		}
	}
	for _, id := range before {
		if !slices.Contains(after, id) {
			ch.Removed = append(ch.Removed, ImageRef{AssetID: id, AltText: altOf(f, a, id)})
		}
	}
	// Among the pictures both sides have, one that is at a different place counts as moved.
	var keptBefore, keptAfter []string
	for _, id := range before {
		if slices.Contains(after, id) {
			keptBefore = append(keptBefore, id)
		}
	}
	for _, id := range after {
		if slices.Contains(before, id) {
			keptAfter = append(keptAfter, id)
		}
	}
	for i, id := range keptAfter {
		if keptBefore[i] != id {
			ch.Moved = append(ch.Moved, ImageRef{AssetID: id, AltText: altOf(f, b, id)})
		}
	}
	return ch
}

// MaxSnapshotBytes is the largest snapshot a version may hold.
const MaxSnapshotBytes = 64 * 1024

// ErrSnapshotTooLarge is returned by Encode for a snapshot over the limit.
var ErrSnapshotTooLarge = fmt.Errorf("snapshot is over %d bytes", MaxSnapshotBytes)

// Encode turns a snapshot into JSON and refuses one that is too large.
func Encode(snap map[string]any) ([]byte, error) {
	raw, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	if len(raw) > MaxSnapshotBytes {
		return nil, ErrSnapshotTooLarge
	}
	return raw, nil
}

// Decode reads a stored snapshot.
func Decode(raw []byte) (map[string]any, error) {
	out := map[string]any{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Subset keeps only the keys of the table (plus nothing else), so a diff, a restore and a stored working copy
// never carry a stray key.
func Subset(fields []Field, snap map[string]any) map[string]any {
	out := map[string]any{}
	for _, f := range fields {
		if v, ok := snap[f.Key]; ok {
			out[f.Key] = v
		}
	}
	return out
}
