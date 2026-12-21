package jxl

import (
	"bytes"
	"image/color"
	"math"
	"os"
	"testing"
)

func readTestFile(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func near(a, b float64) bool { return math.Abs(a-b) < 2e-6 }

func TestDecodeHeader(t *testing.T) {
	for _, tc := range []struct {
		file  string
		white WhitePoint
		wxy   [2]float64
		prim  Primaries
		red   [2]float64
		gamma float64
		tf    TransferFunction
		icc   bool
		xyb   bool
	}{
		{file: "color/displayp3.jxl", white: WhiteD65, wxy: [2]float64{0.3127, 0.329},
			prim: PrimariesP3, red: [2]float64{0.68, 0.32}, tf: TransferSRGB, xyb: true},
		{file: "color/adobergb.jxl", white: WhiteD65, wxy: [2]float64{0.3127, 0.329},
			prim: PrimariesCustom, red: [2]float64{0.639996, 0.329997}, gamma: 0.4547070, xyb: true},
		{file: "color/prophoto.jxl", white: WhiteCustom, wxy: [2]float64{0.345705, 0.35854},
			prim: PrimariesCustom, red: [2]float64{0.734698, 0.265302}, gamma: 0.5553149, xyb: true},
		{file: "color/jpegli.jxl", icc: true, xyb: true},
		{file: "color/prophoto_lossless.jxl", icc: true},
	} {
		t.Run(tc.file, func(t *testing.T) {
			data := readTestFile(t, tc.file)

			h, err := DecodeHeader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}

			if h.Width != 32 || h.Height != 24 || h.Orientation != 1 || h.BitsPerSample != 8 ||
				h.FloatSamples || h.HasAlpha || h.Animated || h.XYBEncoded != tc.xyb {
				t.Fatalf("header %+v", h)
			}

			c := h.Color
			if c.WantICC != tc.icc || (len(h.ICCP) > 0) != tc.icc {
				t.Fatalf("WantICC %v with %d byte profile", c.WantICC, len(h.ICCP))
			}

			if tc.icc {
				if !bytes.Equal(h.ICCP[36:40], []byte("acsp")) {
					t.Fatal("ICC profile lacks its signature")
				}

				return
			}

			if c.Space != ColorSpaceRGB || c.WhitePoint != tc.white || c.Primaries != tc.prim {
				t.Fatalf("encoding %+v", c)
			}

			if !near(c.WhiteXY[0], tc.wxy[0]) || !near(c.WhiteXY[1], tc.wxy[1]) ||
				!near(c.PrimariesXY[0][0], tc.red[0]) || !near(c.PrimariesXY[0][1], tc.red[1]) {
				t.Fatalf("chromaticities %v %v", c.WhiteXY, c.PrimariesXY)
			}

			if c.HaveGamma != (tc.gamma != 0) || !near(c.Gamma, tc.gamma) || c.Transfer != tc.tf {
				t.Fatalf("transfer %v %v %v", c.HaveGamma, c.Gamma, c.Transfer)
			}
		})
	}
}

func TestDecodeHeaderMatchesConfig(t *testing.T) {
	for _, name := range []string{"streams/dct_gray.jxl", "streams/rgb_lossless.jxl", "bench/dct_prog.jxl"} {
		data := readTestFile(t, name)

		h, err := DecodeHeader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		cfg, err := DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}

		if h.Width != cfg.Width || h.Height != cfg.Height {
			t.Fatalf("%s: header %dx%d, config %dx%d", name, h.Width, h.Height, cfg.Width, cfg.Height)
		}

		gray := cfg.ColorModel == color.GrayModel || cfg.ColorModel == color.Gray16Model
		if gray != (h.Color.Space == ColorSpaceGray) {
			t.Fatalf("%s: space %v", name, h.Color.Space)
		}
	}
}

func TestColorInfoDescribesSamples(t *testing.T) {
	for _, tc := range []struct {
		file      string
		prim, tf  uint16
		icc, orig bool
		gamma     float64
		white     WhitePoint
	}{
		{file: "color/displayp3.jxl", prim: 12, tf: 13, white: WhiteD65},
		{file: "color/adobergb.jxl", prim: 2, tf: 2, gamma: 0.454707, white: WhiteD65},
		{file: "color/prophoto.jxl", prim: 2, tf: 2, gamma: 0.5553149, white: WhiteCustom},
		{file: "color/jpegli.jxl", prim: 1, tf: 8, orig: true, white: WhiteD65},
		{file: "color/prophoto_lossless.jxl", prim: 2, tf: 2, icc: true},
	} {
		_, info, err := DecodeColor(bytes.NewReader(readTestFile(t, tc.file)))
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}

		e := info.Encoding
		if info.Primaries != tc.prim || info.Transfer != tc.tf || e.WhitePoint != tc.white ||
			!near(e.Gamma, tc.gamma) || e.WantICC != tc.icc ||
			(len(info.ICCP) > 0) != tc.icc || (len(info.OriginalICCP) > 0) != tc.orig {
			t.Fatalf("%s: %+v", tc.file, info)
		}
	}
}

func TestPreferredColor(t *testing.T) {
	data := readTestFile(t, "color/jpegli.jxl")

	lin, err := DecodeFloat(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	srgb := SRGB()

	got, err := DecodeFloat(bytes.NewReader(data), Options{PreferredColor: &srgb})
	if err != nil {
		t.Fatal(err)
	}

	if c := got.Color; c.Primaries != 1 || c.Transfer != 13 || c.ICCP != nil || c.OriginalICCP == nil {
		t.Fatalf("sRGB output reports %+v", c)
	}

	for i, v := range lin.Frames[0] {
		if d := math.Abs(float64(linearToSRGB(v) - got.Frames[0][i])); d > 1e-5 {
			t.Fatalf("sample %d is %v, want %v", i, got.Frames[0][i], linearToSRGB(v))
		}
	}

	// Samples not XYB encoded stay in their own colour space.
	_, info, err := DecodeColor(bytes.NewReader(readTestFile(t, "color/prophoto_lossless.jxl")),
		Options{PreferredColor: &srgb})
	if err != nil || info.ICCP == nil {
		t.Fatalf("lossless with a preference: %v %+v", err, info)
	}

	gray := LinearSRGB()

	_, info, err = DecodeColor(bytes.NewReader(readTestFile(t, "streams/dct_gray.jxl")),
		Options{PreferredColor: &gray})
	if err != nil || info.Encoding.Space != ColorSpaceGray || info.Transfer != 8 {
		t.Fatalf("gray with a preference: %v %+v", err, info)
	}

	for _, bad := range []ColorEncoding{
		{},
		{WantICC: true},
		{WhitePoint: WhiteD65, Primaries: PrimariesSRGB, Transfer: TransferUnknown},
		{WhitePoint: WhiteD65, Primaries: PrimariesSRGB, HaveGamma: true, Gamma: 2.2},
		{WhitePoint: WhiteCustom, Primaries: PrimariesSRGB, Transfer: TransferSRGB},
		{WhitePoint: WhiteD65, Primaries: PrimariesCustom, Transfer: TransferSRGB},
	} {
		if _, err := Decode(bytes.NewReader(data), Options{PreferredColor: &bad}); err == nil {
			t.Fatalf("%+v accepted", bad)
		}
	}
}
