package orders

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

// A packing photo is saved as a plain JPEG at most photoFit a side; anything that is not a picture is refused.
func TestCleanPhoto(t *testing.T) {
	var big bytes.Buffer
	_ = png.Encode(&big, image.NewRGBA(image.Rect(0, 0, 3200, 800)))
	out, err := cleanPhoto(big.Bytes())
	if err != nil {
		t.Fatalf("clean a PNG: %v", err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("the result is not a JPEG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != photoFit || b.Dy() != photoFit/4 {
		t.Errorf("size %dx%d, want %dx%d", b.Dx(), b.Dy(), photoFit, photoFit/4)
	}
	for name, data := range map[string][]byte{"empty": nil, "text": []byte("hello"), "half a JPEG": out[:len(out)/3]} {
		if _, err := cleanPhoto(data); err == nil {
			t.Errorf("%s was taken as a photo", name)
		}
	}
}
