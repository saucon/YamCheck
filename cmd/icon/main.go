// Command icon draws the app icon into an .iconset directory for iconutil.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: icon <dir.iconset>")
	}
	if err := write(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func write(dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil { // #nosec G703 -- build tool, path comes from the Makefile
		return err
	}
	for _, size := range []int{16, 32, 128, 256, 512} {
		for scale := 1; scale <= 2; scale++ {
			name := fmt.Sprintf("icon_%dx%d.png", size, size)
			if scale == 2 {
				name = fmt.Sprintf("icon_%dx%d@2x.png", size, size)
			}
			if err := writePNG(filepath.Join(dir, name), draw(size*scale)); err != nil {
				return err
			}
		}
	}
	return nil
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path) // #nosec G304 G703 -- build tool, path comes from the Makefile
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// draw paints two columns of text lines, one line differing in red and green.
func draw(size int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	unit := float64(size) / 32
	for y := range size {
		for x := range size {
			img.SetNRGBA(x, y, pixel(float64(x)/unit, float64(y)/unit))
		}
	}
	return img
}

func pixel(x, y float64) color.NRGBA {
	if !inRounded(x, y, 3, 3, 29, 29, 6) {
		return color.NRGBA{}
	}
	for column, left := range []float64{7, 17} {
		for row := range 4 {
			top := 8.5 + float64(row)*4
			if !inRounded(x, y, left, top, left+8, top+2.4, 1) {
				continue
			}
			switch {
			case row != 2:
				return color.NRGBA{R: 0x6a, G: 0x73, B: 0x85, A: 0xff}
			case column == 0:
				return color.NRGBA{R: 0xe8, G: 0x5d, B: 0x6c, A: 0xff}
			default:
				return color.NRGBA{R: 0x4c, G: 0xc3, B: 0x7d, A: 0xff}
			}
		}
	}
	return color.NRGBA{R: 0x1e, G: 0x21, B: 0x28, A: 0xff}
}

func inRounded(x, y, x0, y0, x1, y1, r float64) bool {
	if x < x0 || x >= x1 || y < y0 || y >= y1 {
		return false
	}
	dx := max(x0+r-x, x-(x1-r), 0)
	dy := max(y0+r-y, y-(y1-r), 0)
	return dx*dx+dy*dy <= r*r
}
