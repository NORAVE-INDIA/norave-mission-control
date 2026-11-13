package process

import (
	"encoding/binary"
	"encoding/json"
	"testing"
)

// glb builds a binary glTF around doc, with a small BIN chunk.
func glb(t *testing.T, doc map[string]any) []byte {
	t.Helper()
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	bin := make([]byte, 8)
	total := 12 + 8 + len(js) + 8 + len(bin)
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, glbMagic)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(js)))
	out = binary.LittleEndian.AppendUint32(out, chunkJSON)
	out = append(out, js...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	return append(out, bin...)
}

func base() map[string]any {
	return map[string]any{
		"asset":   map[string]any{"version": "2.0", "extras": map[string]any{"author": "GlenR52 (https://sketchfab.com/GlenR52)", "license": "CC-BY-4.0 (http://creativecommons.org/licenses/by/4.0/)"}},
		"meshes":  []any{map[string]any{}},
		"buffers": []any{map[string]any{"byteLength": 8}},
		"images":  []any{map[string]any{"bufferView": 0, "mimeType": "image/png"}},
	}
}

func with(k string, v any) map[string]any {
	d := base()
	d[k] = v
	return d
}

func TestCheckModel(t *testing.T) {
	good := glb(t, base())
	wrongLength := append([]byte{}, good...)
	binary.LittleEndian.PutUint32(wrongLength[8:12], uint32(len(good)+4))
	v1 := append([]byte{}, good...)
	binary.LittleEndian.PutUint32(v1[4:8], 1)
	tests := []struct {
		name string
		data []byte
		want *Refusal
	}{
		{"self contained model", good, nil},
		{"a photo", []byte("\x89PNG\r\n\x1a\n0000000000000000"), ErrModelType},
		{"too short", []byte("glTF"), ErrModelType},
		{"too big", make([]byte, MaxModelBytes+1), ErrModelLarge},
		{"length lies", wrongLength, ErrModelBroken},
		{"glTF 1", v1, ErrModelBroken},
		{"cut short", good[:len(good)-4], ErrModelBroken},
		{"no meshes", glb(t, with("meshes", []any{})), ErrModelBroken},
		{"version 1 json", glb(t, with("asset", map[string]any{"version": "1.0"})), ErrModelBroken},
		{"buffer on the web", glb(t, with("buffers", []any{map[string]any{"uri": "https://x.test/a.bin"}})), ErrModelLinked},
		{"image beside it", glb(t, with("images", []any{map[string]any{"uri": "tex.png"}})), ErrModelLinked},
		{"image as data", glb(t, with("images", []any{map[string]any{"uri": "data:image/png;base64,AA"}})), ErrModelLinked},
		{"ktx2 texture", glb(t, with("images", []any{map[string]any{"bufferView": 0, "mimeType": "image/ktx2"}})), ErrModelSqueeze},
		{"draco", glb(t, with("extensionsRequired", []any{"KHR_draco_mesh_compression"})), ErrModelSqueeze},
		{"meshopt used", glb(t, with("extensionsUsed", []any{"EXT_meshopt_compression"})), ErrModelSqueeze},
		{"plain extension", glb(t, with("extensionsUsed", []any{"KHR_materials_sheen"})), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got := CheckModel(tt.data)
			if got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestModelCredit(t *testing.T) {
	info, ref := CheckModel(glb(t, base()))
	if ref != nil || info.Credit != "3D model by GlenR52, CC BY 4.0" {
		t.Fatalf("credit %q, %v", info.Credit, ref)
	}
	for _, c := range []struct{ a, l, want string }{
		{"", "", ""},
		{"Ann", "", "3D model by Ann"},
		{"", "CC0", ""},
		{"<b>Ann</b>\n", "CC-BY-4.0", "3D model by bAnn/b, CC BY 4.0"},
	} {
		if got := modelCredit(c.a, c.l); got != c.want {
			t.Errorf("modelCredit(%q, %q) = %q, want %q", c.a, c.l, got, c.want)
		}
	}
}
