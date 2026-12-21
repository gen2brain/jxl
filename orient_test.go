package jxl

import (
	"bytes"
	"image"
	"testing"
)

// decodeOriented decodes data as if its codestream signalled o.
func decodeOriented(t *testing.T, data []byte, o orientation, opts Options) (image.Image, *Float) {
	t.Helper()

	d, err := newBytesDecoder(data, options([]Options{opts}))
	if err != nil {
		t.Fatal(err)
	}

	d.hdr.meta.orient = o

	var img image.Image

	fl := &Float{}
	fl.Width, fl.Height, fl.Channels = d.outputSize()

	err = d.decodeFrames(func(planes [][]float32, _ float64) (bool, error) {
		img = d.toImage(planes)
		fl.Frames = append(fl.Frames, d.interleave(planes))

		return false, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return img, fl
}

func TestKeepOrientation(t *testing.T) {
	data := readTestFile(t, "streams/dct_small.jxl")

	plain, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	b := plain.Bounds()

	rotated, rfl := decodeOriented(t, data, orRotate90CW, Options{})
	if rotated.Bounds() != image.Rect(0, 0, b.Dy(), b.Dx()) || rfl.Width != b.Dy() {
		t.Fatalf("rotated bounds %v", rotated.Bounds())
	}

	if rotated.At(b.Dy()-1, 0) != plain.At(0, 0) {
		t.Fatal("the orientation was not applied")
	}

	rgb, _ := decodeOriented(t, data, orRotate90CW, Options{PackedRGB: true})
	if _, ok := rgb.(*RGB); !ok {
		t.Fatalf("PackedRGB gives %T", rgb)
	}

	for y := range b.Dx() {
		for x := range b.Dy() {
			r0, g0, b0, _ := rotated.At(x, y).RGBA()
			r1, g1, b1, _ := rgb.At(x, y).RGBA()

			if r0 != r1 || g0 != g1 || b0 != b1 {
				t.Fatalf("rotated packed pixel %d,%d differs", x, y)
			}
		}
	}

	for _, packed := range []bool{false, true} {
		opts := Options{KeepOrientation: true, PackedRGB: packed}

		want, err := Decode(bytes.NewReader(data), Options{PackedRGB: packed})
		if err != nil {
			t.Fatal(err)
		}

		kept, kfl := decodeOriented(t, data, orRotate90CW, opts)
		if kept.Bounds() != b || kfl.Width != b.Dx() || kfl.Height != b.Dy() {
			t.Fatalf("kept bounds %v", kept.Bounds())
		}

		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if kept.At(x, y) != want.At(x, y) {
					t.Fatalf("packed %v: pixel %d,%d differs", packed, x, y)
				}
			}
		}
	}
}
