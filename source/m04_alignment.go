package main

// M04-002: evidence-bound, read-only alignment proposal.
// Paired anchors are operator-provided semantic assertions, not CAD-verified facts.
// There are deliberately NO DWG writers, movement commands or printing calls here.

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type M04AnchorPair struct {
	Semantic    string    `json:"semantic"`
	SourceLocal []float64 `json:"source_local"`
	TargetLocal []float64 `json:"target_local"`
}
type M04AlignRequest struct {
	Source       string          `json:"source"`
	Target       string          `json:"target"`
	SourceHandle string          `json:"source_handle"`
	TargetBlock  string          `json:"target_block"`
	Anchors      []M04AnchorPair `json:"anchors"`
	ToleranceMM  float64         `json:"tolerance_mm"`
}
type M04AlignResult struct {
	Protocol                string     `json:"protocol"`
	Mode                    string     `json:"mode"`
	Status                  string     `json:"status"`
	Source                  string     `json:"source"`
	Target                  string     `json:"target"`
	SourceSHA256            string     `json:"source_sha256"`
	TargetSHA256            string     `json:"target_sha256"`
	SourceHandle            string     `json:"source_handle"`
	SourceBlock             string     `json:"source_block"`
	TargetBlock             string     `json:"target_block"`
	ProposedOrigin          [3]float64 `json:"proposed_origin"`
	ProposedRotationRadians float64    `json:"proposed_rotation_radians"`
	ProposedScaleX          float64    `json:"proposed_scale_x"`
	ProposedScaleY          float64    `json:"proposed_scale_y"`
	AnchorMaxResidualMM     float64    `json:"anchor_max_residual_mm"`
	FrameMaxResidualMM      float64    `json:"frame_max_residual_mm"`
	ToleranceMM             float64    `json:"tolerance_mm"`
	AnchorsUsed             int        `json:"anchors_used"`
	Blockers                []string   `json:"blockers"`
	M04WriteAllowed         bool       `json:"m04_write_allowed"`
	M06PrintAllowed         bool       `json:"m06_print_allowed"`
}

func m04Vec(arr []float64) (L5Point, error) {
	if len(arr) != 3 {
		return L5Point{}, errors.New("锚点必须有 3 个坐标")
	}
	for _, x := range arr {
		if !l5Finite(x) {
			return L5Point{}, errors.New("锚点含非有限数值")
		}
	}
	if math.Abs(arr[2]) > 1e-8 {
		return L5Point{}, errors.New("仅支持 z=0 的二维锚点")
	}
	return L5Point{X: arr[0], Y: arr[1]}, nil
}
func m04Within(pt L5Point, r L5Rect, pad float64) bool {
	return pt.X >= r.MinX-pad && pt.X <= r.MaxX+pad && pt.Y >= r.MinY-pad && pt.Y <= r.MaxY+pad
}
func m04LocalRect(b L5MeasuredBlock) (L5Rect, error) {
	a, e := l5XY(b.OutlineMin)
	if e != nil {
		return L5Rect{}, e
	}
	c, e := l5XY(b.OutlineMax)
	if e != nil {
		return L5Rect{}, e
	}
	if c.X-a.X <= 1e-9 || c.Y-a.Y <= 1e-9 {
		return L5Rect{}, errors.New("图框轮廓退化")
	}
	if b.Status != "SINGLE_RECTANGLE_CANDIDATE_UNVERIFIED" || b.RectangleCandidates != 1 {
		return L5Rect{}, errors.New("图框轮廓有歧义或未提取")
	}
	return L5Rect{MinX: a.X, MinY: a.Y, MaxX: c.X, MaxY: c.Y}, nil
}
func m04RectCorners(r L5Rect) []L5Point {
	return []L5Point{{r.MinX, r.MinY}, {r.MaxX, r.MinY}, {r.MaxX, r.MaxY}, {r.MinX, r.MaxY}}
}
func m04Norm(a L5Point) float64    { return math.Hypot(a.X, a.Y) }
func m04Diff(a, b L5Point) L5Point { return L5Point{X: a.X - b.X, Y: a.Y - b.Y} }
func m04Warp(local, base, origin L5Point, scale, ang float64) L5Point {
	return l5Corner(origin, base, scale, scale, ang, local.X, local.Y)
}
func m04Distance(a, b L5Point) float64 { return m04Norm(m04Diff(a, b)) }
func m04Hausdorff(a, b []L5Point) float64 {
	max := 0.0
	for _, aa := range a {
		best := math.Inf(1)
		for _, bb := range b {
			best = math.Min(best, m04Distance(aa, bb))
		}
		max = math.Max(max, best)
	}
	for _, bb := range b {
		best := math.Inf(1)
		for _, aa := range a {
			best = math.Min(best, m04Distance(aa, bb))
		}
		max = math.Max(max, best)
	}
	return max
}
func m04UnitsMM(units int) (float64, bool) {
	switch units {
	case 1:
		return 25.4, true
	case 2:
		return 304.8, true
	case 4:
		return 1, true
	case 5:
		return 10, true
	case 6:
		return 1000, true
	}
	return 0, false
}
func m04FindBlock(a L5MeasureAudit, name string) (L5MeasuredBlock, bool) {
	for _, b := range a.Blocks {
		if strings.EqualFold(b.Name, name) {
			return b, true
		}
	}
	return L5MeasuredBlock{}, false
}
func m04NormalXY(s string) bool {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return false
	}
	x, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	y, e2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	z, e3 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	return e1 == nil && e2 == nil && e3 == nil && l5Finite(x) && l5Finite(y) && l5Finite(z) && math.Abs(x) <= 1e-8 && math.Abs(y) <= 1e-8 && math.Abs(z-1) <= 1e-8
}

func m04Calculate(a, b L5MeasureAudit, req M04AlignRequest) (M04AlignResult, error) {
	res := M04AlignResult{Protocol: "CDRP_M04_ALIGN_PREVIEW_V1", Mode: "READ_ONLY_NO_DWG_MUTATION", Status: "BLOCKED", Source: a.Source, Target: b.Source,
		SourceSHA256: a.SourceSHA256, TargetSHA256: b.SourceSHA256, SourceHandle: req.SourceHandle, TargetBlock: req.TargetBlock, ToleranceMM: req.ToleranceMM,
		Blockers: []string{"ANCHOR_SEMANTICS_OPERATOR_ASSERTED_NOT_CAD_VERIFIED", "BLOCK_OUTLINE_CANDIDATE_NOT_CONFIRMED_FRAME", "XREF_FOUND_AT_AND_LOAD_NOT_VERIFIED", "AUTOCAD_2014_REOPEN_RESIDUAL_VERIFICATION_REQUIRED", "M04_WRITE_DISABLED", "M06_PRINT_DISABLED"}}
	if len(req.Anchors) < 2 || len(req.Anchors) > 8 {
		return res, errors.New("至少两个、至多八个不同语义的锚点")
	}
	if !l5Finite(req.ToleranceMM) || req.ToleranceMM < 0.001 || req.ToleranceMM > 10 {
		return res, errors.New("容差须在 0.001–10 mm")
	}
	if a.Protocol != "CDRP_L5_MEASURE_V1" || b.Protocol != "CDRP_L5_MEASURE_V1" || a.Mode != "READ_ONLY_MEASURE" || b.Mode != "READ_ONLY_MEASURE" {
		return res, errors.New("必须提交 L5 原生只读测量记录")
	}
	if a.M04WriteAllowed || b.M04WriteAllowed || a.M06PrintAllowed || b.M06PrintAllowed {
		return res, errors.New("来源带有非法写入/打印许可声明")
	}
	if a.Insunits == 0 || a.Insunits != b.Insunits {
		return res, errors.New("两份 DWG 单位不同/未知：本阶段不自动进行单位换算")
	}
	mm, ok := m04UnitsMM(a.Insunits)
	if !ok {
		return res, errors.New("INSUNITS 不在本轮已核实转换表内")
	}
	tol := req.ToleranceMM / mm
	var sourceInsert L5MeasuredInsert
	found := false
	for _, ins := range a.Inserts {
		if strings.EqualFold(ins.Handle, req.SourceHandle) && (ins.Owner == "MODEL" || ins.Owner == "PAPER") {
			if found {
				return res, errors.New("Handle 在多个空间重复")
			}
			sourceInsert = ins
			found = true
		}
	}
	if !found {
		return res, errors.New("找不到模型或图纸空间内的指定 INSERT Handle")
	}
	res.SourceBlock = sourceInsert.Block
	sa, ok := m04FindBlock(a, sourceInsert.Block)
	if !ok {
		return res, errors.New("源 INSERT 的本地图框块定义不存在（XREF 无真实轮廓时必须阻断）")
	}
	tb, ok := m04FindBlock(b, req.TargetBlock)
	if !ok {
		return res, errors.New("目标本地图框块定义不存在")
	}
	srect, e := m04LocalRect(sa)
	if e != nil {
		return res, fmt.Errorf("源图框: %w", e)
	}
	trect, e := m04LocalRect(tb)
	if e != nil {
		return res, fmt.Errorf("目标图框: %w", e)
	}
	if !m04NormalXY(sourceInsert.Normal) {
		return res, errors.New("源 INSERT 的 OCS 法向不是正向 XY 平面")
	}
	origin, e := l5XY(sourceInsert.OriginOCS)
	if e != nil {
		return res, e
	}
	sb, e := l5XY(sa.Base)
	if e != nil {
		return res, fmt.Errorf("源块基点: %w", e)
	}
	bb, e := l5XY(tb.Base)
	if e != nil {
		return res, fmt.Errorf("目标块基点: %w", e)
	}
	sx, sy := sourceInsert.ScaleX, sourceInsert.ScaleY
	if !l5Finite(sx) || !l5Finite(sy) || !l5Finite(sourceInsert.ScaleZ) || !l5Finite(sourceInsert.Rotation) || sx <= 0 || sy <= 0 || math.Abs(sx-sy) > 1e-7*math.Max(sx, sy) || math.Abs(sourceInsert.ScaleZ-1) > 1e-7 {
		return res, errors.New("仅支持等比例、无镜像、Z 缩放为 1 的 INSERT")
	}
	seen := map[string]bool{}
	sourceWorld := []L5Point{}
	targetLocal := []L5Point{}
	for _, p := range req.Anchors {
		key := strings.ToUpper(strings.TrimSpace(p.Semantic))
		if key == "" || len(key) > 96 || seen[key] {
			return res, errors.New("锚点语义名称为空、重复或过长")
		}
		seen[key] = true
		sp, e := m04Vec(p.SourceLocal)
		if e != nil {
			return res, e
		}
		tp, e := m04Vec(p.TargetLocal)
		if e != nil {
			return res, e
		}
		if !m04Within(sp, srect, tol) || !m04Within(tp, trect, tol) {
			return res, fmt.Errorf("%s 锚点超出实测矩形范围", p.Semantic)
		}
		sourceWorld = append(sourceWorld, m04Warp(sp, sb, origin, sx, sourceInsert.Rotation))
		targetLocal = append(targetLocal, tp)
	}
	dv := m04Diff(targetLocal[1], targetLocal[0])
	dw := m04Diff(sourceWorld[1], sourceWorld[0])
	ln := m04Norm(dv)
	if ln < 1e-8 || m04Norm(dw) < 1e-8 {
		return res, errors.New("锚点不独立或距离退化")
	}
	scale := m04Norm(dw) / ln
	ang := math.Atan2(dw.Y, dw.X) - math.Atan2(dv.Y, dv.X)
	if !l5Finite(scale) || scale <= 1e-8 || scale > 1e8 {
		return res, errors.New("所求比例无效")
	}
	zero := m04Warp(targetLocal[0], bb, L5Point{}, scale, ang)
	newOrigin := m04Diff(sourceWorld[0], zero)
	maxAnchor := 0.0
	for i, p := range targetLocal {
		maxAnchor = math.Max(maxAnchor, m04Distance(sourceWorld[i], m04Warp(p, bb, newOrigin, scale, ang)))
	}
	aw, bw := []L5Point{}, []L5Point{}
	for _, p := range m04RectCorners(srect) {
		aw = append(aw, m04Warp(p, sb, origin, sx, sourceInsert.Rotation))
	}
	for _, p := range m04RectCorners(trect) {
		bw = append(bw, m04Warp(p, bb, newOrigin, scale, ang))
	}
	frameResidual := m04Hausdorff(aw, bw)
	for _, v := range []float64{newOrigin.X, newOrigin.Y, scale, ang, maxAnchor, frameResidual} {
		if !l5Finite(v) {
			return res, errors.New("变换产生非有限数值")
		}
	}
	res.ProposedOrigin = [3]float64{newOrigin.X, newOrigin.Y, 0}
	res.ProposedScaleX = scale
	res.ProposedScaleY = scale
	res.ProposedRotationRadians = math.Atan2(math.Sin(ang), math.Cos(ang))
	res.AnchorMaxResidualMM = maxAnchor * mm
	res.FrameMaxResidualMM = frameResidual * mm
	res.AnchorsUsed = len(req.Anchors)
	if maxAnchor > tol {
		res.Blockers = append(res.Blockers, "ANCHOR_RESIDUAL_EXCEEDS_TOLERANCE")
	}
	if frameResidual > tol {
		res.Blockers = append(res.Blockers, "FRAME_CONTOUR_RESIDUAL_EXCEEDS_TOLERANCE")
	}
	if len(req.Anchors) == 2 {
		res.Blockers = append(res.Blockers, "THIRD_INDEPENDENT_CHECK_ANCHOR_NOT_SUPPLIED")
	}
	res.Status = "CANDIDATE_NOT_EXECUTABLE"
	return res, nil
}
