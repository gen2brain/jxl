package jxl

import (
	"math"
	"math/rand/v2"
	"testing"
)

// TestNRGBA8Row holds the platform kernel byte-identical to to8, over
// every float32 bit pattern in a stride plus edge values, and odd tails.
func TestNRGBA8Row(t *testing.T) {
	if nrgba8Asm == nil {
		t.Skip("no nrgba8 kernel on this platform")
	}

	var vals []float32

	for i := uint64(0); i <= math.MaxUint32; i += 4093 {
		vals = append(vals, math.Float32frombits(uint32(i)))
	}

	for i := 0; i <= 1<<16; i++ {
		vals = append(vals, float32(i)/(1<<16), float32(i)/255-1.0/510, float32(i)/255+1.0/510)
	}

	vals = append(vals, 0, float32(math.Copysign(0, -1)), 1, -1, 2,
		float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN()),
		math.Nextafter32(0.5/255, 0), 0.5/255, math.Nextafter32(0.5/255, 1),
		math.Nextafter32(1, 0), math.SmallestNonzeroFloat32)

	rng := rand.New(rand.NewPCG(1, 2))
	rng.Shuffle(len(vals), func(i, j int) { vals[i], vals[j] = vals[j], vals[i] })

	for len(vals)%3 != 0 {
		vals = append(vals, 0.25)
	}

	n := len(vals) / 3
	r, g, b := vals[:n], vals[n:2*n], vals[2*n:]

	for _, w := range []int{n, 8, 13, 7} {
		got := make([]uint8, 4*w)
		nrgba8Row(got, r[:w], g[:w], b[:w])

		for x := range w {
			want := [4]uint8{to8(r[x]), to8(g[x]), to8(b[x]), 255}
			if [4]uint8(got[x*4:x*4+4]) != want {
				t.Fatalf("w=%d x=%d (%v %v %v): got %v want %v", w, x, r[x], g[x], b[x], got[x*4:x*4+4], want)
			}
		}
	}
}
