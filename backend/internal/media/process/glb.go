package process

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"strings"
	"unicode"
)

// 3D models for the clothing rail (S6g). Only one kind is taken: a binary glTF (.glb) that carries everything
// inside the one file, so the store never fetches anything else when it draws it. The file is read by its own
// bytes, and the parts a browser would act on (outside links, extensions it cannot decode) are refused.

const (
	// MaxModelBytes is the largest 3D model taken: twelve of them still load quickly on a phone.
	MaxModelBytes = 8 * 1024 * 1024
	// ModelType is the content type a model is stored and served with.
	ModelType = "model/gltf-binary"

	maxModelJSON  = 4 * 1024 * 1024
	maxModelParts = 4096
	glbMagic      = 0x46546C67 // "glTF"
	chunkJSON     = 0x4E4F534A // "JSON"
)

// Plain words for the model refusals.
const (
	msgModelType    = "Choose a 3D model saved as GLB (one file). On Sketchfab, download the GLB version."
	msgModelLarge   = "This 3D model is too big for the store. Download the smaller version (1k textures)."
	msgModelBroken  = "This 3D model could not be read. Download it again as GLB."
	msgModelLinked  = "This 3D model needs other files to show. Download the GLB version, which has everything in one file."
	msgModelSqueeze = "This 3D model is packed in a way the store cannot open. Download it without compression."
)

// Model refusals.
var (
	ErrModelType    = &Refusal{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_TYPE", Message: msgModelType}
	ErrModelLarge   = &Refusal{Status: http.StatusRequestEntityTooLarge, Code: "FILE_TOO_LARGE", Message: msgModelLarge}
	ErrModelBroken  = &Refusal{Status: http.StatusUnprocessableEntity, Code: "INVALID_MODEL", Message: msgModelBroken}
	ErrModelLinked  = &Refusal{Status: http.StatusUnprocessableEntity, Code: "INVALID_MODEL", Message: msgModelLinked}
	ErrModelSqueeze = &Refusal{Status: http.StatusUnprocessableEntity, Code: "INVALID_MODEL", Message: msgModelSqueeze}
)

// allowedExtensions are the glTF extensions three.js reads with no extra decoder.
var allowedExtensions = map[string]bool{
	"KHR_materials_emissive_strength": true, "KHR_materials_clearcoat": true, "KHR_materials_sheen": true,
	"KHR_materials_specular": true, "KHR_materials_ior": true, "KHR_materials_transmission": true,
	"KHR_materials_volume": true, "KHR_materials_unlit": true, "KHR_texture_transform": true,
	"KHR_mesh_quantization": true, "KHR_materials_pbrSpecularGlossiness": true,
}

var modelImageTypes = map[string]bool{"image/png": true, "image/jpeg": true}

// ModelInfo is what CheckModel learned about an acceptable model.
type ModelInfo struct {
	// Credit names the maker and licence written inside the file (Sketchfab writes these), for example
	// "3D model by GlenR52, CC BY 4.0". Empty when the file says nothing.
	Credit string
}

type gltfDoc struct {
	Asset struct {
		Version string `json:"version"`
		Extras  struct {
			Author  string `json:"author"`
			License string `json:"license"`
		} `json:"extras"`
	} `json:"asset"`
	ExtensionsUsed     []string          `json:"extensionsUsed"`
	ExtensionsRequired []string          `json:"extensionsRequired"`
	Buffers            []gltfRef         `json:"buffers"`
	Images             []gltfRef         `json:"images"`
	Meshes             []json.RawMessage `json:"meshes"`
	Nodes              []json.RawMessage `json:"nodes"`
	Accessors          []json.RawMessage `json:"accessors"`
}

type gltfRef struct {
	URI        *string `json:"uri"`
	MimeType   string  `json:"mimeType"`
	BufferView *int    `json:"bufferView"`
}

// CheckModel checks data is a self-contained binary glTF 2.0 the store can draw.
func CheckModel(data []byte) (ModelInfo, *Refusal) {
	if len(data) > MaxModelBytes {
		return ModelInfo{}, ErrModelLarge
	}
	if len(data) < 20 || binary.LittleEndian.Uint32(data[0:4]) != glbMagic {
		return ModelInfo{}, ErrModelType
	}
	if binary.LittleEndian.Uint32(data[4:8]) != 2 || uint64(binary.LittleEndian.Uint32(data[8:12])) != uint64(len(data)) {
		return ModelInfo{}, ErrModelBroken
	}
	// The first chunk is the JSON that describes the model; the chunks after it hold its bytes.
	size := uint64(binary.LittleEndian.Uint32(data[12:16]))
	if binary.LittleEndian.Uint32(data[16:20]) != chunkJSON || size > maxModelJSON || 20+size > uint64(len(data)) {
		return ModelInfo{}, ErrModelBroken
	}
	for off := 20 + size; off < uint64(len(data)); {
		if uint64(len(data))-off < 8 {
			return ModelInfo{}, ErrModelBroken
		}
		off += 8 + uint64(binary.LittleEndian.Uint32(data[off:off+4]))
		if off > uint64(len(data)) {
			return ModelInfo{}, ErrModelBroken
		}
	}
	var g gltfDoc
	if err := json.NewDecoder(bytes.NewReader(data[20 : 20+size])).Decode(&g); err != nil || g.Asset.Version != "2.0" {
		return ModelInfo{}, ErrModelBroken
	}
	if len(g.Meshes) == 0 || len(g.Meshes) > maxModelParts || len(g.Nodes) > maxModelParts || len(g.Accessors) > maxModelParts*8 {
		return ModelInfo{}, ErrModelBroken
	}
	for _, b := range g.Buffers {
		if b.URI != nil {
			return ModelInfo{}, ErrModelLinked
		}
	}
	for _, im := range g.Images {
		if im.URI != nil || im.BufferView == nil {
			return ModelInfo{}, ErrModelLinked
		}
		if !modelImageTypes[im.MimeType] {
			return ModelInfo{}, ErrModelSqueeze
		}
	}
	for _, list := range [][]string{g.ExtensionsRequired, g.ExtensionsUsed} {
		for _, e := range list {
			if !allowedExtensions[e] {
				return ModelInfo{}, ErrModelSqueeze
			}
		}
	}
	return ModelInfo{Credit: modelCredit(g.Asset.Extras.Author, g.Asset.Extras.License)}, nil
}

// modelCredit turns Sketchfab's "GlenR52 (https://…)" and "CC-BY-4.0 (http://…)" into
// "3D model by GlenR52, CC BY 4.0".
func modelCredit(author, license string) string {
	clean := func(s string, max int) string {
		if i := strings.Index(s, " ("); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || r == '<' || r == '>' {
				return -1
			}
			return r
		}, strings.ToValidUTF8(s, "")))
		if r := []rune(s); len(r) > max {
			s = string(r[:max])
		}
		return s
	}
	author = clean(author, 60)
	license = strings.ReplaceAll(clean(license, 40), "-", " ")
	switch {
	case author != "" && license != "":
		return "3D model by " + author + ", " + license
	case author != "":
		return "3D model by " + author
	}
	return ""
}
