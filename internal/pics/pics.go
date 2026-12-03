// Package pics refits a picture from a media server to what a page can
// actually show. The daemon takes an image of at most 256 KB and counts it
// against the add-on's 8 MB as its pixels at four bytes each — a Plex
// poster at full size spends a tenth of that budget before anyone looks at
// it. So the add-on does what the firmware version did: decode, scale down
// once to the size the row draws at, re-encode small.
package pics

import (
	"bytes"
	"image"
	"image/jpeg"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // media servers hand out WebP posters too
)

// Fit decodes a JPEG, PNG or WebP and returns it as a JPEG that fits inside
// w by h, aspect kept. An image already smaller is re-encoded as it is: the
// point is the size that leaves, not the work coming in.
func Fit(b []byte, w, h int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	sb := src.Bounds()
	tw, th := fit(sb.Dx(), sb.Dy(), w, h)
	if tw == sb.Dx() && th == sb.Dy() {
		return encode(src)
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, sb, draw.Src, nil)
	return encode(dst)
}

// fit is the largest w×h inside the box, aspect kept, never upscaled.
func fit(iw, ih, w, h int) (int, int) {
	if iw <= w && ih <= h {
		return iw, ih
	}
	if iw*h > ih*w {
		return w, max(1, (ih*w)/iw)
	}
	return max(1, (iw*h)/ih), h
}

func encode(src image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := jpeg.Encode(&out, src, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
