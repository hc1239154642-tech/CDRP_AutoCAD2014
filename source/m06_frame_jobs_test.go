package main

import "testing"

func TestModelPlotMatchesMixedPaperAndScaleOverrides(t *testing.T) {
	source := frameSource{Checksum: "sha", Frames: []modelFrame{
		{MaxX: 594, MaxY: 420, Units: "Millimeters"},
		{MaxX: 42000, MaxY: 103950, Units: "Millimeters"},
		{MaxX: 610, MaxY: 420, Units: "Millimeters"},
	}}
	media := []plotMedia{
		{Name: "A2 margins", Width: 594, Height: 420, PrintWidth: 580, PrintHeight: 410},
		{Name: "A2 full bleed", Width: 594, Height: 420, PrintWidth: 594, PrintHeight: 420},
		{Name: "A2+0.75 full bleed", Width: 1039.5, Height: 420, PrintWidth: 1039.5, PrintHeight: 420},
	}
	plan := buildFramePlotPlan("mixed.dwg", source, media, "1:1", "", "model-pdf", map[int]string{2: "1:100"}, nil)
	if len(plan.Pages) != 3 ||
		plan.Pages[0].Media.Name != "A2 full bleed" || plan.Pages[0].Scale != "1:1" ||
		plan.Pages[1].Media.Name != "A2+0.75 full bleed" || !plan.Pages[1].Rotate ||
		plan.Pages[1].RequestedScale != "1:100" || plan.Pages[1].Scale != "0.01:1" ||
		plan.Pages[2].Error == "" {
		t.Fatalf("unexpected plot plan: %+v", plan)
	}
	omitted := buildFramePlotPlan("mixed.dwg", source, media, "fit", "", "model-pdf", nil, map[int]bool{2: true, 3: true})
	if len(omitted.Pages) != 1 || omitted.Pages[0].Media.Name != "A2 margins" || omitted.Pages[0].Scale != "fit" {
		t.Fatalf("unexpected selected fit plan: %+v", omitted)
	}
}

func TestModelPNGChoosesRasterAspectAndOrientation(t *testing.T) {
	source := frameSource{Checksum: "sha", Frames: []modelFrame{{MaxX: 400, MaxY: 800}}}
	media := []plotMedia{
		{Name: "paper", Width: 420, Height: 594},
		{Name: "square", Width: 3000, Height: 3000, Pixels: true},
		{Name: "wide", Width: 3000, Height: 1500, Pixels: true},
		{Name: "too large", Width: 10000, Height: 5000, Pixels: true},
	}
	plan := buildFramePlotPlan("a.dwg", source, media, "fit", "", "model-png", nil, nil)
	if len(plan.Pages) != 1 || plan.Pages[0].Media.Name != "wide" || !plan.Pages[0].Rotate || plan.Pages[0].Scale != "fit" {
		t.Fatalf("unexpected raster plan: %+v", plan)
	}
}
