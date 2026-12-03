package main

import (
	"math"
	"testing"
)

func TestL5PaperRecognizesA2PlusHalfLongEdge(t *testing.T) {
	name, orientation := l5Paper(891, 420, 1, 1)
	if name != "A2+0.5" || orientation != "LANDSCAPE" {
		t.Fatalf("891x420 must be A2+0.5 landscape, got %q %q", name, orientation)
	}
	name, orientation = l5Paper(420, 891, 1, 1)
	if name != "A2+0.5" || orientation != "PORTRAIT" {
		t.Fatalf("420x891 must be A2+0.5 portrait, got %q %q", name, orientation)
	}
	if name, _ = l5Paper(891, 420, 0, 1); name != "" {
		t.Fatal("unknown units must not match a paper size")
	}
	if name, _ = l5Paper(math.NaN(), 420, 1, 1); name != "" {
		t.Fatal("non-finite dimensions must not match a paper size")
	}
}

func TestL5GeometryRejectsNonXYAndMapsRotatedCorners(t *testing.T) {
	if _, err := l5XY("0,0,0.01"); err == nil {
		t.Fatal("non-XY point accepted")
	}
	p := l5Corner(L5Point{X: 10, Y: 20}, L5Point{X: 0, Y: 0}, 2, 2, math.Pi/2, 5, 0)
	if math.Abs(p.X-10) > 1e-8 || math.Abs(p.Y-30) > 1e-8 {
		t.Fatalf("rotated scaled corner wrong: %+v", p)
	}
}


func TestL5PaperUsesLongAndShortEdgeToleranceIndependently(t *testing.T) {
	// A2+0.5 short edge differs by 1.01%, within 1.25%; long edge is exact.
	name, orientation := l5Paper(891, 420*(1-0.0101), 1, 1)
	if name != "A2+0.5" || orientation != "LANDSCAPE" {
		t.Fatalf("short edge 1.01%% deviation should remain within tolerance: %q %q", name, orientation)
	}
	// Long edge deviation above 0.50% must be rejected even if short edge is exact.
	if name, _ = l5Paper(891*(1+0.006), 420, 1, 1); name != "" {
		t.Fatalf("long edge 0.60%% deviation exceeded tolerance but matched %q", name)
	}
	// Short edge deviation above 1.25% must be rejected.
	if name, _ = l5Paper(891, 420*(1+0.013), 1, 1); name != "" {
		t.Fatalf("short edge 1.30%% deviation exceeded tolerance but matched %q", name)
	}
	// The same independent tolerances apply after a 90-degree orientation swap.
	if name, orientation = l5Paper(420*(1-0.0101), 891, 1, 1); name != "A2+0.5" || orientation != "PORTRAIT" {
		t.Fatalf("portrait short-edge tolerance failed: %q %q", name, orientation)
	}
}
