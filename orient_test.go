package jxl

import (
	"bytes"
	"image"
	"testing"
)

// withOrientation rewrites the headers of a bare codestream to signal o. Frames
// start on a byte boundary, so the frame data is kept as it is.
func withOrientation(t *testing.T, data []byte, o orientation) []byte {
	t.Helper()

	d, err := newBytesDecoder(data, options(nil))
	if err != nil {
		t.Fatal(err)
	}

	if d.hdr.meta.color.wantICC || d.hdr.meta.havePreview {
		t.Fatal("withOrientation needs a codestream without ICC profile or preview")
	}

	hdr := d.hdr
	hdr.meta.orient = o

	var w bitWriter

	hdr.write(&w)
	w.zeroPad()

	if err := w.err(); err != nil {
		t.Fatal(err)
	}

	return append(w.bytes(), data[(d.used+7)/8:]...)
}

func TestOrientation(t *testing.T) {
	data := readTestFile(t, "streams/dct_small.jxl")

	plain, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	pw, ph := plain.Bounds().Dx(), plain.Bounds().Dy()

	for o := orIdentity; o <= orRotate90CCW; o++ {
		oriented := withOrientation(t, data, o)

		ow, oh := pw, ph
		if o.transposing() {
			ow, oh = ph, pw
		}

		h, err := DecodeHeader(bytes.NewReader(oriented))
		if err != nil {
			t.Fatal(err)
		}

		cfg, err := DecodeConfig(bytes.NewReader(oriented))
		if err != nil {
			t.Fatal(err)
		}

		if h.Orientation != int(o) || h.Width != ow || h.Height != oh || cfg.Width != ow || cfg.Height != oh {
			t.Fatalf("orientation %d: header %+v, config %dx%d", o, h, cfg.Width, cfg.Height)
		}

		for _, packed := range []bool{false, true} {
			img, err := Decode(bytes.NewReader(oriented), Options{PackedRGB: packed})
			if err != nil {
				t.Fatal(err)
			}

			if img.Bounds() != image.Rect(0, 0, ow, oh) {
				t.Fatalf("orientation %d: bounds %v", o, img.Bounds())
			}

			for y := range ph {
				for x := range pw {
					dx, dy := o.displayPixel(x, y, pw, ph)

					r0, g0, b0, _ := plain.At(x, y).RGBA()
					r1, g1, b1, _ := img.At(dx, dy).RGBA()

					if r0 != r1 || g0 != g1 || b0 != b1 {
						t.Fatalf("orientation %d packed %v: pixel %d,%d is not at %d,%d", o, packed, x, y, dx, dy)
					}
				}
			}

			kept, err := Decode(bytes.NewReader(oriented), Options{PackedRGB: packed, KeepOrientation: true})
			if err != nil {
				t.Fatal(err)
			}

			if kept.Bounds() != plain.Bounds() {
				t.Fatalf("orientation %d kept: bounds %v", o, kept.Bounds())
			}

			for y := range ph {
				for x := range pw {
					r0, g0, b0, _ := plain.At(x, y).RGBA()
					r1, g1, b1, _ := kept.At(x, y).RGBA()

					if r0 != r1 || g0 != g1 || b0 != b1 {
						t.Fatalf("orientation %d kept: pixel %d,%d moved", o, x, y)
					}
				}
			}
		}

		fl, err := DecodeFloat(bytes.NewReader(oriented), Options{KeepOrientation: true})
		if err != nil {
			t.Fatal(err)
		}

		if fl.Width != pw || fl.Height != ph {
			t.Fatalf("orientation %d kept float: %dx%d", o, fl.Width, fl.Height)
		}
	}
}
