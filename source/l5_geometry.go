package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Shared two-dimensional geometry primitives for evidence-only M04 previews.
// They are not CAD write commands and do not authorize transformations.
type L5Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}
type L5Rect struct {
	MinX float64 `json:"min_x"`
	MinY float64 `json:"min_y"`
	MaxX float64 `json:"max_x"`
	MaxY float64 `json:"max_y"`
}

func l5Finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func l5XY(value string) (L5Point, error) {
	parts := strings.Split(value, ",")
	if len(parts) != 3 {
		return L5Point{}, fmt.Errorf("坐标缺失/格式错误: %q", value)
	}
	x, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil || !l5Finite(x) {
		return L5Point{}, errors.New("X 非法")
	}
	y, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || !l5Finite(y) {
		return L5Point{}, errors.New("Y 非法")
	}
	z, err := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	if err != nil || !l5Finite(z) || math.Abs(z) > 1e-7 {
		return L5Point{}, errors.New("非 XY 平面或 Z 不明，不能生成二维坐标")
	}
	return L5Point{X: x, Y: y}, nil
}

func l5Corner(origin, base L5Point, scaleX, scaleY, angle, x, y float64) L5Point {
	dx := (x - base.X) * scaleX
	dy := (y - base.Y) * scaleY
	c, s := math.Cos(angle), math.Sin(angle)
	return L5Point{X: origin.X + dx*c - dy*s, Y: origin.Y + dx*s + dy*c}
}


var l5Papers = []struct {
	name string
	w, h float64
}{
	{"A0", 1189, 841},
	{"A1", 841, 594},
	{"A2", 594, 420},
	{"A2+0.5", 891, 420},
	{"A3", 420, 297},
	{"A4", 297, 210},
}

// l5Paper is only a candidate paper-size match. It does not verify PC3 media,
// orientation, printable margins, plot origin, or AutoCAD viewport behavior.
func l5PaperDimensionMatch(actual, expected, relativeTolerance float64) bool {
	return l5Finite(actual) && l5Finite(expected) && expected > 0 &&
		math.Abs(actual-expected) <= expected*relativeTolerance
}

func l5Paper(w, h, mmPerUnit, scale float64) (string, string) {
	if !l5Finite(w) || !l5Finite(h) || !l5Finite(mmPerUnit) || !l5Finite(scale) ||
		w <= 0 || h <= 0 || mmPerUnit <= 0 || scale <= 0 {
		return "", ""
	}
	a, b := w*mmPerUnit/scale, h*mmPerUnit/scale
	for _, paper := range l5Papers {
		// Product drawing rule: long edge ±0.50%; short edge ±1.25%.
		if l5PaperDimensionMatch(a, paper.w, 0.005) && l5PaperDimensionMatch(b, paper.h, 0.0125) {
			return paper.name, "LANDSCAPE"
		}
		if l5PaperDimensionMatch(a, paper.h, 0.0125) && l5PaperDimensionMatch(b, paper.w, 0.005) {
			return paper.name, "PORTRAIT"
		}
	}
	return "", ""
}
