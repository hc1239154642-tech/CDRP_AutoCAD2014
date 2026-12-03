package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type frameSource struct {
	Frames          []modelFrame
	Checksum, Error string
}
type framePage struct {
	modelFrame
	Index          int       `json:"index"`
	RequestedScale string    `json:"requested_scale"`
	Media          plotMedia `json:"media"`
	Rotate         bool      `json:"rotate"`
	Scale          string    `json:"scale"`
	Error          string    `json:"error,omitempty"`
}
type framePlotPlan struct {
	File     string      `json:"file"`
	Pages    []framePage `json:"pages"`
	Error    string      `json:"error,omitempty"`
	checksum string
}

func buildFramePlotPlan(file string, source frameSource, media []plotMedia, scale, unit, scope string, overrides map[int]string, excluded map[int]bool) framePlotPlan {
	plan := framePlotPlan{File: file, checksum: source.Checksum}
	if source.Error != "" {
		plan.Error = "图框识别未完成：" + source.Error
		return plan
	}
	if len(source.Frames) == 0 || source.Checksum == "" {
		plan.Error = "没有可用的图框扫描记录"
		return plan
	}
	for index, frame := range source.Frames {
		if excluded[index+1] {
			continue
		}
		page := framePage{modelFrame: frame, Index: index + 1}
		pageScale := scale
		if override := overrides[index+1]; override != "" {
			pageScale = override
		}
		page.RequestedScale = pageScale
		width, height := frame.MaxX-frame.MinX, frame.MaxY-frame.MinY
		if scope == "model-png" {
			page.Scale = "fit"
			page.RequestedScale = "fit"
			page.Media, page.Rotate = bestRasterMedia(media, width, height)
		} else {
			mm := frameUnitMM(frame.Units)
			if mm == 0 {
				mm = frameUnitMM(unit)
			}
			if mm == 0 {
				page.Error = "图纸单位未确认"
				plan.Pages = append(plan.Pages, page)
				continue
			}
			factor := framePlotFactor(frame, pageScale, unit)
			page.Scale = "fit"
			if pageScale != "fit" {
				page.Scale = strconv.FormatFloat(factor, 'f', -1, 64) + ":1"
			}
			page.Media, page.Rotate = matchingFrameMedia(media, width*factor, height*factor, pageScale != "fit")
		}
		if page.Media.Name == "" {
			if scope == "model-png" {
				page.Error = "设备没有可用的像素纸张"
			} else {
				page.Error = fmt.Sprintf("设备没有匹配 %.3f × %.3f mm 且可按指定比例输出的纸张", width*framePlotFactor(frame, pageScale, unit), height*framePlotFactor(frame, pageScale, unit))
			}
		}
		plan.Pages = append(plan.Pages, page)
	}
	if len(plan.Pages) == 0 {
		plan.Error = "没有勾选图框"
	}
	return plan
}

func framePlotFactor(frame modelFrame, scale, unit string) float64 {
	mm := frameUnitMM(frame.Units)
	if mm == 0 {
		mm = frameUnitMM(unit)
	}
	if scale == "fit" {
		return mm
	}
	a, b, _ := strings.Cut(scale, ":")
	x, _ := strconv.ParseFloat(a, 64)
	y, _ := strconv.ParseFloat(b, 64)
	return mm * x / y
}

func matchingFrameMedia(media []plotMedia, width, height float64, fixed bool) (plotMedia, bool) {
	best := plotMedia{}
	rotated := false
	score := math.Inf(1)
	for _, item := range media {
		if item.Pixels || item.Width <= 0 || item.Height <= 0 {
			continue
		}
		for _, rotate := range []bool{false, true} {
			w, h := item.Width, item.Height
			printW, printH := item.PrintWidth, item.PrintHeight
			if rotate {
				w, h = h, w
				printW, printH = printH, printW
			}
			if fixed && printW > 0 && printH > 0 && (width > printW+0.05 || height > printH+0.05) {
				continue
			}
			dx, dy := math.Abs(w-width), math.Abs(h-height)
			if dx <= 0.5 && dy <= 0.5 && dx+dy < score {
				best, rotated, score = item, rotate, dx+dy
			}
		}
	}
	return best, rotated
}

func bestRasterMedia(media []plotMedia, width, height float64) (plotMedia, bool) {
	best := plotMedia{}
	rotated := false
	score := math.Inf(1)
	for _, item := range media {
		area := item.Width * item.Height
		if !item.Pixels || item.Width <= 0 || item.Height <= 0 || area > 20_000_000 {
			continue
		}
		for _, rotate := range []bool{false, true} {
			ratio := item.Width / item.Height
			if rotate {
				ratio = 1 / ratio
			}
			distance := math.Abs(math.Log(ratio / (width / height)))
			if distance < score-1e-9 || math.Abs(distance-score) <= 1e-9 && area > best.Width*best.Height {
				best, rotated, score = item, rotate, distance
			}
		}
	}
	return best, rotated
}
