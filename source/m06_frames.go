package main

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

type modelFrame struct {
	Handle string  `json:"handle"`
	Kind   string  `json:"kind"`
	Name   string  `json:"name"`
	MinX   float64 `json:"min_x"`
	MinY   float64 `json:"min_y"`
	MaxX   float64 `json:"max_x"`
	MaxY   float64 `json:"max_y"`
	Units  string  `json:"units"`
	Paper              string  `json:"paper"`
	AABBLongAxis       string  `json:"aabb_long_axis"`
	AxisEvidence       string  `json:"axis_evidence"`
	OrientationVerified bool   `json:"orientation_verified"`
}

func parseModelFrame(parts []string) (modelFrame, bool) {
	var frame modelFrame
	if len(parts) != 9 || parts[1] == "" {
		return frame, false
	}
	frame.Handle, frame.Kind, frame.Name, frame.Units = parts[1], parts[2], decodeXrefField(parts[3]), parts[8]
	if frame.Kind != "POLYLINE" && frame.Kind != "BLOCK" && frame.Kind != "XREF" {
		return frame, false
	}
	for i, target := range []*float64{&frame.MinX, &frame.MinY, &frame.MaxX, &frame.MaxY} {
		value, err := strconv.ParseFloat(parts[i+4], 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return frame, false
		}
		*target = value
	}
	width, height := frame.MaxX-frame.MinX, frame.MaxY-frame.MinY
	if width <= 0 || height <= 0 || math.IsInf(width, 0) || math.IsInf(height, 0) {
		return frame, false
	}
	if mm := frameUnitMM(frame.Units); mm > 0 {
		match := classifyFramePaper(width*mm, height*mm)
		frame.Paper = match.Paper
		frame.AABBLongAxis = match.AABBLongAxis
		frame.AxisEvidence = match.AxisEvidence
		frame.OrientationVerified = match.OrientationVerified
	}
	return frame, true
}

func frameUnitMM(unit string) float64 {
	switch strings.ToLower(unit) {
	case "millimeters":
		return 1
	case "centimeters":
		return 10
	case "meters":
		return 1000
	case "inches":
		return 25.4
	case "feet":
		return 304.8
	}
	return 0
}

type framePaperMatch struct {
	Paper               string
	AABBLongAxis        string
	AxisEvidence        string
	OrientationVerified bool
}

// classifyFramePaper reports paper size and the long axis of the supplied
// world-axis-aligned bounding box. It deliberately does NOT claim the source
// CAD frame's local extension axis or orientation: the current FRAME protocol
// carries extents only, not ordered local vertices or an OCS transform.
func classifyFramePaper(width, height float64) framePaperMatch {
	match := framePaperMatch{AxisEvidence: "WORLD_AABB_ONLY", OrientationVerified: false}
	if math.IsNaN(width) || math.IsInf(width, 0) || math.IsNaN(height) || math.IsInf(height, 0) || width <= 0 || height <= 0 {
		return match
	}
	long, short := math.Max(width, height), math.Min(width, height)
	if width >= height {
		match.AABBLongAxis = "WORLD_X"
	} else {
		match.AABBLongAxis = "WORLD_Y"
	}
	for _, base := range []struct {
		name        string
		long, short float64
	}{
		{"A0", 1189, 841}, {"A1", 841, 594}, {"A2", 594, 420}, {"A3", 420, 297},
	} {
		if math.Abs(short-base.short) > base.short*0.0125 {
			continue
		}
		for q := 0; q <= 8; q++ {
			want := base.long * (1 + float64(q)/4)
			if math.Abs(long-want) > want*0.005 {
				continue
			}
			if q == 0 {
				match.Paper = base.name
				return match
			}
			match.Paper = base.name + "+" + strconv.FormatFloat(float64(q)/4, 'f', -1, 64)
			return match
		}
	}
	return match
}

func matchFramePaper(width, height float64) string {
	return classifyFramePaper(width, height).Paper
}

func sortModelFrames(frames []modelFrame) []modelFrame {
	byReference := make(map[string][]modelFrame)
	for _, frame := range frames {
		if frame.Kind == "XREF" || frame.Kind == "BLOCK" {
			byReference[frame.Handle] = append(byReference[frame.Handle], frame)
		}
	}
	unique := frames[:0]
	positions := make(map[[4]float64]int, len(frames))
	for _, frame := range frames {
		inner := false
		for _, outer := range byReference[frame.Handle] {
			if isInnerFrameLine(frame, outer) {
				inner = true
				break
			}
		}
		if inner {
			continue
		}
		bounds := [4]float64{frame.MinX, frame.MinY, frame.MaxX, frame.MaxY}
		if at, exists := positions[bounds]; exists {
			if frame.Kind == "XREF" || frame.Kind == "BLOCK" && unique[at].Kind == "POLYLINE" {
				unique[at] = frame
			}
			continue
		}
		positions[bounds] = len(unique)
		unique = append(unique, frame)
	}
	frames = unique
	sort.SliceStable(frames, func(i, j int) bool {
		a, b := frames[i], frames[j]
		if a.MaxY != b.MaxY {
			return a.MaxY > b.MaxY
		}
		if a.MinX != b.MinX {
			return a.MinX < b.MinX
		}
		return a.Handle < b.Handle
	})
	return frames
}

func isInnerFrameLine(frame, outer modelFrame) bool {
	width, height := frame.MaxX-frame.MinX, frame.MaxY-frame.MinY
	outerW, outerH := outer.MaxX-outer.MinX, outer.MaxY-outer.MinY
	// A slightly inset, similarly sized outline within the SAME reference
	// is a border of that sheet. Separate sheets sharing a block stay intact.
	return width >= 0.85*outerW && height >= 0.85*outerH &&
		width < outerW && height < outerH &&
		frame.MinX > outer.MinX && frame.MinY > outer.MinY &&
		frame.MaxX < outer.MaxX && frame.MaxY < outer.MaxY
}
