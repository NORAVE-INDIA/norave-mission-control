package catalog

import (
	"context"
	"math"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// The look canvas every look is made on (see the lookbook docs): a tall 2:3
// portrait with the model cut out on a see-through background, standing full
// length in the middle. The store walks the looks down one runway, so a photo
// off this canvas makes the model jump in size and place as the runway turns.
const (
	lookRatio        = 2.0 / 3.0 // width over height
	lookRatioDrift   = 0.02      // how far a photo's shape may be from 2:3
	lookFigureHeight = 0.80      // the model fills at least this much of the height
	lookEdgeGap      = 0.005     // and stops short of the top and bottom by at least this
	lookCentreDrift  = 0.12      // the model's middle is at most this far from the photo's middle
)

// WithCutouts sets how a photo uploaded before look photos were checked is read
// once, so it can still become a look without being uploaded again.
func (s *Service) WithCutouts(f func(ctx context.Context, assetID string) error) *Service {
	s.cutouts = f
	return s
}

// lookPhotoProblem says why a photo cannot be a look, or nil when it can. w and
// h are the photo's size, clear says whether its corners are see-through (nil:
// not read yet) and box is the box around the model as {left, top, right,
// bottom}, both read from the pixels when the photo was uploaded.
func lookPhotoProblem(w, h int, clear *bool, box []int32) *httpapi.Problem {
	field := "asset_id"
	switch {
	case clear == nil:
		return unprocessable("LOOK_PHOTO_NOT_CHECKED", field, "This photo could not be checked. Delete it from the media library, then upload it again.")
	case !*clear:
		return unprocessable("LOOK_PHOTO_NOT_CUT_OUT", field, "A look needs the model cut out on a see-through background. This photo has a solid background.")
	case w <= 0 || h <= 0 || math.Abs(float64(w)/float64(h)-lookRatio) > lookRatioDrift:
		return unprocessable("LOOK_PHOTO_SHAPE", field, "A look photo must be a tall portrait, two wide by three tall, like every other look.")
	case h < MinLookHeight:
		return unprocessable("LOOK_PHOTO_SMALL", field, "This photo is too small for a look and would look soft on large screens.")
	case len(box) != 4 || box[2] <= box[0] || box[3] <= box[1]:
		return unprocessable("LOOK_PHOTO_EMPTY", field, "Nothing is left in this photo once its background is see-through.")
	}
	fw, fh := float64(w), float64(h)
	top, bottom := float64(box[1])/fh, float64(box[3])/fh
	middle := (float64(box[0]) + float64(box[2])) / 2 / fw
	if bottom-top < lookFigureHeight || top < lookEdgeGap || bottom > 1-lookEdgeGap || math.Abs(middle-0.5) > lookCentreDrift {
		return unprocessable("LOOK_PHOTO_FRAMING", field, "The model must stand full length in the middle of the photo, from the top of the hat to the boots, with a little space all round.")
	}
	return nil
}
