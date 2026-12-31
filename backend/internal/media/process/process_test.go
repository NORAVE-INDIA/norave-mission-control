package process

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"testing"

	"github.com/gen2brain/webp"
)

// gradient is a test picture whose left half is red and right half is blue.
func halves(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{B: 255, A: 255})
			}
		}
	}
	return img
}

func mustJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func mustPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func mustWebP(t *testing.T, img image.Image) []byte {
	t.Helper()
	data, err := EncodeWebP(img)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

const gpsMarker = "NORAVE-CAMERA-MARKER"

// exifSegment builds a JPEG APP1 block that carries an orientation, a camera
// make and a GPS latitude, all little endian.
func exifSegment(orientation uint16) []byte {
	le := binary.LittleEndian
	var tiff bytes.Buffer
	tiff.WriteString("II")
	_ = binary.Write(&tiff, le, uint16(42))
	_ = binary.Write(&tiff, le, uint32(8))
	make0 := append([]byte(gpsMarker), 0)
	makeOffset := uint32(8 + 2 + 3*12 + 4)
	gpsOffset := (makeOffset + uint32(len(make0)) + 1) &^ 1
	entry := func(tag, typ uint16, count, value uint32) {
		_ = binary.Write(&tiff, le, tag)
		_ = binary.Write(&tiff, le, typ)
		_ = binary.Write(&tiff, le, count)
		_ = binary.Write(&tiff, le, value)
	}
	_ = binary.Write(&tiff, le, uint16(3))
	entry(0x010F, 2, uint32(len(make0)), makeOffset)
	entry(0x0112, 3, 1, uint32(orientation))
	entry(0x8825, 4, 1, gpsOffset)
	_ = binary.Write(&tiff, le, uint32(0))
	tiff.Write(make0)
	for uint32(tiff.Len()) < gpsOffset {
		tiff.WriteByte(0)
	}
	latOffset := gpsOffset + 2 + 2*12 + 4
	_ = binary.Write(&tiff, le, uint16(2))
	entry(0x0001, 2, 2, uint32('N'))
	entry(0x0002, 5, 3, latOffset)
	_ = binary.Write(&tiff, le, uint32(0))
	for _, deg := range []uint32{30, 45, 12} {
		_ = binary.Write(&tiff, le, deg)
		_ = binary.Write(&tiff, le, uint32(1))
	}
	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	seg := []byte{0xFF, 0xE1}
	seg = binary.BigEndian.AppendUint16(seg, uint16(len(payload)+2))
	return append(seg, payload...)
}

func withExif(jpegData []byte, orientation uint16) []byte {
	out := append([]byte{}, jpegData[:2]...)
	out = append(out, exifSegment(orientation)...)
	return append(out, jpegData[2:]...)
}

func TestInspectAcceptsRealImages(t *testing.T) {
	pic := halves(64, 48)
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"jpeg", mustJPEG(t, pic), "image/jpeg"},
		{"png", mustPNG(t, pic), "image/png"},
		{"webp", mustWebP(t, pic), "image/webp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info, ref := Inspect(tc.data)
			if ref != nil {
				t.Fatalf("refused: %v", ref)
			}
			if info.ContentType != tc.want || info.Width != 64 || info.Height != 48 {
				t.Fatalf("info = %+v", info)
			}
		})
	}
}

func TestInspectRefusesEverythingElse(t *testing.T) {
	var gifBuf bytes.Buffer
	_ = gif.Encode(&gifBuf, halves(8, 8), nil)
	exe := append([]byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00\x00\x00\xff\xff\x00\x00"), make([]byte, 1024)...)
	exe[0x3c] = 0x80
	copy(exe[0x80:], "PE\x00\x00")
	heic := []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic\x00\x00\x00\x00\x00\x00\x00\x00")
	cases := []struct {
		name string
		data []byte
		msg  string
	}{
		{"svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><script>alert(1)</script></svg>`), msgUnsupport},
		{"html", []byte("<!DOCTYPE html><html><body><script>alert(1)</script></body></html>"), msgUnsupport},
		{"exe renamed to jpg", exe, msgUnsupport},
		{"gif", gifBuf.Bytes(), msgUnsupport},
		{"pdf", []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"), msgUnsupport},
		{"empty", nil, msgUnsupport},
		{"heic", heic, msgHEIC},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ref := Inspect(tc.data)
			if ref == nil {
				t.Fatal("must be refused")
			}
			if ref.Status != http.StatusUnsupportedMediaType || ref.Code != "UNSUPPORTED_TYPE" || ref.Message != tc.msg {
				t.Fatalf("refusal = %+v", ref)
			}
		})
	}
}

func TestInspectRefusesTruncatedImage(t *testing.T) {
	data := mustJPEG(t, halves(64, 48))[:30]
	if _, ref := Inspect(data); ref == nil || ref.Code != "INVALID_IMAGE" || ref.Status != http.StatusUnprocessableEntity {
		t.Fatalf("a cut off jpeg must be INVALID_IMAGE, got %+v", ref)
	}
}

func TestInspectSizeLimit(t *testing.T) {
	big := make([]byte, MaxBytes+1)
	if _, ref := Inspect(big); ref == nil || ref.Status != http.StatusRequestEntityTooLarge || ref.Code != "FILE_TOO_LARGE" || ref.Message != "Images can be at most 15 MB." {
		t.Fatalf("over 15 MB = %+v", ref)
	}
	if MaxBytes != 15_728_640 {
		t.Fatalf("MaxBytes = %d", MaxBytes)
	}
}

// pngWithSize rewrites the header of a real PNG so it claims w by h pixels.
func pngWithSize(t *testing.T, w, h uint32) []byte {
	t.Helper()
	data := mustPNG(t, halves(4, 4))
	// signature (8) + length (4) + "IHDR" (4), then width and height, then the CRC.
	binary.BigEndian.PutUint32(data[16:], w)
	binary.BigEndian.PutUint32(data[20:], h)
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func TestInspectDecompressionGuard(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h uint32
		ok   bool
	}{
		{"exactly 40 megapixels", 8000, 5000, true},
		{"over 40 megapixels", 8001, 5000, false},
		{"side at the limit", 12000, 100, true},
		{"side over the limit", 12001, 10, false},
		{"huge both ways", 60000, 60000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info, ref := Inspect(pngWithSize(t, tc.w, tc.h))
			if tc.ok {
				if ref != nil || info.Width != int(tc.w) {
					t.Fatalf("must pass: %+v %v", info, ref)
				}
				return
			}
			if ref == nil || ref.Status != http.StatusUnprocessableEntity || ref.Code != "IMAGE_TOO_LARGE" {
				t.Fatalf("must be IMAGE_TOO_LARGE, got %+v", ref)
			}
		})
	}
}

func TestOrientationAppliedAndMetadataGone(t *testing.T) {
	src := withExif(mustJPEG(t, halves(64, 32)), 6)
	if !bytes.Contains(src, []byte(gpsMarker)) || !bytes.Contains(src, []byte("Exif")) {
		t.Fatal("the fixture must carry EXIF and the camera marker")
	}
	info, ref := Inspect(src)
	if ref != nil || info.ContentType != "image/jpeg" {
		t.Fatalf("inspect: %+v %v", info, ref)
	}
	img, err := Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 64 {
		t.Fatalf("orientation 6 must turn 64x32 into 32x64, got %dx%d", b.Dx(), b.Dy())
	}
	// Rotated a quarter turn clockwise, the red left half is now the top.
	top, bottom := color.NRGBAModel.Convert(img.At(16, 5)).(color.NRGBA), color.NRGBAModel.Convert(img.At(16, 58)).(color.NRGBA)
	if top.R < 200 || top.B > 60 || bottom.B < 200 || bottom.R > 60 {
		t.Fatalf("top %v bottom %v: the picture was not turned upright", top, bottom)
	}

	vs, err := Variants(context.Background(), img, nil)
	if err != nil {
		t.Fatal(err)
	}
	share, _, _, err := ShareJPEG(img)
	if err != nil {
		t.Fatal(err)
	}
	all := [][]byte{share}
	for _, v := range vs {
		all = append(all, v.Data)
	}
	for i, data := range all {
		for _, needle := range []string{gpsMarker, "Exif", "EXIF", "GPS"} {
			if bytes.Contains(data, []byte(needle)) {
				t.Errorf("output %d still contains %q", i, needle)
			}
		}
	}
	for _, v := range vs {
		if _, err := webp.DecodeExif(bytes.NewReader(v.Data)); !errors.Is(err, webp.ErrNoExif) {
			t.Fatalf("webp variant %s/%d must have no EXIF chunk, got %v", v.Ratio, v.Width, err)
		}
	}
}

func variantWidths(vs []Variant, ratio string) []int {
	var out []int
	for _, v := range vs {
		if v.Ratio == ratio {
			out = append(out, v.Width)
		}
	}
	return out
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestVariantsNeverUpscale(t *testing.T) {
	for _, tc := range []struct {
		name   string
		w, h   int
		orig   []int
		square []int
	}{
		{"small keeps one", 100, 100, []int{100}, []int{100}},
		{"500 by 400", 500, 400, []int{320, 500}, []int{320, 400}},
		{"1000 by 700 is hardly wider than its last step", 1000, 700, []int{320, 640, 960}, []int{320, 640}},
		{"1672 by 941 keeps its own width", 1672, 941, []int{320, 640, 960, 1280, 1672}, []int{320, 640, 941}},
		{"2000 by 1400", 2000, 1400, []int{320, 640, 960, 1280, 1920}, []int{320, 640, 960, 1280}},
		{"2600 by 3250 keeps its largest copy", 2600, 3250, []int{320, 640, 960, 1280, 1920, 2560}, []int{320, 640, 960, 1280, 1920, 2560}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vs, err := Variants(context.Background(), halves(tc.w, tc.h), nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := variantWidths(vs, "orig"); !equalInts(got, tc.orig) {
				t.Errorf("orig widths = %v, want %v", got, tc.orig)
			}
			if got := variantWidths(vs, "1x1"); !equalInts(got, tc.square) {
				t.Errorf("1x1 widths = %v, want %v", got, tc.square)
			}
			for _, v := range vs {
				if v.Width > tc.w || v.Width > Widths[len(Widths)-1] || len(v.Data) == 0 {
					t.Errorf("variant %s/%d is wrong (source %d wide)", v.Ratio, v.Width, tc.w)
				}
			}
			for _, r := range Ratios {
				if len(variantWidths(vs, r.Name)) == 0 {
					t.Errorf("ratio %s has no variant", r.Name)
				}
			}
		})
	}
}

func TestVariantShapesFollowTheRatio(t *testing.T) {
	vs, err := Variants(context.Background(), halves(1000, 500), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.Width != 320 && v.Width != 640 {
			continue
		}
		var want float64
		switch v.Ratio {
		case "orig":
			want = 2
		case "1x1":
			want = 1
		case "4x5":
			want = 0.8
		case "16x9":
			want = 16.0 / 9.0
		}
		got := float64(v.Width) / float64(v.Height)
		if got < want*0.99 || got > want*1.01 {
			t.Errorf("%s/%d is %dx%d, ratio %.3f, want %.3f", v.Ratio, v.Width, v.Width, v.Height, got, want)
		}
		img, _, err := image.Decode(bytes.NewReader(v.Data))
		if err != nil || img.Bounds().Dx() != v.Width || img.Bounds().Dy() != v.Height {
			t.Errorf("%s/%d does not decode to its size: %v", v.Ratio, v.Width, err)
		}
	}
}

func TestCropIsUsed(t *testing.T) {
	// Crop the right (blue) half as a square: every 1x1 picture must be blue.
	crops := map[string]Crop{"1x1": {X: 0.5, Y: 0, W: 0.5, H: 1}}
	if msg := ValidateCrop("1x1", crops["1x1"], 1000, 500); msg != "" {
		t.Fatal(msg)
	}
	vs, err := Variants(context.Background(), halves(1000, 500), crops)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.Ratio != "1x1" {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(v.Data))
		if err != nil {
			t.Fatal(err)
		}
		c := color.NRGBAModel.Convert(img.At(v.Width/2, v.Height/2)).(color.NRGBA)
		if c.B < 200 || c.R > 60 {
			t.Errorf("1x1/%d centre is %v, want blue", v.Width, c)
		}
	}
}

func TestValidateCrop(t *testing.T) {
	cases := []struct {
		name  string
		ratio string
		c     Crop
		w, h  int
		ok    bool
	}{
		{"square in a landscape", "1x1", Crop{0.25, 0, 0.5, 1}, 2000, 1000, true},
		{"within 1 percent", "1x1", Crop{0.25, 0, 0.504, 1}, 2000, 1000, true},
		{"2 percent off", "1x1", Crop{0.25, 0, 0.51, 1}, 2000, 1000, false},
		{"wide 16 by 9", "16x9", Crop{0, 0, 1, 1}, 1600, 900, true},
		{"portrait 4 by 5", "4x5", Crop{0.1, 0.1, 0.4, 0.5}, 1000, 1000, true},
		{"outside to the right", "1x1", Crop{0.6, 0, 0.5, 1}, 2000, 1000, false},
		{"negative", "1x1", Crop{-0.1, 0, 0.5, 1}, 2000, 1000, false},
		{"empty", "1x1", Crop{0, 0, 0, 0}, 2000, 1000, false},
		{"not a number", "1x1", Crop{0, 0, nan(), 1}, 2000, 1000, false},
		{"orig cannot be cropped", "orig", Crop{0, 0, 1, 1}, 2000, 1000, false},
		{"unknown shape", "3x2", Crop{0, 0, 1, 1}, 2000, 1000, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := ValidateCrop(tc.ratio, tc.c, tc.w, tc.h)
			if (msg == "") != tc.ok {
				t.Fatalf("ValidateCrop = %q, ok want %v", msg, tc.ok)
			}
		})
	}
}

func nan() float64 { var z float64; return z / z }

func TestCropRect(t *testing.T) {
	wide := image.Rect(0, 0, 2000, 1000)
	square := image.Rect(0, 0, 1000, 1000)
	cases := []struct {
		name  string
		b     image.Rectangle
		ratio string
		crops map[string]Crop
		want  image.Rectangle
	}{
		{"orig is everything", wide, "orig", nil, wide},
		{"default square is centred", wide, "1x1", nil, image.Rect(500, 0, 1500, 1000)},
		{"default 16x9 of a 2 to 1 picture keeps the height", wide, "16x9", nil, image.Rect(111, 0, 1889, 1000)},
		{"default 16x9 of a square picture keeps the width", square, "16x9", nil, image.Rect(0, 218, 1000, 781)},
		{"default 4x5 is centred", wide, "4x5", nil, image.Rect(600, 0, 1400, 1000)},
		{"stored crop", wide, "1x1", map[string]Crop{"1x1": {X: 0.1, Y: 0, W: 0.5, H: 1}}, image.Rect(200, 0, 1200, 1000)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CropRect(tc.b, tc.ratio, tc.crops); got != tc.want {
				t.Fatalf("CropRect = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShareJPEG(t *testing.T) {
	data, w, h, err := ShareJPEG(halves(3000, 1500))
	if err != nil {
		t.Fatal(err)
	}
	if w != 1200 || h != 600 {
		t.Fatalf("share picture is %dx%d, want 1200x600", w, h)
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || format != "jpeg" {
		t.Fatalf("share picture is %q: %v", format, err)
	}
	// A small picture is not enlarged.
	if _, w, _, _ := ShareJPEG(halves(300, 200)); w != 300 {
		t.Fatalf("a 300 pixel picture came out %d wide", w)
	}
}

func TestShareFlattensTransparencyOnWhite(t *testing.T) {
	clear := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	data, _, _, err := ShareJPEG(clear)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(10, 10).RGBA()
	if r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Fatalf("a see through picture must turn white, got %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestDecodeWebPInput(t *testing.T) {
	img, err := Decode(mustWebP(t, halves(80, 40)))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 80 || img.Bounds().Dy() != 40 {
		t.Fatalf("size %v", img.Bounds())
	}
}

func TestVariantsStopOnDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Variants(ctx, halves(400, 400), nil); err == nil {
		t.Fatal("a cancelled context must stop the work")
	}
}

// ramp is a picture whose colour tells where a pixel came from: red grows to
// the right, green grows downwards. A variant cut from the wrong place shows
// the wrong colours.
func ramp(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 255 / w), G: uint8(y * 255 / h), B: 128, A: 255})
		}
	}
	return img
}

// near allows for lossy WebP shifting a smooth gradient by a few levels. A picture cut from the
// wrong place is off by far more.
func near(a, b uint8) bool {
	d := int(a) - int(b)
	return d > -22 && d < 22
}

// checkCutFrom decodes every variant of ratio and checks four sample points
// against the colour the source has at the matching place of the crop rectangle.
func checkCutFrom(t *testing.T, src *image.NRGBA, vs []Variant, ratio string, rect image.Rectangle) {
	t.Helper()
	seen := 0
	for _, v := range vs {
		if v.Ratio != ratio {
			continue
		}
		seen++
		got, _, err := image.Decode(bytes.NewReader(v.Data))
		if err != nil {
			t.Fatalf("%s/%d: %v", ratio, v.Width, err)
		}
		if got.Bounds().Dx() != v.Width || got.Bounds().Dy() != v.Height {
			t.Fatalf("%s/%d decodes to %v", ratio, v.Width, got.Bounds())
		}
		for _, p := range [][2]float64{{0.1, 0.1}, {0.9, 0.1}, {0.1, 0.9}, {0.9, 0.9}, {0.5, 0.5}} {
			gx, gy := int(p[0]*float64(v.Width)), int(p[1]*float64(v.Height))
			sx := rect.Min.X + int(p[0]*float64(rect.Dx()))
			sy := rect.Min.Y + int(p[1]*float64(rect.Dy()))
			want := src.NRGBAAt(sx, sy)
			c := color.NRGBAModel.Convert(got.At(gx, gy)).(color.NRGBA)
			if !near(c.R, want.R) || !near(c.G, want.G) || !near(c.B, want.B) {
				t.Errorf("%s/%d at (%.1f,%.1f) is %v, want about %v", ratio, v.Width, p[0], p[1], c, want)
			}
		}
	}
	if seen == 0 {
		t.Fatalf("no %s variants", ratio)
	}
}

// A crop that starts away from the corner and is not resized used to be
// encoded with the wrong origin, so the picture came out cut from the top
// left corner of the source.
func TestOffCentreCropsKeepTheirPixels(t *testing.T) {
	const w, h = 2400, 2000
	src := ramp(w, h)
	// A square of side px pixels whose top left corner is at (x, y) pixels.
	square := func(x, y, px int) Crop {
		return Crop{X: float64(x) / w, Y: float64(y) / h, W: float64(px) / w, H: float64(px) / h}
	}
	for _, c := range []struct {
		name string
		crop Crop
		side int
	}{
		{"small off centre", square(1500, 1100, 240), 240},
		{"exactly 320 wide", square(900, 600, 320), 320},
		{"exactly 640 wide", square(1200, 300, 640), 640},
		{"exactly 1920 wide", square(300, 60, 1920), 1920},
	} {
		t.Run(c.name, func(t *testing.T) {
			crops := map[string]Crop{"1x1": c.crop}
			if msg := ValidateCrop("1x1", c.crop, w, h); msg != "" {
				t.Fatal(msg)
			}
			ratio, _ := ratioByName("1x1")
			vs, err := ratioVariants(context.Background(), src, ratio, crops)
			if err != nil {
				t.Fatal(err)
			}
			rect := CropRect(src.Bounds(), "1x1", crops)
			if rect.Min == (image.Point{}) || rect.Dx() != c.side {
				t.Fatalf("the test crop must be off the corner and %d wide, got %v", c.side, rect)
			}
			checkCutFrom(t, src, vs, "1x1", rect)
		})
	}
}

// The library left the encoder's effort unset, which means the least: files were a third larger than they need be.
func TestEncodeWebPIsNotTheLazyDefault(t *testing.T) {
	img := ramp(640, 800)
	encode := func(effort int) []byte {
		var buf bytes.Buffer
		if err := webp.Encode(&buf, img, webp.Options{Quality: WebPQuality, Method: effort}); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	got, err := EncodeWebP(img)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, encode(WebPEffort)) || bytes.Equal(got, encode(0)) {
		t.Error("photos must be saved with WebPEffort, not the encoder's own default")
	}
}

func TestEncodeWebPIgnoresNonZeroOrigin(t *testing.T) {
	src := ramp(800, 800)
	sub := src.SubImage(image.Rect(500, 500, 700, 700))
	data, err := EncodeWebP(sub)
	if err != nil {
		t.Fatal(err)
	}
	got, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	c := color.NRGBAModel.Convert(got.At(100, 100)).(color.NRGBA)
	want := src.NRGBAAt(600, 600)
	if !near(c.R, want.R) || !near(c.G, want.G) {
		t.Fatalf("encoded a SubImage wrongly: got %v want about %v", c, want)
	}
}

func TestMasterOfAPNGIsALosslessPNG(t *testing.T) {
	src := ramp(120, 90)
	m, err := MakeMaster(src, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if m.Ext != "png" || m.ContentType != "image/png" {
		t.Fatalf("master is %s %s", m.Ext, m.ContentType)
	}
	got, err := png.Decode(bytes.NewReader(m.Data))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []image.Point{{0, 0}, {60, 45}, {119, 89}} {
		if color.NRGBAModel.Convert(got.At(p.X, p.Y)) != src.NRGBAAt(p.X, p.Y) {
			t.Fatalf("pixel %v changed", p)
		}
	}
}

func TestMasterOfJPEGAndWebPIsAJPEGAtQuality92(t *testing.T) {
	for _, kind := range []string{"image/jpeg", "image/webp"} {
		m, err := MakeMaster(ramp(200, 100), kind)
		if err != nil {
			t.Fatal(err)
		}
		if m.Ext != "jpg" || m.ContentType != "image/jpeg" {
			t.Fatalf("%s master is %s %s", kind, m.Ext, m.ContentType)
		}
		if _, format, err := image.DecodeConfig(bytes.NewReader(m.Data)); err != nil || format != "jpeg" {
			t.Fatalf("%s master decodes as %q: %v", kind, format, err)
		}
		var q92, q60 bytes.Buffer
		_ = jpeg.Encode(&q92, ramp(200, 100), &jpeg.Options{Quality: 92})
		_ = jpeg.Encode(&q60, ramp(200, 100), &jpeg.Options{Quality: 60})
		if !bytes.Equal(m.Data, q92.Bytes()) || bytes.Equal(m.Data, q60.Bytes()) {
			t.Fatalf("%s master is not the quality 92 encoding", kind)
		}
	}
}

func TestMasterIsCappedAndNeverEnlarged(t *testing.T) {
	for _, c := range []struct{ w, h, wantW, wantH int }{
		{5000, 1000, 4096, 819},
		{1000, 6000, 682, 4096},
		{4096, 100, 4096, 100},
		{300, 200, 300, 200},
	} {
		m, err := MakeMaster(image.NewNRGBA(image.Rect(0, 0, c.w, c.h)), "image/png")
		if err != nil {
			t.Fatal(err)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(m.Data))
		if err != nil || cfg.Width != c.wantW || cfg.Height != c.wantH {
			t.Errorf("%dx%d became %dx%d (%v), want %dx%d", c.w, c.h, cfg.Width, cfg.Height, err, c.wantW, c.wantH)
		}
	}
}

func TestMasterCarriesNoMetadataAndIsUpright(t *testing.T) {
	// A JPEG with orientation 6 (rotate to the right) and a GPS tag.
	raw := withExif(mustJPEG(t, halves(80, 40)), 6)
	if !bytes.Contains(raw, []byte(gpsMarker)) {
		t.Fatal("the fixture must carry metadata")
	}
	img, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"image/jpeg", "image/png"} {
		m, err := MakeMaster(img, kind)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(m.Data, []byte(gpsMarker)) || bytes.Contains(m.Data, []byte("Exif")) {
			t.Fatalf("%s master kept metadata", kind)
		}
		cfg, _, _ := image.DecodeConfig(bytes.NewReader(m.Data))
		if cfg.Width != 40 || cfg.Height != 80 {
			t.Fatalf("%s master is %dx%d, want it upright at 40x80", kind, cfg.Width, cfg.Height)
		}
	}
}

func TestMasterJPEGFlattensTransparencyOnWhite(t *testing.T) {
	m, err := MakeMaster(image.NewNRGBA(image.Rect(0, 0, 20, 20)), "image/webp")
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(m.Data))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := img.At(10, 10).RGBA(); r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Fatalf("see through must turn white, got %d %d %d", r>>8, g>>8, b>>8)
	}
}

func TestCropTooSmall(t *testing.T) {
	const w, h = 2000, 1500
	px := func(name string, x, y, cw, ch int) string {
		c := Crop{X: float64(x) / w, Y: float64(y) / h, W: float64(cw) / w, H: float64(ch) / h}
		if msg := ValidateCrop(name, c, w, h); msg != "" {
			t.Fatalf("%s %dx%d is not a valid crop to begin with: %s", name, cw, ch, msg)
		}
		return CropTooSmall(name, c, w, h)
	}
	for _, c := range []struct {
		name     string
		cw, ch   int
		tooSmall bool
		why      string
	}{
		{"1x1", 1500, 1500, false, "the largest square"},
		{"1x1", 320, 320, false, "exactly 320 on the long side is enough"},
		{"1x1", 319, 319, true, "one pixel under 320"},
		{"1x1", 200, 200, true, "under 320 pixels and under 10 percent of the width"},
		{"16x9", 320, 180, false, "a wide crop counts its long side"},
		{"16x9", 304, 171, true, "a wide crop under 320 wide"},
		{"4x5", 256, 320, false, "a tall crop counts its long side"},
		{"4x5", 240, 300, true, "a tall crop under 320 tall"},
	} {
		if got := px(c.name, 0, 0, c.cw, c.ch) != ""; got != c.tooSmall {
			t.Errorf("%s %dx%d: too small is %v, want %v (%s)", c.name, c.cw, c.ch, got, c.tooSmall, c.why)
		}
	}
	// Under 10 percent of the image on a side, even where it has 320 pixels: a 4000 wide
	// picture with a 320 wide crop is 8 percent.
	wide := Crop{X: 0, Y: 0, W: 320.0 / 4000, H: 320.0 / 4000 * 4000 / 3000}
	if CropTooSmall("1x1", wide, 4000, 3000) == "" {
		t.Error("a crop under 10 percent of the width must be refused")
	}
	// A picture too small for a 320 pixel crop may still use its largest crop.
	if msg := CropTooSmall("1x1", Crop{X: 0, Y: 0, W: 1, H: 1.0}, 300, 300); msg != "" {
		t.Errorf("the whole of a 300 pixel picture must be allowed: %s", msg)
	}
	if msg := CropTooSmall("1x1", Crop{X: 0, Y: 0, W: 0.5, H: 0.5}, 300, 300); msg == "" {
		t.Error("half of a 300 pixel picture is smaller than the largest crop it can give, so it is too small")
	}
}

// A lookbook look is a model cut out of the background, so the pipeline must keep see-through
// pixels: the WebP variants carry the alpha and HasAlpha tells a cut-out from a plain photo.
func TestVariantsKeepTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 400, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 400; x++ {
			if x > 100 && x < 300 {
				img.SetNRGBA(x, y, color.NRGBA{R: 20, G: 20, B: 20, A: 255})
			}
		}
	}
	if !HasAlpha(img) {
		t.Fatal("a picture with clear corners must report alpha")
	}
	if HasAlpha(halves(10, 10)) {
		t.Fatal("a solid picture must not report alpha")
	}
	vs, err := Variants(context.Background(), img, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.Ratio != RatioOrig {
			continue
		}
		pic, err := DecodeStored(v.Data)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, a := pic.At(2, 2).RGBA(); a != 0 {
			t.Fatalf("variant %dpx: corner alpha %d, want 0 (the cut-out lost its transparency)", v.Width, a)
		}
		b := pic.Bounds()
		if _, _, _, a := pic.At(b.Dx()/2, b.Dy()/2).RGBA(); a != 0xffff {
			t.Fatalf("variant %dpx: centre alpha %d, want opaque", v.Width, a)
		}
	}
}
