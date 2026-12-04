package scrub

import "testing"

func TestOverlap(t *testing.T) {
	l := func(start int64, interval, frames int32) Layout {
		return Layout{StartMs: start, IntervalMs: interval, Frames: frames}
	}
	if _, _, ok := overlap([]Layout{l(100_000, 1000, 100), l(0, 1000, 100), l(0, 36_000, 100)}); ok {
		t.Fatal("sheets that meet overlap")
	}
	if a, b, ok := overlap([]Layout{l(0, 36_000, 100), l(0, 1000, 100), l(99_000, 1000, 100)}); !ok || a != 1 || b != 2 {
		t.Fatalf("overlap = %d %d %v", a, b, ok)
	}
	if _, _, ok := overlap(nil); ok {
		t.Fatal("nothing overlaps")
	}
}
