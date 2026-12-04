// Package scrub keeps the scrub sheets of a version: JPEGs of frames in a grid that the UI and
// search use to show a frame for a time. Flows makes them and writes them to mounted storage;
// this package registers them, reading each sheet's layout from its JPEG comment.
package scrub

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // image.DecodeConfig reads the sheet's size
	"sort"
)

// Format is the version of the comment's JSON this package reads.
const Format = 1

// Layout is the JSON in a sheet's JPEG comment, for example
// {"scrub":1,"startMs":0,"intervalMs":1000,"frames":96,"columns":10,"rows":10,"tileWidth":240,"tileHeight":136}.
// Tile i, counted row by row from the top left, shows the frame at startMs + i*intervalMs.
type Layout struct {
	Scrub      int   `json:"scrub"`
	StartMs    int64 `json:"startMs"`
	IntervalMs int32 `json:"intervalMs"`
	Frames     int32 `json:"frames"`
	Columns    int32 `json:"columns"`
	Rows       int32 `json:"rows"`
	TileWidth  int32 `json:"tileWidth"`
	TileHeight int32 `json:"tileHeight"`
}

// maxTiles bounds a grid, so the arithmetic below cannot overflow.
const maxTiles = 10_000

// EndMs is the time just after the sheet's last frame.
func (l Layout) EndMs() int64 { return l.StartMs + int64(l.Frames)*int64(l.IntervalMs) }

// ReadLayout reads the layout of a sheet from its JPEG bytes and checks it against the picture.
func ReadLayout(jpeg []byte) (Layout, error) {
	comment, err := scrubComment(jpeg)
	if err != nil {
		return Layout{}, err
	}
	var l Layout
	if err := json.Unmarshal(comment, &l); err != nil {
		return Layout{}, fmt.Errorf("the scrub comment is not valid JSON: %w", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(jpeg))
	if err != nil {
		return Layout{}, fmt.Errorf("not a readable JPEG: %w", err)
	}
	return l, l.check(cfg.Width, cfg.Height)
}

func (l Layout) check(width, height int) error {
	switch {
	case l.Scrub != Format:
		return fmt.Errorf("scrub format %d is not %d", l.Scrub, Format)
	case l.StartMs < 0:
		return errors.New("startMs must not be negative")
	case l.IntervalMs <= 0:
		return errors.New("intervalMs must be positive")
	case l.Columns <= 0 || l.Rows <= 0 || l.TileWidth <= 0 || l.TileHeight <= 0:
		return errors.New("columns, rows, tileWidth and tileHeight must be positive")
	case int64(l.Columns)*int64(l.Rows) > maxTiles:
		return fmt.Errorf("more than %d tiles", maxTiles)
	case l.Frames <= 0 || l.Frames > l.Columns*l.Rows:
		return errors.New("frames must be between 1 and columns*rows")
	case int64(l.Columns)*int64(l.TileWidth) != int64(width) || int64(l.Rows)*int64(l.TileHeight) != int64(height):
		return fmt.Errorf("a grid of %dx%d tiles of %dx%d is not the picture's %dx%d",
			l.Columns, l.Rows, l.TileWidth, l.TileHeight, width, height)
	}
	return nil
}

// scrubComment is the first COM segment before the image data that is a JSON object with a
// "scrub" key. Other comments (an encoder's name) are skipped.
func scrubComment(b []byte) ([]byte, error) {
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xD8 {
		return nil, errors.New("not a JPEG")
	}
	for i := 2; i+1 < len(b); {
		if b[i] != 0xFF {
			return nil, errors.New("a broken JPEG")
		}
		marker := b[i+1]
		i += 2
		switch {
		case marker == 0xFF: // fill byte
			i--
			continue
		case marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7): // no length
			continue
		case marker == 0xDA || marker == 0xD9: // image data or end: no comment came first
			return nil, errors.New("no scrub comment in the JPEG")
		}
		if i+2 > len(b) {
			return nil, errors.New("a broken JPEG")
		}
		n := int(binary.BigEndian.Uint16(b[i:]))
		if n < 2 || i+n > len(b) {
			return nil, errors.New("a broken JPEG")
		}
		if marker == 0xFE {
			payload := b[i+2 : i+n]
			var probe map[string]json.RawMessage
			if json.Unmarshal(payload, &probe) == nil && probe["scrub"] != nil {
				return payload, nil
			}
		}
		i += n
	}
	return nil, errors.New("no scrub comment in the JPEG")
}

// overlap finds two layouts of one interval whose times overlap, and returns their indexes.
func overlap(layouts []Layout) (int, int, bool) {
	order := make([]int, len(layouts))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		la, lb := layouts[order[a]], layouts[order[b]]
		if la.IntervalMs != lb.IntervalMs {
			return la.IntervalMs < lb.IntervalMs
		}
		return la.StartMs < lb.StartMs
	})
	for k := 1; k < len(order); k++ {
		prev, cur := layouts[order[k-1]], layouts[order[k]]
		if prev.IntervalMs == cur.IntervalMs && cur.StartMs < prev.EndMs() {
			return order[k-1], order[k], true
		}
	}
	return 0, 0, false
}

// WithComment returns the JPEG with the layout as its scrub comment, right after the start
// marker. Flows writes sheets the same way; dev data and tests use this.
func WithComment(jpeg []byte, l Layout) ([]byte, error) {
	if len(jpeg) < 2 || jpeg[0] != 0xFF || jpeg[1] != 0xD8 {
		return nil, errors.New("not a JPEG")
	}
	l.Scrub = Format
	payload, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(jpeg)+4+len(payload))
	out = append(out, 0xFF, 0xD8, 0xFF, 0xFE)
	out = binary.BigEndian.AppendUint16(out, uint16(len(payload)+2))
	out = append(out, payload...)
	return append(out, jpeg[2:]...), nil
}

// Grid is the number of tiles a side of every sheet has.
const Grid = 10

// Plan lays out the sheets of a video as decided on 2026-11-11 (docs/log.md): one coarse sheet
// of up to 100 frames spread over the whole video, never closer than frameMs, and for videos
// longer than 100 s one frame a second on as many sheets as it takes.
func Plan(durationMs int64, frameMs, tileWidth, tileHeight int32) []Layout {
	if durationMs <= 0 || frameMs <= 0 {
		return nil
	}
	sheet := func(start int64, interval int32, frames int64) Layout {
		return Layout{Scrub: Format, StartMs: start, IntervalMs: interval, Frames: int32(frames),
			Columns: Grid, Rows: Grid, TileWidth: tileWidth, TileHeight: tileHeight}
	}
	interval := max(int32(min(durationMs/(Grid*Grid), 1<<30)), frameMs)
	out := []Layout{sheet(0, interval, max(min(durationMs/int64(interval), Grid*Grid), 1))}
	const fine = 1000
	if durationMs <= Grid*Grid*fine {
		return out
	}
	frames := (durationMs + fine - 1) / fine
	for start := int64(0); start < frames; start += Grid * Grid {
		out = append(out, sheet(start*fine, fine, min(frames-start, Grid*Grid)))
	}
	return out
}
