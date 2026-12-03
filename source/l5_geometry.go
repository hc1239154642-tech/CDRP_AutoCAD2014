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
