package jxl

import (
	"bytes"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackedRGBMatchesNRGBA(t *testing.T) {
	paths, err := filepath.Glob("testdata/*/*.jxl")
	if err != nil {
		t.Fatal(err)
	}

	packed := 0

	for _, path := range paths {
		data := readTestFile(t, path[len("testdata/"):])

		want, err := Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		got, err := Decode(bytes.NewReader(data), Options{PackedRGB: true})
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		nrgba, ok := want.(*image.NRGBA)
		if !ok || !nrgba.Opaque() {
			if _, ok := got.(*RGB); ok {
				t.Fatalf("%s: %T packed", path, want)
			}

			continue
		}

		rgb, ok := got.(*RGB)
		if !ok {
			t.Fatalf("%s: %T with PackedRGB", path, got)
		}

		packed++

		if rgb.Bounds() != nrgba.Bounds() || len(rgb.Pix) != 3*len(nrgba.Pix)/4 {
			t.Fatalf("%s: bounds %v", path, rgb.Bounds())
		}

		for i := range len(rgb.Pix) / 3 {
			if [3]uint8(rgb.Pix[i*3:]) != [3]uint8(nrgba.Pix[i*4:]) {
				t.Fatalf("%s: pixel %d is %v, want %v", path, i, rgb.Pix[i*3:i*3+3], nrgba.Pix[i*4:i*4+4])
			}
		}
	}

	if packed == 0 {
		t.Fatal("no opaque 8-bit color image in testdata")
	}
}

func TestRGBImage(t *testing.T) {
	img := NewRGB(image.Rect(1, 2, 5, 6))

	img.Set(3, 4, color.NRGBA{200, 100, 50, 255})
	img.Set(4, 5, color.NRGBA{200, 100, 50, 0})
	img.Set(9, 9, color.White)

	if c := img.At(3, 4); c != (color.RGBA{200, 100, 50, 255}) {
		t.Fatalf("At is %v", c)
	}

	if c := img.RGBAt(4, 5); c != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("transparent set gives %v", c)
	}

	sub := img.SubImage(image.Rect(3, 4, 10, 10)).(*RGB)
	if sub.Bounds() != image.Rect(3, 4, 5, 6) || sub.RGBAt(3, 4) != img.RGBAt(3, 4) {
		t.Fatalf("sub image %v", sub.Bounds())
	}

	if c := RGBModel.Convert(color.Gray{77}); c != (color.RGBA{77, 77, 77, 255}) {
		t.Fatalf("model gives %v", c)
	}
}

func TestForce16Bit(t *testing.T) {
	for _, name := range []string{"streams/dct_small.jxl", "streams/dct_gray.jxl"} {
		data := readTestFile(t, name)

		fl, err := DecodeFloat(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		img, err := Decode(bytes.NewReader(data), Options{Force16Bit: true, PackedRGB: true})
		if err != nil {
			t.Fatal(err)
		}

		switch m := img.(type) {
		case *image.NRGBA64:
			for i, v := range fl.Frames[0] {
				p := i/3*8 + i%3*2
				if got := uint16(m.Pix[p])<<8 | uint16(m.Pix[p+1]); got != to16(v) {
					t.Fatalf("%s: sample %d is %d, want %d", name, i, got, to16(v))
				}
			}
		case *image.Gray16:
			for i, v := range fl.Frames[0] {
				if got := uint16(m.Pix[2*i])<<8 | uint16(m.Pix[2*i+1]); got != to16(v) {
					t.Fatalf("%s: sample %d is %d, want %d", name, i, got, to16(v))
				}
			}
		default:
			t.Fatalf("%s: %T", name, img)
		}
	}
}

func TestForce16BitAlpha(t *testing.T) {
	for _, name := range []string{"color/alpha.jxl", "color/alpha_premul.jxl"} {
		data := readTestFile(t, name)

		fl, err := DecodeFloat(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		img, err := Decode(bytes.NewReader(data), Options{Force16Bit: true})
		if err != nil {
			t.Fatal(err)
		}

		m, ok := img.(*image.NRGBA64)
		if !ok {
			t.Fatalf("%s: %T", name, img)
		}

		premul := strings.Contains(name, "premul")

		for i := range fl.Width * fl.Height {
			px := fl.Frames[0][i*4 : i*4+4]

			k := float32(1)
			if premul {
				k = unpremul(px[3])
			}

			for c := range 4 {
				want := to16(px[c] * k)
				if c == 3 {
					want = to16(px[3])
				}

				if got := uint16(m.Pix[i*8+c*2])<<8 | uint16(m.Pix[i*8+c*2+1]); got != want {
					t.Fatalf("%s: pixel %d channel %d is %d, want %d", name, i, c, got, want)
				}
			}
		}
	}
}

var _ image.RGBA64Image = (*RGB)(nil)

func TestRGBA64(t *testing.T) {
	img := NewRGB(image.Rect(0, 0, 2, 2))

	img.SetRGBA64(1, 1, color.RGBA64{0x1234, 0x5678, 0x9abc, 0x8000})

	if c := img.RGBA64At(1, 1); c != (color.RGBA64{0x1212, 0x5656, 0x9a9a, 0xffff}) {
		t.Fatalf("RGBA64At is %v", c)
	}

	if c := img.RGBA64At(5, 5); c != (color.RGBA64{}) {
		t.Fatalf("outside the bounds gives %v", c)
	}
}
