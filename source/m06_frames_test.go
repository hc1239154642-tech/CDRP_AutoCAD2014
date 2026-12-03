package main

import (
	"math"
	"testing"
)

func TestA2Plus05EdgeSpecificSizeTolerance(t *testing.T) {
	cases := []struct {
		name         string
		width, height float64
		want         string
	}{
		{"A2 exact", 594, 420, "A2"},
		{"A2 plus 0.5 exact", 891, 420, "A2+0.5"},
		{"short edge one percent", 891, 424.2, "A2+0.5"},
		{"short edge at 1.25 percent", 891, 425.25, "A2+0.5"},
		{"short edge above 1.25 percent", 891, 425.26, ""},
		{"long edge just within 0.5 percent", 895.45, 420, "A2+0.5"},
		{"long edge above 0.5 percent", 895.5, 420, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchFramePaper(tc.width, tc.height); got != tc.want {
				t.Fatalf("matchFramePaper(%g,%g)=%q, want %q", tc.width, tc.height, got, tc.want)
			}
		})
	}
}


func TestA2Plus05AABBLongAxisIsExplicitButNotOrientationProof(t *testing.T) {
	for _, tc := range []struct {
		name, axis string
		width, height float64
	}{
		{"long edge on world X", "WORLD_X", 891, 420},
		{"long edge on world Y", "WORLD_Y", 420, 891},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyFramePaper(tc.width, tc.height)
			if got.Paper != "A2+0.5" {
				t.Fatalf("Paper=%q, want A2+0.5", got.Paper)
			}
			if got.AABBLongAxis != tc.axis {
				t.Fatalf("AABBLongAxis=%q, want %q", got.AABBLongAxis, tc.axis)
			}
			if got.AxisEvidence != "WORLD_AABB_ONLY" || got.OrientationVerified {
				t.Fatalf("AABB-only evidence was incorrectly promoted: %+v", got)
			}
		})
	}
}

func TestParseModelFrameMarksAABBOrientationUnverified(t *testing.T) {
	parts := []string{"FRAME", "10", "XREF", "A2 TK", "0", "0", "891", "420", "Millimeters"}
	got, ok := parseModelFrame(parts)
	if !ok {
		t.Fatal("expected valid FRAME record")
	}
	if got.Paper != "A2+0.5" || got.AABBLongAxis != "WORLD_X" {
		t.Fatalf("unexpected frame classification: %+v", got)
	}
	if got.AxisEvidence != "WORLD_AABB_ONLY" || got.OrientationVerified {
		t.Fatalf("FRAME extents must not be represented as verified local orientation: %+v", got)
	}
}

func TestClassifyFramePaperRejectsNonFiniteAndDegenerateDimensions(t *testing.T) {
	for _, tc := range []struct {
		name string
		width, height float64
	}{
		{"nan", math.NaN(), 420},
		{"infinity", math.Inf(1), 420},
		{"zero", 0, 420},
		{"negative", 891, -420},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := classifyFramePaper(tc.width, tc.height)
			if got.Paper != "" || got.AABBLongAxis != "" {
				t.Fatalf("invalid dimensions classified: %+v", got)
			}
		})
	}
}
