package catalog

import "testing"

func TestLookPhotoProblem(t *testing.T) {
	yes, no := true, false
	// The locked canvas: 1600 by 2400, the hat at 96 and the soles at 2304, centred.
	good := []int32{640, 96, 960, 2304}
	for _, tc := range []struct {
		name  string
		w, h  int
		clear *bool
		alpha *bool
		box   []int32
		want  string
	}{
		{"a look on the locked canvas", 1600, 2400, &yes, &yes, good, ""},
		{"a slightly different 2:3 size", 1280, 1920, &yes, &yes, []int32{500, 80, 780, 1840}, ""},
		{"uploaded before the check", 1600, 2400, nil, &yes, good, "LOOK_PHOTO_NOT_CHECKED"},
		{"a solid background", 1600, 2400, &no, &no, []int32{0, 0, 1600, 2400}, "LOOK_PHOTO_NOT_CUT_OUT"},
		{"a cut-out with a shoe in a corner", 941, 1672, &no, &yes, []int32{6, 7, 940, 1662}, "LOOK_PHOTO_EDGE"},
		{"a square photo", 2000, 2000, &yes, &yes, good, "LOOK_PHOTO_SHAPE"},
		{"a landscape photo", 2400, 1600, &yes, &yes, good, "LOOK_PHOTO_SHAPE"},
		{"too small", 600, 900, &yes, &yes, []int32{240, 36, 360, 864}, "LOOK_PHOTO_SMALL"},
		{"nothing solid", 1600, 2400, &yes, &yes, nil, "LOOK_PHOTO_EMPTY"},
		{"the model cut off at the feet", 1600, 2400, &yes, &yes, []int32{640, 96, 960, 2400}, "LOOK_PHOTO_FRAMING"},
		{"a half body", 1600, 2400, &yes, &yes, []int32{600, 96, 1000, 1300}, "LOOK_PHOTO_FRAMING"},
		{"standing at the side", 1600, 2400, &yes, &yes, []int32{1100, 96, 1500, 2304}, "LOOK_PHOTO_FRAMING"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := lookPhotoProblem(tc.w, tc.h, tc.clear, tc.alpha, tc.box)
			got := ""
			if p != nil {
				got = p.Code
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
