package scrub_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/bcc-media/mediabrain/internal/fake"
	"github.com/bcc-media/mediabrain/internal/scrub"
)

func layout() scrub.Layout {
	return scrub.Layout{Scrub: 1, StartMs: 0, IntervalMs: 1000, Frames: 96, Columns: 10, Rows: 10, TileWidth: 24, TileHeight: 14}
}

func plainJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withSegment puts a segment right after the start marker.
func withSegment(j []byte, marker byte, payload []byte) []byte {
	out := []byte{0xFF, 0xD8, 0xFF, marker}
	out = binary.BigEndian.AppendUint16(out, uint16(len(payload)+2))
	out = append(out, payload...)
	return append(out, j[2:]...)
}

func TestReadLayoutRoundTrip(t *testing.T) {
	want := layout()
	sheet, err := fake.ScrubSheet(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := scrub.ReadLayout(sheet)
	if err != nil || got != want {
		t.Fatalf("ReadLayout = %+v, %v; want %+v", got, err, want)
	}
	if got.EndMs() != 96_000 {
		t.Fatalf("EndMs = %d", got.EndMs())
	}
	// Other comments before it, and segments with no length, are skipped.
	other := withSegment(sheet, 0xFE, []byte("Lavc60 encoder"))
	other = append([]byte{0xFF, 0xD8, 0xFF, 0xFF, 0xD0}, other[2:]...)
	if got, err := scrub.ReadLayout(other); err != nil || got != want {
		t.Fatalf("after another comment = %+v, %v", got, err)
	}
}

func TestReadLayoutRefuses(t *testing.T) {
	good := layout()
	img := plainJPEG(t, 240, 140)
	with := func(l scrub.Layout) []byte {
		b, err := scrub.WithComment(img, l)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	bad := func(change func(*scrub.Layout)) []byte {
		l := good
		change(&l)
		return with(l)
	}
	for name, c := range map[string]struct {
		data []byte
		want string
	}{
		"empty":          {nil, "not a JPEG"},
		"png":            {[]byte("\x89PNG\r\n"), "not a JPEG"},
		"no comment":     {img, "no scrub comment"},
		"other comment":  {withSegment(img, 0xFE, []byte(`{"note":1}`)), "no scrub comment"},
		"bad JSON":       {withSegment(img, 0xFE, []byte(`{"scrub":1,"frames":"x"}`)), "not valid JSON"},
		"truncated":      {img[:30], "broken"},
		"no marker":      {append([]byte{0xFF, 0xD8, 0x00}, img[2:]...), "broken"},
		"short length":   {[]byte{0xFF, 0xD8, 0xFF, 0xFE, 0x00, 0x01}, "broken"},
		"cut length":     {[]byte{0xFF, 0xD8, 0xFF, 0xFE, 0x00}, "broken"},
		"not decodable":  {withSegment([]byte{0xFF, 0xD8, 0xFF, 0xD9}, 0xFE, []byte(`{"scrub":1}`)), "not a readable JPEG"},
		"format":         {bad(func(l *scrub.Layout) {}), ""},
		"start":          {bad(func(l *scrub.Layout) { l.StartMs = -1 }), "startMs"},
		"interval":       {bad(func(l *scrub.Layout) { l.IntervalMs = 0 }), "intervalMs"},
		"columns":        {bad(func(l *scrub.Layout) { l.Columns = 0 }), "columns"},
		"too many tiles": {bad(func(l *scrub.Layout) { l.Columns, l.TileWidth = 2400, 1 }), "tiles"},
		"no frames":      {bad(func(l *scrub.Layout) { l.Frames = 0 }), "frames"},
		"frames":         {bad(func(l *scrub.Layout) { l.Frames = 101 }), "frames"},
		"width":          {bad(func(l *scrub.Layout) { l.TileWidth = 25 }), "is not the picture's 240x140"},
		"height":         {bad(func(l *scrub.Layout) { l.TileHeight = 15 }), "is not the picture's"},
	} {
		_, err := scrub.ReadLayout(c.data)
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	// Only format 1 is read.
	b := withSegment(img, 0xFE, []byte(`{"scrub":2,"intervalMs":1000,"frames":96,"columns":10,"rows":10,"tileWidth":24,"tileHeight":14}`))
	if _, err := scrub.ReadLayout(b); err == nil || !strings.Contains(err.Error(), "format 2") {
		t.Errorf("format 2 = %v", err)
	}
	if _, err := scrub.WithComment([]byte("GIF89a"), good); err == nil {
		t.Error("a comment was added to a GIF")
	}
}

func TestPlan(t *testing.T) {
	for _, c := range []struct {
		name       string
		durationMs int64
		want       []scrub.Layout
	}{
		{"nothing", 0, nil},
		{"a few frames", 120, []scrub.Layout{{IntervalMs: 40, Frames: 3}}},
		{"ten seconds", 10_000, []scrub.Layout{{IntervalMs: 100, Frames: 100}}},
		{"exactly 100 s", 100_000, []scrub.Layout{{IntervalMs: 1000, Frames: 100}}},
		{"just over", 100_500, []scrub.Layout{{IntervalMs: 1005, Frames: 100}, {IntervalMs: 1000, Frames: 100}, {StartMs: 100_000, IntervalMs: 1000, Frames: 1}}},
		{"an hour", 3_600_000, append([]scrub.Layout{{IntervalMs: 36_000, Frames: 100}}, hourOfFine()...)},
	} {
		got := scrub.Plan(c.durationMs, 40, 240, 136)
		if len(got) != len(c.want) {
			t.Errorf("%s: %d sheets, want %d", c.name, len(got), len(c.want))
			continue
		}
		for i, w := range c.want {
			w.Scrub, w.Columns, w.Rows, w.TileWidth, w.TileHeight = 1, 10, 10, 240, 136
			if got[i] != w {
				t.Errorf("%s: sheet %d = %+v, want %+v", c.name, i, got[i], w)
			}
		}
	}
}

func hourOfFine() []scrub.Layout {
	var out []scrub.Layout
	for k := int64(0); k < 36; k++ {
		out = append(out, scrub.Layout{StartMs: k * 100_000, IntervalMs: 1000, Frames: 100})
	}
	return out
}

func TestFrameAt(t *testing.T) {
	sheet := func(id string, start int64, interval, frames int32) scrub.Sheet {
		var s scrub.Sheet
		s.ID, s.StartMs, s.IntervalMs, s.Frames, s.Columns, s.Rows, s.TileWidth, s.TileHeight = id, start, interval, frames, 10, 10, 240, 136
		return s
	}
	// Coarse first, then by time, as the API gives them.
	sheets := []scrub.Sheet{sheet("coarse", 0, 2500, 100), sheet("fine0", 0, 1000, 100), sheet("fine1", 100_000, 1000, 50)}
	for _, c := range []struct {
		t           int64
		sheet       string
		index, x, y int32
		timeMs      int64
		none        bool
	}{
		{t: 0, sheet: "fine0", timeMs: 0},
		{t: 12_345, sheet: "fine0", index: 12, x: 480, y: 136, timeMs: 12_000},
		{t: 100_000, sheet: "fine1", timeMs: 100_000},
		{t: 149_999, sheet: "fine1", index: 49, x: 2160, y: 544, timeMs: 149_000},
		// Past the fine sheets, the coarse sheet still covers it.
		{t: 200_000, sheet: "coarse", index: 80, x: 0, y: 1088, timeMs: 200_000},
		{t: 250_000, none: true},
		{t: -1, none: true},
	} {
		f, ok := scrub.FrameAt(sheets, c.t)
		if c.none {
			if ok {
				t.Errorf("%d: %+v, want none", c.t, f)
			}
			continue
		}
		if !ok || f.Sheet.ID != c.sheet || f.Index != c.index || f.X != c.x || f.Y != c.y || f.TimeMs != c.timeMs {
			t.Errorf("%d: %s %d (%d,%d) %d, want %+v", c.t, f.Sheet.ID, f.Index, f.X, f.Y, f.TimeMs, c)
		}
	}
	if s := sheet("SC-1", 0, 1, 1); s.URL() != "/media/scrub/SC-1" {
		t.Errorf("URL = %q", s.URL())
	}
}
