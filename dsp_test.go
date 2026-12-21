package jxl

import (
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
)

func randomEPF(r *rand.Rand, w, h, planes int, amp float32) *epfPlanes {
	e := &epfPlanes{w: w, h: h, sw: divCeil(w, blockDim)}

	e.planes = make([][]float32, planes)
	for c := range e.planes {
		e.planes[c] = make([]float32, w*h)

		for i := range e.planes[c] {
			e.planes[c][i] = (r.Float32() - 0.5) * amp
		}
	}

	e.scales = make([]float32, planes)
	for c := range e.scales {
		e.scales[c] = r.Float32() + 0.25
	}

	e.sigma = make([]float32, e.sw*divCeil(h, blockDim))
	for i := range e.sigma {
		e.sigma[i] = -(r.Float32()*3.5 + 0.3)

		if i%7 == 0 {
			e.sigma[i] = -100
		}
	}

	e.init()

	return e
}

func (e *epfPlanes) clone() *epfPlanes {
	c := *e
	c.planes = make([][]float32, len(e.planes))

	for i := range e.planes {
		c.planes[i] = make([]float32, len(e.planes[i]))
		copy(c.planes[i], e.planes[i])
	}

	c.init()

	return &c
}

func TestGaborishAsmMatchesGo(t *testing.T) {
	if gaborishAsm == nil {
		t.Skip("no kernel compiled in")
	}

	r := rand.New(rand.NewPCG(7, 8))

	for _, size := range [][2]int{{24, 5}, {32, 8}, {33, 9}, {64, 16}, {129, 33}} {
		w, h := size[0], size[1]

		plane := make([]float32, w*h)
		for i := range plane {
			plane[i] = r.Float32()*2 - 1
		}

		want := make([]float32, w*h)
		got := make([]float32, w*h)

		copy(want, plane)
		copy(got, plane)

		asm := gaborishAsm
		gaborishAsm = nil
		want = gaborish(want, make([]float32, w*h), w, h, 1, 0.11, 0.02)
		gaborishAsm = asm

		got = gaborish(got, make([]float32, w*h), w, h, 1, 0.11, 0.02)

		for i, v := range want {
			if got[i] != v {
				t.Fatalf("%dx%d sample %d (%d,%d): got %v, want %v",
					w, h, i, i%w, i/w, got[i], v)
			}
		}
	}
}

func TestIDCTColsAsmMatchesGo(t *testing.T) {
	if !useIDCTCols {
		t.Skip("no kernel compiled in")
	}

	r := rand.New(rand.NewPCG(9, 10))

	scratch := make([]float32, maxCoeffArea+2*maxBlockDim)

	for _, size := range [][2]int{{4, 8}, {8, 4}, {8, 16}, {16, 8}, {16, 16}, {16, 32}, {32, 16}, {32, 32}} {
		rows, cols := size[0], size[1]

		want := make([]float32, rows*cols)
		for i := range want {
			want[i] = r.Float32()*40 - 20
		}

		got := make([]float32, rows*cols)
		copy(got, want)

		o8, oc := useIDCT8x8, useIDCTCols
		useIDCT8x8, useIDCTCols = false, false
		idct2d(rows, cols, want, scratch)
		useIDCT8x8, useIDCTCols = o8, oc

		idct2d(rows, cols, got, scratch)

		for i, v := range want {
			if got[i] != v {
				t.Fatalf("%dx%d sample %d (%d,%d): got %v, want %v",
					rows, cols, i, i%cols, i/cols, got[i], v)
			}
		}
	}
}

func TestIDCTAsmMatchesGo(t *testing.T) {
	if !useIDCT8x8 {
		t.Skip("no kernel compiled in")
	}

	r := rand.New(rand.NewPCG(5, 6))

	scratch := make([]float32, maxCoeffArea+2*maxBlockDim)

	for range 64 {
		var want, got [64]float32

		for i := range want {
			want[i] = r.Float32()*40 - 20
		}

		got = want

		useIDCT8x8 = false
		idct2d(blockDim, blockDim, want[:], scratch)
		useIDCT8x8 = true

		idct2d(blockDim, blockDim, got[:], scratch)

		for i, v := range want {
			if got[i] != v {
				t.Fatalf("sample %d (%d,%d): got %v, want %v", i, i%8, i/8, got[i], v)
			}
		}
	}
}

func TestXYBAsmMatchesGo(t *testing.T) {
	if xybSRGBAsm == nil {
		t.Skip("no kernel compiled in")
	}

	r := rand.New(rand.NewPCG(3, 4))

	o := defaultOpsinInverseMatrix()
	p := newXYBParams(&o, 255)
	k := p.srgbConsts()
	k512 := p.srgbConsts512()

	for _, n := range []int{8, 16, 24, 1024} {
		x := make([]float32, n)
		y := make([]float32, n)
		b := make([]float32, n)

		for i := range x {
			x[i] = r.Float32()*0.1 - 0.05
			y[i] = r.Float32()*1.2 - 0.1
			b[i] = r.Float32()*1.2 - 0.1
		}

		wx := make([]float32, n)
		wy := make([]float32, n)
		wb := make([]float32, n)

		copy(wx, x)
		copy(wy, y)
		copy(wb, b)

		for i := range wx {
			cr, cg, cb := p.apply(wx[i], wy[i], wb[i])
			wx[i], wy[i], wb[i] = linearToSRGB(cr), linearToSRGB(cg), linearToSRGB(cb)
		}

		for _, wide := range []bool{false, true} {
			if wide && (xybSRGB512Asm == nil || n&15 != 0) {
				continue
			}

			gx := make([]float32, n)
			gy := make([]float32, n)
			gb := make([]float32, n)

			copy(gx, x)
			copy(gy, y)
			copy(gb, b)

			if wide {
				xybSRGB512Asm(&gx[0], &gy[0], &gb[0], n, k512)
			} else {
				xybSRGBAsm(&gx[0], &gy[0], &gb[0], n, k)
			}

			for i := range wx {
				if gx[i] != wx[i] || gy[i] != wy[i] || gb[i] != wb[i] {
					t.Fatalf("wide %v n=%d sample %d: got %v %v %v, want %v %v %v",
						wide, n, i, gx[i], gy[i], gb[i], wx[i], wy[i], wb[i])
				}
			}
		}
	}
}

func TestEPFAsmMatchesGo(t *testing.T) {
	have := [3]bool{epf0Asm != nil, epf1Asm != nil, epf2Asm != nil}

	if have == [3]bool{} {
		t.Skip("no kernel compiled in")
	}

	run := func(e *epfPlanes, pass int) {
		switch pass {
		case 0:
			e.pass0(0.9, 0.75)
		case 1:
			e.pass1(1, 0.75)
		default:
			e.pass2(6.5, 0.75)
		}
	}

	disable := func(pass int) func() {
		switch pass {
		case 0:
			a := epf0Asm
			epf0Asm = nil

			return func() { epf0Asm = a }
		case 1:
			a := epf1Asm
			epf1Asm = nil

			return func() { epf1Asm = a }
		default:
			a := epf2Asm
			epf2Asm = nil

			return func() { epf2Asm = a }
		}
	}

	r := rand.New(rand.NewPCG(1, 2))

	for pass := range have {
		if !have[pass] {
			continue
		}

		for _, amp := range []float32{2, 0.3, 0.05} {
			for _, size := range [][2]int{{24, 9}, {32, 16}, {33, 17}, {64, 24}, {100, 40}, {256, 33}} {
				want := randomEPF(r, size[0], size[1], 3, amp)
				got := want.clone()

				restore := disable(pass)
				run(want, pass)
				restore()

				run(got, pass)

				for c := range want.planes {
					for i, v := range want.planes[c] {
						if got.planes[c][i] != v {
							t.Fatalf("pass %d amp %v %dx%d plane %d sample %d (%d,%d): got %v, want %v",
								pass, amp, size[0], size[1], c, i, i%size[0], i/size[0],
								got.planes[c][i], v)
						}
					}
				}
			}
		}
	}
}

func TestDequantAsmMatchesGo(t *testing.T) {
	if !useDequant {
		t.Skip("no kernel compiled in")
	}

	r := rand.New(rand.NewPCG(11, 12))

	v := varDCT{biases: [4]float32{0.9453, 0.9299, 0.9501, 0.145}, xdm: 0.8, bdm: 1.25}

	for i := range numQuantTables {
		n := quantSizeX[i] * quantSizeY[i] * blockSize
		v.dq.tables[i] = make([]float32, 3*n)

		for j := range v.dq.tables[i] {
			v.dq.tables[i][j] = r.Float32()*4 + 0.01
		}
	}

	var s dctScratch

	for c := range 3 {
		s.coeffs[c] = make([]int32, maxCoeffArea)
		s.block[c] = make([]float32, maxCoeffArea)
	}

	wide := useDequant512
	defer func() { useDequant512 = wide }()

	for _, w := range []bool{false, true} {
		if w && !wide {
			continue
		}

		useDequant512 = w

		for _, tr := range []hfTransform{hfDCT, hfDCT16X16, hfDCT32X32, hfDCT8X16} {
			cx, cy := tr.blocks()
			n := cx * cy * blockSize

			for c := range 3 {
				for i := range s.coeffs[c][:n] {
					switch r.IntN(5) {
					case 0:
						s.coeffs[c][i] = 0
					case 1:
						s.coeffs[c][i] = 1
					case 2:
						s.coeffs[c][i] = -1
					default:
						s.coeffs[c][i] = int32(r.IntN(2001) - 1000)
					}
				}
			}

			var want [3][]float32

			useDequant = false
			v.dequantBlock(&s, tr, 0.7, 13, 0.31, 1.2, n, 0)
			useDequant = true

			for c := range 3 {
				want[c] = make([]float32, n)
				copy(want[c], s.block[c][:n])
			}

			v.dequantBlock(&s, tr, 0.7, 13, 0.31, 1.2, n, 0)

			for c := range 3 {
				for i, x := range want[c] {
					if s.block[c][i] != x {
						t.Fatalf("transform %d channel %d coefficient %d (q=%d): got %v, want %v",
							tr, c, i, s.coeffs[c][i], s.block[c][i], x)
					}
				}
			}
		}
	}
}

func TestTransposeAsmMatchesGo(t *testing.T) {
	if !useTranspose8 {
		t.Skip("no kernel compiled in")
	}

	r := rand.New(rand.NewPCG(13, 14))

	for _, size := range [][2]int{{8, 8}, {8, 16}, {16, 8}, {16, 16}, {32, 16}, {16, 32}, {32, 32}} {
		rows, cols := size[0], size[1]

		src := make([]float32, rows*cols)
		for i := range src {
			src[i] = r.Float32()
		}

		want := make([]float32, rows*cols)
		got := make([]float32, rows*cols)

		useTranspose8 = false
		transposeBlock(rows, cols, src, cols, want, rows)
		useTranspose8 = true

		transposeBlock(rows, cols, src, cols, got, rows)

		for i, v := range want {
			if got[i] != v {
				t.Fatalf("%dx%d sample %d: got %v, want %v", rows, cols, i, got[i], v)
			}
		}
	}
}

func TestQuantizeAsmMatchesGo(t *testing.T) {
	if !useQuant {
		t.Skip("no kernel compiled in")
	}

	r := rand.New(rand.NewPCG(23, 24))

	biasSets := [][4]float32{
		{0.9453, 0.9299, 0.9501, 0.145},
		{0.3, 0.62, 0.94, 0.5},
		{0.001, 1, 0.5, 2},
		{0, 0, 0, 0},
	}

	// Exact halves reach the rounding tie only when the matrix and the scale
	// cancel, which random tables never do.
	special := []float32{
		0, 0.5, -0.5, 1.5, -1.5, 2.5, -2.5, 1, -1, 0.49999997, -0.49999997,
		float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)),
		1 << 30, -1 << 30, 16777215.5, -16777215.5,
	}

	var s dctScratch

	for c := range 3 {
		s.coeffs[c] = make([]int32, maxCoeffArea)
		s.block[c] = make([]float32, maxCoeffArea)
	}

	for _, biases := range biasSets {
		v := varDCT{biases: biases, xdm: 0.8, bdm: 1.25}

		for _, unit := range []bool{false, true} {
			for i := range numQuantTables {
				n := quantSizeX[i] * quantSizeY[i] * blockSize
				v.dq.tables[i] = make([]float32, 3*n)

				for j := range v.dq.tables[i] {
					v.dq.tables[i][j] = r.Float32()*4 + 0.01

					if unit {
						v.dq.tables[i][j] = 1
					}
				}
			}

			for _, tr := range []hfTransform{hfDCT, hfDCT16X16, hfDCT32X32, hfDCT8X16} {
				cx, cy := tr.blocks()
				n := cx * cy * blockSize

				for round := range 4 {
					for c := range 3 {
						for i := range s.block[c][:n] {
							switch {
							case unit:
								s.block[c][i] = special[r.IntN(len(special))]
							case r.IntN(8) == 0:
								s.block[c][i] = special[r.IntN(len(special))]
							case r.IntN(6) == 0:
								s.block[c][i] = float32(r.NormFloat64()) * 1e4
							default:
								s.block[c][i] = float32(r.NormFloat64()) * 4
							}
						}
					}

					quant := uint32(1 + r.IntN(256))
					scale := float32(0.7)
					xcc, bcc := float32(0.31), float32(1.2)

					if unit {
						quant, scale, xcc, bcc = 1, 1, 0, 0
					}

					var want [3][]int32

					useQuant = false
					v.quantizeBlock(&s, tr, scale, quant, xcc, bcc, n, 0)
					useQuant = true

					for c := range 3 {
						want[c] = make([]int32, n)
						copy(want[c], s.coeffs[c][:n])
					}

					for c := range 3 {
						clear(s.coeffs[c][:n])
					}

					v.quantizeBlock(&s, tr, scale, quant, xcc, bcc, n, 0)

					for c := range 3 {
						for i, x := range want[c] {
							if s.coeffs[c][i] != x {
								t.Fatalf("biases %v unit %v transform %d round %d channel %d coefficient %d (in=%v): got %d, want %d",
									biases, unit, tr, round, c, i, s.block[c][i], s.coeffs[c][i], x)
							}
						}
					}
				}
			}
		}
	}
}

func TestFDCTColsAsmMatchesGo(t *testing.T) {
	if !useFDCTCols {
		t.Skip("no kernel compiled in")
	}

	r := rand.New(rand.NewPCG(31, 37))

	for _, n := range []int{8, 16, 32} {
		for _, m := range []int{8, 16, 24} {
			for _, stride := range []int{m, m + 8} {
				src := make([]float32, n*stride)
				want := make([]float32, n*stride)
				got := make([]float32, n*stride)
				tmp := make([]float32, 8*maxCoeffArea)

				for i := range src {
					switch r.IntN(8) {
					case 0:
						src[i] = 0
					case 1:
						src[i] = float32(r.NormFloat64()) * 1e5
					default:
						src[i] = float32(r.NormFloat64()) * 100
					}
				}

				useFDCTCols = false
				fdctColumns(n, m, src, stride, want, stride, tmp)
				useFDCTCols = true

				fdctColumns(n, m, src, stride, got, stride, tmp)

				for i := range want {
					if got[i] != want[i] {
						t.Fatalf("n %d m %d stride %d: sample %d is %v, want %v",
							n, m, stride, i, got[i], want[i])
					}
				}
			}
		}
	}

	// fdct2d runs the first pass in place, so the kernel must load before it stores.
	for _, dims := range [][2]int{{8, 8}, {8, 16}, {16, 8}, {32, 32}} {
		n := dims[0] * dims[1]

		a := make([]float32, n)
		b := make([]float32, n)
		scratch := make([]float32, 8*maxCoeffArea)

		for i := range a {
			a[i] = float32(r.NormFloat64()) * 50
		}

		copy(b, a)

		useFDCTCols = false
		fdct2d(dims[0], dims[1], a, scratch)
		useFDCTCols = true

		fdct2d(dims[0], dims[1], b, scratch)

		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("fdct2d %v: coefficient %d is %v, want %v", dims, i, b[i], a[i])
			}
		}
	}
}

func TestCbrtAsmMatchesGo(t *testing.T) {
	if !useCbrt {
		t.Skip("no kernel compiled in")
	}

	const stride = 16

	var (
		wg  sync.WaitGroup
		bad [16]uint64
	)

	for w := range 16 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			buf := make([]float32, 4096)
			want := make([]float32, 4096)

			for base := uint64(w) << 28; base < uint64(w+1)<<28; base += 4096 * stride {
				for i := range buf {
					buf[i] = math.Float32frombits(uint32(base + uint64(i)*stride))
					want[i] = cbrt32(buf[i])
				}

				cbrtBlock(buf)

				for i := range buf {
					g, x := buf[i], want[i]

					if g != x && !(g != g && x != x) {
						bad[w]++
					}
				}
			}
		}()
	}

	wg.Wait()

	total := uint64(0)
	for _, n := range bad {
		total += n
	}

	if total != 0 {
		t.Fatalf("%d inputs differ between the kernel and Go", total)
	}
}

func (a *arena) holds(b []float32) bool {
	for _, f := range a.free {
		if &f[0] == &b[0] {
			return true
		}
	}

	return false
}

// TestApplyEPFKeepsPlanes guards the ownership of the planes the filter swaps:
// an odd number of passes used to hand the live buffers back to the arena.
func TestApplyEPFKeepsPlanes(t *testing.T) {
	r := rand.New(rand.NewPCG(41, 43))

	for _, iters := range []uint32{1, 2, 3} {
		w, h := 40, 24

		var d decoder

		d.hdr.meta = defaultImageMetadata()

		f := &frame{}
		f.hdr.filter = defaultRestorationFilter()
		f.hdr.filter.epfIters = iters
		f.hdr.filter.epfSigmaForModular = 100

		planes := make([][]float32, 3)
		before := make([][]float32, 3)

		for c := range planes {
			planes[c] = d.arena.getDirty(w * h)

			for i := range planes[c] {
				planes[c][i] = r.Float32()
			}

			before[c] = slices.Clone(planes[c])
		}

		if err := d.applyEPF(f, planes, w, h, 3); err != nil {
			t.Fatalf("%d iterations: %v", iters, err)
		}

		for c, p := range planes {
			if d.arena.holds(p) {
				t.Fatalf("%d iterations: plane %d was returned to the arena", iters, c)
			}

			if slices.Equal(p, before[c]) {
				t.Fatalf("%d iterations: plane %d is unfiltered", iters, c)
			}
		}
	}
}

func packerInputs() ([]float32, []float32, []float32) {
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

	return vals[:n], vals[n : 2*n], vals[2*n:]
}

func TestNRGBA8AsmMatchesGo(t *testing.T) {
	if nrgba8Asm == nil {
		t.Skip("no nrgba8 kernel on this platform")
	}

	r, g, b := packerInputs()

	for _, w := range []int{len(r), 8, 13, 7} {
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

func TestRGB8AsmMatchesGo(t *testing.T) {
	if rgb8Asm == nil {
		t.Skip("no rgb8 kernel on this platform")
	}

	r, g, b := packerInputs()

	for _, w := range []int{len(r), 8, 13, 7, 16, 25} {
		got := make([]uint8, 3*w+1)
		got[3*w] = 0xa5
		rgb8Row(got[:3*w], r[:w], g[:w], b[:w])

		if got[3*w] != 0xa5 {
			t.Fatalf("w=%d: wrote past the row", w)
		}

		for x := range w {
			want := [3]uint8{to8(r[x]), to8(g[x]), to8(b[x])}
			if [3]uint8(got[x*3:x*3+3]) != want {
				t.Fatalf("w=%d x=%d (%v %v %v): got %v want %v", w, x, r[x], g[x], b[x], got[x*3:x*3+3], want)
			}
		}
	}
}
