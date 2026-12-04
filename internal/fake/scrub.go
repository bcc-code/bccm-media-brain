package fake

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"

	"github.com/bcc-media/mediabrain/internal/scrub"
)

// ScrubSheet draws a sheet for the layout, with its scrub comment. Each tile gets a colour from
// its time and a bar whose length is its place on the sheet, so scrubbing shows that the right
// tile is picked. Unused tiles stay black, as in a real sheet.
func ScrubSheet(l scrub.Layout) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, int(l.Columns*l.TileWidth), int(l.Rows*l.TileHeight)))
	for i := int32(0); i < l.Frames; i++ {
		x0, y0 := int((i%l.Columns)*l.TileWidth), int((i/l.Columns)*l.TileHeight)
		t := l.StartMs + int64(i)*int64(l.IntervalMs)
		c := color.RGBA{R: uint8(t / 1000 * 37), G: uint8(t / 60000 * 53), B: uint8(90 + i%120), A: 255}
		bar := int(int64(i+1) * int64(l.TileWidth) / int64(l.Columns*l.Rows))
		for y := 0; y < int(l.TileHeight); y++ {
			for x := 0; x < int(l.TileWidth); x++ {
				px := c
				if y >= int(l.TileHeight)-6 && x < bar {
					px = color.RGBA{R: 255, G: 255, B: 255, A: 255}
				}
				img.SetRGBA(x0+x, y0+y, px)
			}
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 75}); err != nil {
		return nil, err
	}
	return scrub.WithComment(buf.Bytes(), l)
}
