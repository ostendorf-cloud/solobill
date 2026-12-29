// SPDX-License-Identifier: Elastic-2.0

package logo

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestBusyLogoProcessingHonorsCancellation(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	processing <- struct{}{}
	t.Cleanup(func() { <-processing })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err := new(Service).check(ctx, buf.Bytes())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting for logo processing: %v", err)
	}
}

func TestScaleLogoStripEdges(t *testing.T) {
	t.Parallel()
	src := image.NewNRGBA(image.Rect(0, 0, 131, 197))
	for y := 0; y < 197; y++ {
		for x := 0; x < 131; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), A: 128})
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, 65, 98))
	scaleLogo(dst, src)
	for y := 0; y < 98; y++ {
		for x := 0; x < 65; x++ {
			c := dst.NRGBAAt(x, y)
			if c.A != 128 || int(c.R) < 2*x-1 || int(c.R) > 2*x+2 || int(c.G) < 2*y-1 || int(c.G) > 2*y+2 {
				t.Fatalf("unexpected pixel at (%d,%d): %v", x, y, c)
			}
		}
	}
}

func BenchmarkScaleLogo(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 4000, 4000))
	b.ReportAllocs()
	for b.Loop() {
		scaleLogo(image.NewNRGBA(image.Rect(0, 0, 2400, 2400)), src)
	}
}
