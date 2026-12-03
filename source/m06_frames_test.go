package main

import "testing"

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
