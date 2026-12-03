package orders

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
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

// A tiny file that claims a picture larger than process.MaxPixels is refused before it is decoded.
func TestCleanPhotoRefusesAHugeClaim(t *testing.T) {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 7000) // 7000 x 7000 is 49 million pixels, each side under process.MaxSide
	binary.BigEndian.PutUint32(ihdr[4:], 7000)
	ihdr[8], ihdr[9] = 8, 6 // 8 bits, RGBA
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	_ = binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(b.Bytes())); err != nil || cfg.Width != 7000 {
		t.Fatalf("the test picture header does not read: %v %v", cfg, err)
	}
	if _, err := cleanPhoto(b.Bytes()); err == nil {
		t.Error("a 49 megapixel claim was decoded")
	}
}
