package jxl

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestPlanesImage checks that the direct planes-to-image path gives the
// same image as interleaving the samples and running toImage.
func TestPlanesImage(t *testing.T) {
	files, _ := filepath.Glob("testdata/streams/*.jxl")
	bench, _ := filepath.Glob("testdata/bench/*.jxl")
	files = append(files, bench...)

	direct := 0

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}

		got, _, err := DecodeColor(bytes.NewReader(data))
		if err != nil {
			continue
		}

		d, err := newDecoder(bytes.NewReader(data), options(nil))
		if err != nil {
			t.Fatal(err)
		}

		if d.planesDirect() {
			direct++
		}

		var want image.Image

		err = d.decodeFrames(true, func(s []float32, _ float64) (bool, error) {
			want, err = d.toImage(s)

			return false, err
		})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: direct image differs from the interleaved one", f)
		}
	}

	if direct == 0 {
		t.Fatal("no stream took the direct path")
	}
}
