package main

// L5-001: strict, read-only measurement protocol from AutoCAD 2014.
// Measurements are evidence, NOT permission for XREF re-path, INSERT movement,
// text reflow or unattended printing. Found At stays unverified in this version.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type L5MeasuredBlock struct {
	Name                string `json:"name"`
	Base                string `json:"base_ocs"`
	OutlineMin          string `json:"outline_min_local"`
	OutlineMax          string `json:"outline_max_local"`
	Status              string `json:"status"`
	RectangleCandidates int    `json:"rectangle_candidates"`
}
type L5MeasuredInsert struct {
	Owner     string  `json:"owner"`
	Handle    string  `json:"handle"`
	Block     string  `json:"block"`
	OriginOCS string  `json:"origin_ocs"`
	ScaleX    float64 `json:"scale_x"`
	ScaleY    float64 `json:"scale_y"`
	ScaleZ    float64 `json:"scale_z"`
	Rotation  float64 `json:"rotation_radians"`
	Normal    string  `json:"ocs_normal"`
	AABBMin   string  `json:"aabb_min"`
	AABBMax   string  `json:"aabb_max"`
	Status    string  `json:"status"`
}
type L5MeasuredText struct {
	Owner          string  `json:"owner"`
	Handle         string  `json:"handle"`
	Kind           string  `json:"kind"`
	Style          string  `json:"style"`
	OriginOCS      string  `json:"origin_ocs"`
	DXF11          string  `json:"dxf_11"`
	DXF11Semantics string  `json:"dxf_11_semantics"`
	Rotation       float64 `json:"rotation_radians"`
	Height         float64 `json:"height"`
	WidthField41   float64 `json:"dxf_41_value"`
	WidthSemantics string  `json:"dxf_41_semantics"`
	DXF72          int     `json:"dxf_72"`
	DXF73          int     `json:"dxf_73"`
	DXF72Semantics string  `json:"dxf_72_semantics"`
	DXF73Semantics string  `json:"dxf_73_semantics"`
	Normal         string  `json:"ocs_normal"`
	TextboxMin     string  `json:"textbox_min_local"`
	TextboxMax     string  `json:"textbox_max_local"`
	AABBMin        string  `json:"aabb_min"`
	AABBMax        string  `json:"aabb_max"`
	Status         string  `json:"status"`
}
type L5MeasuredXref struct {
	Name      string `json:"name"`
	SavedPath string `json:"saved_path"`
	Flags     int    `json:"flags"`
	FoundAt   string `json:"found_at"`
	Status    string `json:"status"`
}
type L5MeasureAudit struct {
	Protocol         string             `json:"protocol"`
	Mode             string             `json:"mode"`
	Source           string             `json:"source"`
	SourceSHA256     string             `json:"source_sha256"`
	HostVersion      string             `json:"host_version"`
	HeaderDrawing    string             `json:"header_drawing"`
	Insunits         int                `json:"insunits"`
	UnitsStatus      string             `json:"units_status"`
	Blocks           []L5MeasuredBlock  `json:"blocks"`
	Inserts          []L5MeasuredInsert `json:"inserts"`
	Texts            []L5MeasuredText   `json:"texts"`
	Xrefs            []L5MeasuredXref   `json:"xrefs"`
	GeometryApproved bool               `json:"geometry_approved"`
	M04WriteAllowed  bool               `json:"m04_write_allowed"`
	M06PrintAllowed  bool               `json:"m06_print_allowed"`
	Restrictions     []string           `json:"restrictions"`
}

func l5AuditEmpty(source, hash string) L5MeasureAudit {
	return L5MeasureAudit{Mode: "READ_ONLY_MEASURE", Source: source, SourceSHA256: hash,
		Blocks: []L5MeasuredBlock{}, Inserts: []L5MeasuredInsert{}, Texts: []L5MeasuredText{}, Xrefs: []L5MeasuredXref{},
		Restrictions: []string{
			"BLOCK_RECTANGLE_IS_CANDIDATE_NOT_CONFIRMED_FRAME",
			"TEXTBOX_IS_LOCAL_ONLY_NOT_TITLE_CELL_FIT_PROOF",
			"ACTIVE_X_AABB_ALONE_DOES_NOT_PROVE_CORRECT_TEXT_LAYOUT",
			"XREF_FOUND_AT_AND_LOAD_STATUS_NOT_VERIFIED",
			"SECOND_INDEPENDENT_ANCHOR_NOT_VERIFIED",
			"M04_WRITE_DISABLED_UNTIL_REAL_CAD_REOPEN_VERIFICATION",
			"M06_PRINT_DRIVER_DISABLED",
		}}
}
func parseAuditNum(text, source string, line int) (float64, error) {
	v, e := strconv.ParseFloat(text, 64)
	if e != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s:%d: 非法几何数值 %q", source, line, text)
	}
	return v, nil
}
func auditPoint(text, source string, line int, mandatory bool) error {
	if text == "" && !mandatory {
		return nil
	}
	xs := strings.Split(text, ",")
	if len(xs) != 3 {
		return fmt.Errorf("%s:%d: 三维坐标格式错误 %q", source, line, text)
	}
	for _, x := range xs {
		if _, e := parseAuditNum(x, source, line); e != nil {
			return e
		}
	}
	return nil
}
func auditBox(a, b, source string, line int) error {
	if a == "" && b == "" {
		return nil
	}
	if err := auditPoint(a, source, line, true); err != nil {
		return err
	}
	if err := auditPoint(b, source, line, true); err != nil {
		return err
	}
	pa, pb := strings.Split(a, ","), strings.Split(b, ",")
	for i := 0; i < 3; i++ {
		x, _ := strconv.ParseFloat(pa[i], 64)
		y, _ := strconv.ParseFloat(pb[i], 64)
		if x > y {
			return fmt.Errorf("%s:%d: 包围盒 min > max", source, line)
		}
	}
	return nil
}
func auditInt(s, source string, line int) (int, error) {
	v, e := strconv.Atoi(s)
	if e != nil {
		return 0, fmt.Errorf("%s:%d: 非整数 %q", source, line, s)
	}
	return v, nil
}
func parseL5Measure(source, raw, hash string) (L5MeasureAudit, error) {
	audit := l5AuditEmpty(source, hash)
	expected := map[string]int{"BEGIN": 5, "UNITS": 3, "BLOCK": 7, "INSERT": 13, "TEXT": 18, "XREF": 6, "COUNTS": 5, "RESULT": 2}
	counts := map[string]int{"BLOCK": 0, "INSERT": 0, "TEXT": 0, "XREF": 0}
	declared := map[string]int{}
	gotBegin, gotUnits, gotCounts, gotResult := false, false, false, false
	seenBlock := map[string]bool{}
	seenXref := map[string]bool{}
	seenEntity := map[string]bool{}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	if len(lines) > 1 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > 2000000 {
		return audit, errors.New("测量记录数量超上限，拒绝生成任何几何操作计划")
	}
	for i, line := range lines {
		n := i + 1
		if line == "" {
			return audit, fmt.Errorf("%s:%d: 空白记录不能隐藏漏项", source, n)
		}
		f := strings.Split(line, "	")
		typ := f[0]
		count, ok := expected[typ]
		if !ok {
			return audit, fmt.Errorf("%s:%d: 未知 L5 记录类型 %q", source, n, typ)
		}
		if len(f) != count {
			return audit, fmt.Errorf("%s:%d: %s 字段数 %d≠%d", source, n, typ, len(f), count)
		}
		if gotResult {
			return audit, fmt.Errorf("%s:%d: RESULT 后还有记录", source, n)
		}
		if !gotBegin && typ != "BEGIN" {
			return audit, fmt.Errorf("%s:%d: 缺少 BEGIN", source, n)
		}
		if gotCounts && typ != "RESULT" {
			return audit, fmt.Errorf("%s:%d: COUNTS 后非法记录 %s", source, n, typ)
		}
		for j := 1; j < len(f); j++ {
			f[j] = unesc(f[j])
		}
		switch typ {
		case "BEGIN":
			if gotBegin || f[1] != "CDRP_L5_MEASURE_V1" || f[2] != "MEASURE" || !strings.HasPrefix(f[3], "19.1") || f[4] == "" {
				return audit, fmt.Errorf("%s:%d: L5 测量协议/宿主/模式不匹配", source, n)
			}
			gotBegin = true
			audit.Protocol = f[1]
			audit.HostVersion = f[3]
			audit.HeaderDrawing = f[4]
		case "UNITS":
			if gotUnits {
				return audit, fmt.Errorf("%s:%d: 重复 UNITS", source, n)
			}
			v, e := auditInt(f[1], source, n)
			if e != nil {
				return audit, e
			}
			if v < 0 || v > 20 || f[2] != "DWG_INSUNITS_ONLY" {
				return audit, fmt.Errorf("%s:%d: 单位声明无效", source, n)
			}
			audit.Insunits = v
			audit.UnitsStatus = f[2]
			gotUnits = true
		case "BLOCK":
			if !gotUnits || f[1] == "" {
				return audit, fmt.Errorf("%s:%d: BLOCK 无效或出现在 UNITS 前", source, n)
			}
			key := strings.ToUpper(f[1])
			if seenBlock[key] {
				return audit, fmt.Errorf("%s:%d: 重复 BLOCK %s", source, n, f[1])
			}
			seenBlock[key] = true
			c, e := auditInt(f[6], source, n)
			if e != nil || c < 0 {
				return audit, fmt.Errorf("%s:%d: BLOCK 候选数错误", source, n)
			}
			switch f[5] {
			case "NO_RECTANGLE_CANDIDATE":
				if c != 0 || f[3] != "" || f[4] != "" {
					return audit, fmt.Errorf("%s:%d: BLOCK 计数矛盾", source, n)
				}
			case "SINGLE_RECTANGLE_CANDIDATE_UNVERIFIED":
				if c != 1 {
					return audit, fmt.Errorf("%s:%d: BLOCK 候选标识矛盾", source, n)
				}
			case "MULTIPLE_RECTANGLE_CANDIDATES":
				if c < 2 || f[3] != "" || f[4] != "" {
					return audit, fmt.Errorf("%s:%d: BLOCK 多候选协议矛盾", source, n)
				}
			default:
				return audit, fmt.Errorf("%s:%d: 未知 BLOCK 状态", source, n)
			}
			if e := auditPoint(f[2], source, n, false); e != nil {
				return audit, e
			}
			if e := auditBox(f[3], f[4], source, n); e != nil {
				return audit, e
			}
			if c == 1 && (f[2] == "" || f[3] == "" || f[4] == "") {
				return audit, fmt.Errorf("%s:%d: BLOCK 几何数据缺失", source, n)
			}
			audit.Blocks = append(audit.Blocks, L5MeasuredBlock{f[1], f[2], f[3], f[4], f[5], c})
			counts[typ]++
		case "INSERT":
			if !gotUnits || f[1] == "" || f[2] == "" || f[3] == "" {
				return audit, fmt.Errorf("%s:%d: INSERT 主键为空", source, n)
			}
			k := strings.ToUpper(f[1] + ":" + f[2])
			if seenEntity[k] {
				return audit, fmt.Errorf("%s:%d: 重复实体 Handle %s", source, n, k)
			}
			seenEntity[k] = true
			if e := auditPoint(f[4], source, n, true); e != nil {
				return audit, e
			}
			vals := []float64{}
			for _, v := range f[5:9] {
				x, e := parseAuditNum(v, source, n)
				if e != nil {
					return audit, e
				}
				vals = append(vals, x)
			}
			if e := auditPoint(f[9], source, n, true); e != nil {
				return audit, e
			}
			if e := auditBox(f[10], f[11], source, n); e != nil {
				return audit, e
			}
			if f[12] != "ACTIVEX_AABB_UNVERIFIED" && f[12] != "BBOX_UNAVAILABLE" {
				return audit, fmt.Errorf("%s:%d: INSERT 状态无效", source, n)
			}
			if f[12] == "ACTIVEX_AABB_UNVERIFIED" && (f[10] == "" || f[11] == "") {
				return audit, fmt.Errorf("%s:%d: INSERT 外包框为空", source, n)
			}
			audit.Inserts = append(audit.Inserts, L5MeasuredInsert{f[1], f[2], f[3], f[4], vals[0], vals[1], vals[2], vals[3], f[9], f[10], f[11], f[12]})
			counts[typ]++
		case "TEXT":
			if !gotUnits || f[1] == "" || f[2] == "" || f[4] == "" {
				return audit, fmt.Errorf("%s:%d: TEXT 主键为空", source, n)
			}
			if f[3] != "TEXT" && f[3] != "MTEXT" && f[3] != "ATTRIB" && f[3] != "ATTDEF" {
				return audit, fmt.Errorf("%s:%d: TEXT 类型无效", source, n)
			}
			k := strings.ToUpper(f[1] + ":" + f[2])
			if seenEntity[k] {
				return audit, fmt.Errorf("%s:%d: 重复实体 Handle %s", source, n, k)
			}
			seenEntity[k] = true
			if e := auditPoint(f[5], source, n, true); e != nil {
				return audit, e
			}
			if e := auditPoint(f[6], source, n, false); e != nil {
				return audit, e
			}
			rotation, e := parseAuditNum(f[7], source, n)
			if e != nil {
				return audit, e
			}
			height, e := parseAuditNum(f[8], source, n)
			if e != nil {
				return audit, e
			}
			width, e := parseAuditNum(f[9], source, n)
			if e != nil {
				return audit, e
			}
			hj, e := auditInt(f[10], source, n)
			if e != nil {
				return audit, e
			}
			vj, e := auditInt(f[11], source, n)
			if e != nil {
				return audit, e
			}
			if e := auditPoint(f[12], source, n, true); e != nil {
				return audit, e
			}
			if e := auditBox(f[13], f[14], source, n); e != nil {
				return audit, e
			}
			if e := auditBox(f[15], f[16], source, n); e != nil {
				return audit, e
			}
			switch f[17] {
			case "TEXTBOX_LOCAL_ONLY":
				if f[13] == "" || f[14] == "" {
					return audit, fmt.Errorf("%s:%d: 空 TEXTBOX", source, n)
				}
			case "ACTIVEX_AABB_UNVERIFIED":
				if f[15] == "" || f[16] == "" {
					return audit, fmt.Errorf("%s:%d: 空 ActiveX BOX", source, n)
				}
			case "BBOX_UNAVAILABLE":
				if f[15] != "" || f[16] != "" {
					return audit, fmt.Errorf("%s:%d: 状态与 BOX 矛盾", source, n)
				}
			default:
				return audit, fmt.Errorf("%s:%d: TEXT 状态无效", source, n)
			}
			semantics := "WIDTH_FACTOR"
			if f[3] == "MTEXT" {
				semantics = "REFERENCE_WIDTH"
			}
			dxf11Meaning := "ALIGNMENT_POINT"
			dxf72Meaning, dxf73Meaning := "HORIZONTAL_JUSTIFICATION", "VERTICAL_JUSTIFICATION"
			if f[3] == "MTEXT" {
				dxf11Meaning = "DIRECTION_VECTOR"
				dxf72Meaning, dxf73Meaning = "DRAWING_DIRECTION", "LINE_SPACING_STYLE"
			}
			audit.Texts = append(audit.Texts, L5MeasuredText{f[1], f[2], f[3], f[4], f[5], f[6], dxf11Meaning, rotation, height, width, semantics, hj, vj, dxf72Meaning, dxf73Meaning, f[12], f[13], f[14], f[15], f[16], f[17]})
			counts[typ]++
		case "XREF":
			if !gotUnits || f[1] == "" {
				return audit, fmt.Errorf("%s:%d: XREF 主键为空", source, n)
			}
			key := strings.ToUpper(f[1])
			if seenXref[key] {
				return audit, fmt.Errorf("%s:%d: 重复 XREF %s", source, n, f[1])
			}
			seenXref[key] = true
			flags, e := auditInt(f[3], source, n)
			if e != nil {
				return audit, e
			}
			if flags < 0 || flags&12 == 0 || f[5] != "FOUND_AT_NOT_VERIFIED" || f[4] != "" {
				return audit, fmt.Errorf("%s:%d: XREF 不支持宣称真实 FoundAt", source, n)
			}
			audit.Xrefs = append(audit.Xrefs, L5MeasuredXref{f[1], f[2], flags, f[4], f[5]})
			counts[typ]++
		case "COUNTS":
			if !gotUnits || gotCounts {
				return audit, fmt.Errorf("%s:%d: COUNTS 重复或缺单位", source, n)
			}
			for j, key := range []string{"BLOCK", "INSERT", "TEXT", "XREF"} {
				c, e := auditInt(f[j+1], source, n)
				if e != nil || c < 0 {
					return audit, fmt.Errorf("%s:%d: COUNTS 无效 %s", source, n, key)
				}
				declared[key] = c
			}
			gotCounts = true
		case "RESULT":
			if !gotCounts || f[1] != "MEASURED" {
				return audit, fmt.Errorf("%s:%d: L5 完成标记无效", source, n)
			}
			gotResult = true
		}
	}
	if !gotBegin || !gotUnits || !gotCounts || !gotResult {
		return audit, fmt.Errorf("%s: L5 测量未完成", source)
	}
	for _, kind := range []string{"BLOCK", "INSERT", "TEXT", "XREF"} {
		if declared[kind] != counts[kind] {
			return audit, fmt.Errorf("%s: %s 行数不守恒：声明%d/实际%d", source, kind, declared[kind], counts[kind])
		}
	}
	return audit, nil
}

// makeL5StagingCopy is a separate read-only safety primitive. It creates an
// exclusive sibling snapshot, verifies both copied bytes and source stability,
// and removes a partial file on every failure. It does not reuse the mutation
// staging/publication path.
func makeL5StagingCopy(src, folder, prefix string) (string, error) {
	before, err := shaFile(src)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp(folder, prefix+"*_NEEDS_REVIEW.dwg")
	if err != nil {
		return "", err
	}
	name := out.Name()
	_, copyErr := io.Copy(out, in)
	if copyErr == nil {
		copyErr = out.Sync()
	}
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		_ = os.Remove(name)
		return "", copyErr
	}
	copied, err := shaFile(name)
	if err != nil || copied != before {
		_ = os.Remove(name)
		return "", errors.New("测量快照与原 DWG 字节不一致")
	}
	after, err := shaFile(src)
	if err != nil || after != before {
		_ = os.Remove(name)
		return "", errors.New("测量快照制作期间原 DWG 已变化")
	}
	return name, nil
}

// cleanupL5Snapshot removes the DWG plus AutoCAD lock/backup sidecars that may
// be emitted by Core Console even when the input was opened with /readonly.
func cleanupL5Snapshot(snapshot string) {
	stem := strings.TrimSuffix(snapshot, filepath.Ext(snapshot))
	for _, ext := range []string{".dwg", ".dwl", ".dwl2", ".bak"} {
		_ = os.Remove(stem + ext)
	}
}

func checkNoDWGLock(dwg string) error {
	stem := strings.TrimSuffix(dwg, filepath.Ext(dwg))
	for _, ext := range []string{".dwl", ".dwl2"} {
		lock := stem + ext
		if _, err := os.Lstat(lock); err == nil {
			return fmt.Errorf("DWG appears open or has a stale AutoCAD lock file: %s", lock)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("cannot inspect AutoCAD lock file %s: %w", lock, err)
		}
	}
	return nil
}

func measureFile(ctx context.Context, console, dwg, l5core string) (L5MeasureAudit, error) {
	if err := checkNoDWGLock(dwg); err != nil {
		return L5MeasureAudit{}, err
	}
	before, e := shaFile(dwg)
	if e != nil {
		return L5MeasureAudit{}, e
	}
	snap, e := makeL5StagingCopy(dwg, filepath.Dir(dwg), "CDRP_L5_SCAN_")
	if e != nil {
		return L5MeasureAudit{}, e
	}
	defer cleanupL5Snapshot(snap)
	snapshotBefore, e := shaFile(snap)
	if e != nil || snapshotBefore != before {
		return L5MeasureAudit{}, errors.New("测量快照与原 DWG 字节不一致")
	}
	if err := checkNoDWGLock(dwg); err != nil {
		return L5MeasureAudit{}, err
	}
	if h, err := shaFile(dwg); err != nil || h != before {
		return L5MeasureAudit{}, errors.New("测量快照制作时原图已变化")
	}
	raw, e := runConsole(ctx, console, snap, "MEASURE", l5core, nil)
	if e != nil {
		return L5MeasureAudit{}, e
	}
	snapshotAfter, snapshotErr := shaFile(snap)
	if snapshotErr != nil || snapshotAfter != snapshotBefore {
		return L5MeasureAudit{}, errors.New("AutoCAD /readonly 测量修改了临时 DWG 快照；本次证据已拒绝")
	}
	if err := checkNoDWGLock(dwg); err != nil {
		return L5MeasureAudit{}, err
	}
	if h, err := shaFile(dwg); err != nil || h != before {
		return L5MeasureAudit{}, errors.New("CAD 测量期间原图已变化；禁止使用本次结果")
	}
	audit, e := parseL5Measure(dwg, raw, before)
	if e != nil {
		return L5MeasureAudit{}, e
	}
	if err := checkNoDWGLock(dwg); err != nil {
		return L5MeasureAudit{}, err
	}
	if h, err := shaFile(dwg); err != nil || h != before {
		return L5MeasureAudit{}, errors.New("解析测量证据期间原图已变化；禁止使用本次结果")
	}
	if h, err := shaFile(snap); err != nil || h != snapshotBefore {
		return L5MeasureAudit{}, errors.New("测量快照在解析期间发生变化；本次证据已拒绝")
	}
	return audit, nil
}
