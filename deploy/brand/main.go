// Command brand exports the approved two-cell artwork into mygo's PNGs.
// Run from the repository root with go run ./deploy/brand.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

func main() {
	raw, err := os.ReadFile("docs/media/design/woody-bullseye.png")
	if err != nil {
		log.Fatal(err)
	}
	sheet, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		log.Fatal(err)
	}
	if sheet.Bounds().Size() != image.Pt(1774, 887) {
		log.Fatal("unexpected artwork size; check the two icon frames before exporting")
	}

	// Center the actual silhouettes, not the unequal transparent margins.
	woody := iconFrame(sheet, image.Pt(448, 446), 892)
	bullseye := iconFrame(sheet, image.Pt(1328, 460), 928)
	write("cmd/woody-ui/resources/icon.png", woody)
	write("resources/icon.png", bullseye)

	// Android masks the central 66 dp of a 108 dp adaptive foreground.
	// Leave enough room for the ears and tail under a circular mask.
	fg := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	draw.CatmullRom.Scale(fg, image.Rect(215, 215, 809, 809), bullseye, bullseye.Bounds(), draw.Src, nil)
	write("cmd/woody-companion/bullseye-foreground.png", fg)

	compact, err := os.ReadFile("internal/app/assets/svg/color/woody-mark-color.svg")
	if err != nil {
		log.Fatal(err)
	}
	write("internal/app/assets/brand/icon.png", ui.MustParseSVG(compact).Image(96, 96, nil))
}

func iconFrame(sheet image.Image, center image.Point, size int) image.Image {
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.Draw(src, src.Bounds(), sheet, center.Sub(image.Pt(size/2, size/2)), draw.Src)
	// Suppress faint transparency noise in the empty space between marks.
	for i := 0; i < len(src.Pix); i += 4 {
		if src.Pix[i+3] < 10 {
			clear(src.Pix[i : i+4])
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	draw.CatmullRom.Scale(out, out.Bounds(), src, src.Bounds(), draw.Src, nil)
	return out
}

func write(path string, img image.Image) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Println(path)
}
