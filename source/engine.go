package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Strictly limited CAD 2014 Core Console operations. No ActiveX, no Tianzheng writes.
type Style struct {
	Name       string `json:"name"`
	Main       string `json:"main"`
	Big        string `json:"big"`
	MainStatus string `json:"main_status"`
	BigStatus  string `json:"big_status"`
	Dependency string `json:"dependency"`
}
type XrefChoice struct {
	Source    string `json:"source"`
	Name      string `json:"name"`
	SavedPath string `json:"saved_path"`
}

type FontCandidate struct {
	Name     string `json:"name"`
	Resolved string `json:"resolved"`
}

type Xref struct {
	Name      string `json:"name"`
	SavedPath string `json:"saved_path"`
	Kind      string `json:"kind"`
	Flags     string `json:"flags"`
	PathType  string `json:"path_type"`
	Status    string `json:"status"`
	FoundAt   string `json:"found_at"`
}
type TextObject struct {
	Owner  string `json:"owner"`
	Handle string `json:"handle"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Width  string `json:"width"`
	Meta   string `json:"meta"`
}
type InsertInfo struct {
	Owner    string `json:"owner"`
	Handle   string `json:"handle"`
	Name     string `json:"name"`
	Position string `json:"position"`
	ScaleX   string `json:"scale_x"`
	ScaleY   string `json:"scale_y"`
	ScaleZ   string `json:"scale_z"`
	Rotation string `json:"rotation"`
}
type Scan struct {
	ModelFrames   []modelFrame
	FrameError    string
	PlotStyleMode string
	PlotLayouts   []string
	XrefReported  bool              `json:"-"`
	ClipSettings  map[string]string `json:"-"`
	Source        string            `json:"source"`
	Checksum      string            `json:"checksum"`
	Styles        []Style           `json:"styles"`
	Candidates    []FontCandidate   `json:"candidates"`
	Xrefs         []Xref            `json:"xrefs"`
	Inserts       []InsertInfo      `json:"inserts"`
	Texts         []TextObject      `json:"texts"`
	Unsupported   []string          `json:"unsupported"`
	Raw           string            `json:"-"`
}
type FontRule struct {
	Role   string `json:"role"`
	Source string `json:"source"`
	Target string `json:"target"`
}
type TextRule struct {
	Old string `json:"old"`
	New string `json:"new"`
}
type Change struct {
	FrameCandidates []string `json:"-"`
	Kind            string   `json:"kind"`
	Name            string   `json:"name"`
	Original        string   `json:"original"`
	New             string   `json:"new"`
	Role            string   `json:"role"`
	Owner           string   `json:"owner"`
	OldWidth        string   `json:"old_width"`
	NewWidth        string   `json:"new_width"`
}
type Plan struct {
	VerifiedChecksum string       `json:"-"`
	VerifiedFrames   []modelFrame `json:"-"`
	FrameError       string       `json:"-"`
	SkippedXrefs     []string     `json:"-"`
	Scan             Scan         `json:"scan"`
	Changes          []Change     `json:"changes"`
	Warnings         []string     `json:"warnings"`
}
type Options struct {
	FrameCandidates []string     `json:"-"`
	OnlyMissing     bool         `json:"only_missing"`
	Model           bool         `json:"model"`
	Paper           bool         `json:"paper"`
	Blocks          bool         `json:"blocks"`
	Width           float64      `json:"width"`
	XrefSelector    string       `json:"xref_selector"`
	ExpectedFrame   string       `json:"expected_frame"`
	XrefOldPath     string       `json:"xref_old_path"`
	XrefChoices     []XrefChoice `json:"xref_choices"`
	XrefReport      bool         `json:"xref_report"`
}

func shaFile(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func pathKey(p string) string { a, _ := filepath.Abs(p); return strings.ToLower(filepath.Clean(a)) }
func baseFont(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	parts := strings.Split(p, "/")
	return strings.ToLower(parts[len(parts)-1])
}
func fontMatchesTarget(saved, requested string) bool {
	if strings.ContainsAny(requested, "\\/") {
		return normalizedFont(saved) == normalizedFont(requested)
	}
	return baseFont(saved) == baseFont(requested)
}
func normalizedFont(p string) string { return strings.ToLower(strings.ReplaceAll(p, "\\", "/")) }
func parseFontRules(s string) ([]FontRule, error) {
	out := []FontRule{}
	seen := map[string]bool{}
	for i, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("字体规则第 %d 行缺少 =", i+1)
		}
		source, target := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		role := "ANY"
		if idx := strings.IndexByte(source, ':'); idx >= 0 {
			r := strings.ToUpper(source[:idx])
			if r == "ANY" || r == "MAIN" || r == "BIG" {
				role = r
				source = source[idx+1:]
			}
		}
		if source == "" || target == "" || strings.ContainsAny(source+target, "\t\r\n\"") {
			return nil, fmt.Errorf("字体规则第 %d 行无效", i+1)
		}
		if !strings.EqualFold(filepath.Ext(target), ".shx") {
			return nil, fmt.Errorf("第 %d 行目标只能是 SHX，TTF 仅检测", i+1)
		}
		key := role + ":" + normalizedFont(source)
		if seen[key] {
			return nil, fmt.Errorf("字体规则重复: %s", source)
		}
		seen[key] = true
		out = append(out, FontRule{role, source, target})
	}
	return out, nil
}
func validateTextRules(rs []TextRule) error {
	seen := map[string]bool{}
	for i, r := range rs {
		if r.Old == "" || seen[r.Old] {
			return fmt.Errorf("文字规则 %d 查找内容为空或重复", i+1)
		}
		seen[r.Old] = true
		if strings.ContainsAny(r.Old+r.New, "\x00\r\t") {
			return fmt.Errorf("文字规则 %d 包含不支持的控制字符", i+1)
		}
	}
	return nil
}
func unesc(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case 'r':
				b.WriteByte('\r')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
func parseScan(source, raw, hash string) (Scan, error) {
	scan := Scan{Source: source, Checksum: hash, Styles: []Style{}, Candidates: []FontCandidate{}, Xrefs: []Xref{}, Inserts: []InsertInfo{}, Texts: []TextObject{}, Unsupported: []string{}, Raw: raw}
	result := ""
	found := map[string]Xref{}
	scan.ClipSettings = map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		parts := strings.Split(line, "\t")
		for i := range parts {
			parts[i] = unesc(parts[i])
		}
		if len(parts) == 0 {
			continue
		}
		switch parts[0] {
		case "STYLE":
			if len(parts) == 7 {
				scan.Styles = append(scan.Styles, Style{parts[1], parts[2], parts[3], parts[4], parts[5], parts[6]})
			}
		case "FONT_AVAILABLE":
			if len(parts) == 3 {
				scan.Candidates = append(scan.Candidates, FontCandidate{Name: parts[1], Resolved: parts[2]})
			}
		case "XREF":
			if len(parts) == 5 {
				scan.Xrefs = append(scan.Xrefs, Xref{Name: parts[1], SavedPath: parts[2], Kind: parts[3], Flags: parts[4], PathType: xrefPathType(parts[2])})
			}
		case "FRAME":
			if frame, ok := parseModelFrame(parts); ok {
				scan.ModelFrames = append(scan.ModelFrames, frame)
			}
		case "FRAME_ERROR":
			if len(parts) == 2 {
				scan.FrameError = decodeXrefField(parts[1])
			}
		case "PLOT_MODE":
			if len(parts) == 2 {
				scan.PlotStyleMode = parts[1]
			}
		case "PLOT_LAYOUT_NAME":
			if len(parts) == 2 {
				if name := decodeXrefField(parts[1]); name != "" {
					scan.PlotLayouts = append(scan.PlotLayouts, name)
				}
			}
		case "PLOT_LAYOUT":
			if len(parts) == 2 {
				scan.PlotLayouts = append(scan.PlotLayouts, parts[1])
			}
		case "XREF_REPORT_COMPLETE":
			scan.XrefReported = true
		case "XREF_FOUND":
			if len(parts) == 4 {
				found[strings.ToUpper(decodeXrefField(parts[1]))] = Xref{Status: parts[2], FoundAt: decodeXrefField(parts[3])}
			}
		case "XCLIP":
			if len(parts) == 3 {
				scan.ClipSettings[parts[1]] = parts[2]
			}
		case "INSERT":
			if len(parts) == 9 {
				scan.Inserts = append(scan.Inserts, InsertInfo{parts[1], parts[2], parts[3], parts[4], parts[5], parts[6], parts[7], parts[8]})
			}
		case "TEXT":
			if len(parts) == 7 {
				scan.Texts = append(scan.Texts, TextObject{parts[1], parts[2], parts[3], parts[4], parts[5], parts[6]})
			}
		case "UNSUPPORTED":
			scan.Unsupported = append(scan.Unsupported, strings.Join(parts[1:], " | "))
		case "RESULT":
			if len(parts) > 1 {
				result = parts[1]
			}
		}
	}
	if result != "SCANNED" {
		return scan, fmt.Errorf("扫描没有完成 (RESULT=%s)", result)
	}
	for i := range scan.Xrefs {
		x := &scan.Xrefs[i]
		info := found[strings.ToUpper(x.Name)]
		x.Status, x.FoundAt = info.Status, info.FoundAt
		if x.Status == "" && scan.XrefReported {
			x.Status = "Unknown"
		}
	}
	scan.ModelFrames = sortModelFrames(scan.ModelFrames)
	return scan, nil
}
func replaceOnce(s string, rules []TextRule) string {
	if len(rules) == 0 {
		return s
	}
	keys := make([]string, 0, len(rules))
	mapping := map[string]string{}
	for _, r := range rules {
		keys = append(keys, regexp.QuoteMeta(r.Old))
		mapping[r.Old] = r.New
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	re, e := regexp.Compile(strings.Join(keys, "|"))
	if e != nil {
		return s
	}
	return re.ReplaceAllStringFunc(s, func(found string) string { return mapping[found] })
}
func ownerEnabled(owner string, o Options) bool {
	return (owner == "MODEL" && o.Model) || (owner == "PAPER" && o.Paper) || (strings.HasPrefix(owner, "BLOCK:") && o.Blocks)
}

// Exact old-reference match: either its actual Saved Path or the resolved
// source-host-relative location. Never match a substring or basename alone.
func canonicalXref(p string) string {
	p = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(p, "/", "\\")))
	return strings.TrimRight(p, "\\")
}
func xrefMatch(saved, requested, source string) bool {
	if saved == "" || requested == "" {
		return false
	}
	if canonicalXref(saved) == canonicalXref(requested) {
		return true
	}
	if filepath.IsAbs(requested) && !filepath.IsAbs(saved) {
		resolved := filepath.Clean(filepath.Join(filepath.Dir(source), filepath.FromSlash(strings.ReplaceAll(saved, "\\", "/"))))
		return canonicalXref(resolved) == canonicalXref(requested)
	}
	return false
}
func hasXrefChange(changes []Change) bool {
	for _, c := range changes {
		if c.Kind == "XREF" {
			return true
		}
	}
	return false
}
func checkDwg2014(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var header [6]byte
	if _, err = io.ReadFull(f, header[:]); err != nil {
		return err
	}
	version := string(header[:])
	allowed := map[string]bool{"AC1009": true, "AC1012": true, "AC1014": true, "AC1015": true, "AC1018": true, "AC1021": true, "AC1024": true, "AC1027": true}
	if !allowed[version] {
		return fmt.Errorf("DWG 文件头 %q 与 AutoCAD 2014 不兼容或不是有效 DWG", version)
	}
	return nil
}
func makePlan(scan Scan, fs []FontRule, rs []TextRule, o Options) (Plan, error) {
	p := Plan{Scan: scan, Changes: []Change{}, Warnings: []string{}}
	if math.IsNaN(o.Width) || math.IsInf(o.Width, 0) || o.Width < .01 || o.Width > 100 {
		return p, errors.New("宽度倍数范围必须是 0.01—100")
	}
	if e := validateTextRules(rs); e != nil {
		return p, e
	}
	fonts := map[string]map[string]bool{}
	for _, s := range scan.Styles {
		if s.Dependency == "LOCAL" {
			for _, f := range []string{s.Main, s.Big} {
				if f != "" {
					name := baseFont(f)
					if fonts[name] == nil {
						fonts[name] = map[string]bool{}
					}
					fonts[name][normalizedFont(f)] = true
				}
			}
		}
	}
	for _, s := range scan.Styles {
		if s.Dependency != "LOCAL" {
			continue
		}
		for _, item := range []struct{ role, font, status string }{{"MAIN", s.Main, s.MainStatus}, {"BIG", s.Big, s.BigStatus}} {
			if item.font == "" || item.status == "NONE" || item.status == "UNVERIFIED_TTF" {
				continue
			}
			if o.OnlyMissing && item.status != "MISSING_SHX" {
				continue
			}
			var matched *FontRule
			for _, r := range fs {
				if r.Role != item.role && r.Role != "ANY" {
					continue
				}
				if !(strings.ContainsAny(r.Source, "\\/")) || normalizedFont(r.Source) != normalizedFont(item.font) {
					continue
				}
				if matched == nil || r.Role == item.role {
					copy := r
					matched = &copy
					if r.Role == item.role {
						break
					}
				}
			}
			if matched == nil && len(fonts[baseFont(item.font)]) > 1 {
				p.Warnings = append(p.Warnings, fmt.Sprintf("%s: 同名不同路径字体有歧义: %s", s.Name, item.font))
				continue
			}
			if matched == nil {
				for _, r := range fs {
					if r.Role != item.role && r.Role != "ANY" {
						continue
					}
					if strings.ContainsAny(r.Source, "\\/") || baseFont(r.Source) != baseFont(item.font) {
						continue
					}
					if matched == nil || r.Role == item.role {
						copy := r
						matched = &copy
						if r.Role == item.role {
							break
						}
					}
				}
			}
			if matched != nil && !fontMatchesTarget(item.font, matched.Target) {
				p.Changes = append(p.Changes, Change{Kind: "FONT", Name: s.Name, Original: item.font, New: matched.Target, Role: item.role})
			}
		}
	}
	for _, t := range scan.Texts {
		if len(rs) == 0 || !ownerEnabled(t.Owner, o) {
			continue
		}
		if (t.Kind == "ATTRIB" || t.Kind == "ATTDEF") && !o.Blocks {
			continue
		}
		if t.Kind != "TEXT" && t.Kind != "MTEXT" && t.Kind != "ATTRIB" && t.Kind != "ATTDEF" {
			continue
		}
		if t.Text == "" || strings.Contains(t.Text, "%<") {
			continue
		}
		adapted := []TextRule{}
		if t.Kind == "MTEXT" {
			if strings.ContainsAny(t.Text, "{}") || strings.Contains(strings.ReplaceAll(t.Text, "\\P", ""), "\\") {
				p.Warnings = append(p.Warnings, fmt.Sprintf("%s: MTEXT 内嵌格式保护跳过", t.Handle))
				continue
			}
			for _, r := range rs {
				adapted = append(adapted, TextRule{strings.ReplaceAll(r.Old, "\n", "\\P"), strings.ReplaceAll(r.New, "\n", "\\P")})
			}
		} else {
			for _, r := range rs {
				if !strings.ContainsAny(r.Old+r.New, "\n") {
					adapted = append(adapted, r)
				}
			}
		}
		updated := replaceOnce(t.Text, adapted)
		if updated == t.Text {
			continue
		}
		if t.Kind == "MTEXT" && (strings.ContainsAny(updated, "{}") || strings.Contains(strings.ReplaceAll(updated, "\\P", ""), "\\")) {
			p.Warnings = append(p.Warnings, fmt.Sprintf("%s: 新内容包含复杂 MTEXT 标记", t.Handle))
			continue
		}
		if t.Kind != "MTEXT" && (strings.Contains(updated, "\n") || strings.Contains(updated, "\\P")) {
			p.Warnings = append(p.Warnings, fmt.Sprintf("%s: 单行对象不可包含换行", t.Handle))
			continue
		}
		b, e := toANSI(updated)
		if e != nil {
			p.Warnings = append(p.Warnings, fmt.Sprintf("%s: 新文字无法编码 GBK", t.Handle))
			continue
		}
		if len(b) > 240 {
			p.Warnings = append(p.Warnings, fmt.Sprintf("%s: 超过 240 字节安全限制", t.Handle))
			continue
		}
		c := Change{Kind: "TEXT", Name: t.Handle, Original: t.Text, New: updated, Role: t.Kind, Owner: t.Owner}
		if o.Width != 1 {
			if t.Kind == "MTEXT" {
				p.Warnings = append(p.Warnings, fmt.Sprintf("%s: MTEXT 不调整宽度，只替换文字", t.Handle))
			} else {
				old := 1.0
				if t.Width != "" {
					f, e := strconv.ParseFloat(t.Width, 64)
					if e != nil {
						p.Warnings = append(p.Warnings, "无效宽度: "+t.Handle)
						continue
					}
					old = f
				}
				nw := old * o.Width
				if math.IsNaN(nw) || math.IsInf(nw, 0) || nw <= 0 || nw > 100 {
					p.Warnings = append(p.Warnings, "新宽度越界: "+t.Handle)
					continue
				}
				c.OldWidth = fmt.Sprintf("%.12f", old)
				c.NewWidth = fmt.Sprintf("%.12f", nw)
			}
		}
		p.Changes = append(p.Changes, c)
	}
	var choices []XrefChoice
	for _, choice := range o.XrefChoices {
		if pathKey(choice.Source) == pathKey(scan.Source) {
			choices = append(choices, choice)
		}
	}
	if len(choices) > 0 {
		targets := o.FrameCandidates
		if len(targets) == 0 {
			targets = []string{strings.TrimSpace(o.ExpectedFrame)}
		}
		if targets[0] == "" {
			return p, errors.New("已勾选外部参照，但未指定新图框 B")
		}
		absoluteTargets := make([]string, 0, len(targets))
		sourceInfo, _ := os.Stat(scan.Source)
		for _, target := range targets {
			absolute, err := filepath.Abs(target)
			if err != nil {
				return p, err
			}
			if err = checkDwg2014(absolute); err != nil {
				return p, fmt.Errorf("目标图框 B 无效 %s: %w", target, err)
			}
			if targetInfo, err := os.Stat(absolute); err == nil && sourceInfo != nil && os.SameFile(sourceInfo, targetInfo) {
				return p, errors.New("目标图框不能是宿主 DWG 自身")
			}
			absoluteTargets = append(absoluteTargets, absolute)
		}
		absolute := absoluteTargets[0]
		seen := map[string]bool{}
		for _, choice := range choices {
			key := choice.Name + "\x00" + choice.SavedPath
			if seen[key] {
				continue
			}
			seen[key] = true
			found := false
			for _, x := range scan.Xrefs {
				if x.Name != choice.Name || x.SavedPath != choice.SavedPath {
					continue
				}
				found = true
				if x.Kind != "DIRECT" || (!scan.XrefReported && x.SavedPath == "") || x.Status == "Unloaded" || x.Status == "Unknown" {
					if scan.XrefReported {
						return p, fmt.Errorf("所选外参当前不可安全重定向：%s [%s]", x.Name, x.Status)
					}
					p.Warnings = append(p.Warnings, "外部参照不可安全重定向: "+x.Name)
					break
				}
				if len(absoluteTargets) > 1 || !savedPathPointsTo(x.SavedPath, absolute, scan.Source) || (scan.XrefReported && !loadedAt(x, absolute)) {
					change := Change{Kind: "XREF", Name: x.Name, Role: x.Kind, Original: x.SavedPath, New: absolute}
					if len(absoluteTargets) > 1 {
						change.FrameCandidates = absoluteTargets
					}
					p.Changes = append(p.Changes, change)
				}
				break
			}
			if !found {
				if scan.XrefReported {
					return p, fmt.Errorf("所选外参已经变化，请重新勾选：%s", choice.Name)
				}
				p.Warnings = append(p.Warnings, "所选外参在该图纸已变化或不存在: "+choice.Name)
			}
		}
	}
	if strings.TrimSpace(o.XrefOldPath) != "" {
		target := strings.TrimSpace(o.ExpectedFrame)
		if target == "" {
			return p, errors.New("设置旧图框 A 后，必须指定新图框 B 的完整路径")
		}
		absolute, err := filepath.Abs(target)
		if err != nil {
			return p, err
		}
		if err = checkDwg2014(absolute); err != nil {
			return p, fmt.Errorf("目标图框 B 无效: %w", err)
		}
		if sourceInfo, e1 := os.Stat(scan.Source); e1 == nil {
			if targetInfo, e2 := os.Stat(absolute); e2 == nil && os.SameFile(sourceInfo, targetInfo) {
				return p, errors.New("禁止将宿主 DWG 自身设置为 XREF 图框 B（会形成自引用）")
			}
		}
		for _, x := range scan.Xrefs {
			if !xrefMatch(x.SavedPath, o.XrefOldPath, scan.Source) {
				continue
			}
			if x.Kind != "DIRECT" {
				p.Warnings = append(p.Warnings, "嵌套外参不可从宿主直接改写: "+x.Name)
				continue
			}
			if strings.EqualFold(x.Name, "") || (strings.TrimSpace(x.SavedPath) == "") {
				p.Warnings = append(p.Warnings, "外参名称或保存路径为空，拒绝自动修改: "+x.Name)
				continue
			}
			if canonicalXref(x.SavedPath) == canonicalXref(absolute) {
				continue
			}
			p.Changes = append(p.Changes, Change{Kind: "XREF", Name: x.Name, Role: x.Kind, Original: x.SavedPath, New: absolute})
		}
		if !hasXrefChange(p.Changes) {
			p.Warnings = append(p.Warnings, "没有匹配的可写直接外参图框 A；请核实 Saved Path 或旧路径")
		}
	}
	if strings.TrimSpace(o.XrefSelector) != "" {
		selector := strings.ToLower(o.XrefSelector)
		for _, x := range scan.Xrefs {
			if strings.Contains(strings.ToLower(x.Name+" "+x.SavedPath), selector) {
				p.Warnings = append(p.Warnings, fmt.Sprintf("XREF %s: Saved Path=%s；只读校核，Found At 需 IM 面板复核", x.Name, x.SavedPath))
				if o.ExpectedFrame != "" && baseFont(x.SavedPath) != strings.ToLower(filepath.Base(o.ExpectedFrame)) {
					p.Warnings = append(p.Warnings, "XREF 与指定图框 B 名称不同: "+x.Name)
				}
			}
		}
	}
	if len(scan.Unsupported) > 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%d 个天正/代理/表格/复杂文字对象跳过", len(scan.Unsupported)))
	}
	return p, nil
}
func lispString(s string) (string, error) {
	if strings.ContainsAny(s, "\x00\n\r\t") {
		return "", errors.New("AutoLISP 字符串不允许控制字符")
	}
	if _, e := toANSI(s); e != nil {
		return "", fmt.Errorf("路径/文字无法编码为 GBK: %w", e)
	}
	return "\"" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "\"", "\\\"") + "\"", nil
}
func lispList(ss ...string) (string, error) {
	v := []string{}
	for _, s := range ss {
		x, e := lispString(s)
		if e != nil {
			return "", e
		}
		v = append(v, x)
	}
	return "(" + strings.Join(v, " ") + ")", nil
}
func makeExpression(mode, core, report string, changes []Change) (string, error) {
	if mode != "SCAN" && mode != "APPLY" && mode != "MEASURE" {
		return "", errors.New("非法模式")
	}
	if mode == "MEASURE" && len(changes) != 0 {
		return "", errors.New("L5 只读测量不接受任何修改指令")
	}
	fonts, texts, xrefs := []string{}, []string{}, []string{}
	for _, c := range changes {
		switch c.Kind {
		case "FONT":
			targets := c.FrameCandidates
			if len(targets) == 0 {
				targets = []string{c.New}
			}
			x, e := lispList(append([]string{c.Name, c.Role, c.Original}, targets...)...)
			if e != nil {
				return "", e
			}
			fonts = append(fonts, x)
		case "TEXT":
			x, e := lispList(c.Name, c.Role, c.Original, c.New, c.OldWidth, c.NewWidth)
			if e != nil {
				return "", e
			}
			texts = append(texts, x)
		case "XREF":
			x, e := lispList(c.Name, c.Role, c.Original, c.New)
			if e != nil {
				return "", e
			}
			xrefs = append(xrefs, x)
		default:
			return "", fmt.Errorf("未知修改类型 %s", c.Kind)
		}
	}
	a, e := lispString(core)
	if e != nil {
		return "", e
	}
	b, e := lispString(mode)
	if e != nil {
		return "", e
	}
	c, e := lispString(report)
	if e != nil {
		return "", e
	}
	runFunc := "cdrp:run"
	if mode == "MEASURE" {
		runFunc = "cdrp:l5-run"
	}
	return "(load " + a + ")\n(" + runFunc + " " + b + " " + c + " '(" + strings.Join(fonts, " ") + ") '(" + strings.Join(texts, " ") + ") '(" + strings.Join(xrefs, " ") + "))\n", nil
}

// Each real AutoCAD run keeps its trace under %%LOCALAPPDATA%%\CDRP2014\logs.
// An override exists for isolated tests and private deployments.
func taskLogRoot() string {
	root := os.Getenv("CDRP_LOG_DIR")
	if root == "" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = os.TempDir()
		}
		root = filepath.Join(base, "CDRP2014", "logs")
	}
	_ = os.MkdirAll(root, 0700)
	return root
}

func validateConsoleCodePage(codePage int) error {
	if codePage != 936 {
		return fmt.Errorf("AutoCAD 2014 中文脚本安全限制：当前 Windows ANSI 代码页 %d，不是 GBK 936。未执行任何 DWG 修改；需要验证 CAD 的中文编码环境。", codePage)
	}
	return nil
}

func runConsole(parent context.Context, console, dwg, mode, core string, changes []Change) (string, error) {
	if err := validateConsoleCodePage(activeANSI()); err != nil {
		return "", err
	}
	if !strings.EqualFold(filepath.Base(console), "accoreconsole.exe") {
		return "", errors.New("必须指定 AutoCAD 2014 accoreconsole.exe")
	}
	if st, e := os.Stat(console); e != nil || st.IsDir() {
		return "", fmt.Errorf("找不到 Core Console: %s", console)
	}
	if _, e := os.Stat(dwg); e != nil {
		return "", e
	}
	folder, e := os.MkdirTemp(taskLogRoot(), "task_")
	if e != nil {
		return "", e
	}
	// Persist the script, CAD output, and result.tsv for troubleshooting.
	task := filepath.Join(folder, "job.lsp")
	script := filepath.Join(folder, "run.scr")
	log := filepath.Join(folder, "result.tsv")
	exp, e := makeExpression(mode, core, log, changes)
	if e != nil {
		return "", e
	}
	report := ""
	dll, _ := parent.Value(xrefReportKey{}).(string)
	if mode == "APPLY" && hasXrefChange(changes) && dll == "" {
		return "", errors.New("缺少图框尺寸校验模块，未执行 XREF 替换")
	}
	if dll != "" && mode == "SCAN" {
		report = filepath.Join(folder, "xref_found.tsv")
		exp += "(command \"CDRP_XREF_REPORT\")\n"
	}
	gb, e := toANSI(exp)
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(task, gb, 0600); e != nil {
		return "", e
	}
	quoted, e := lispString(task)
	if e != nil {
		return "", e
	}
	scriptText := "(load " + quoted + ")\n"
	if dll != "" {
		trust, err := xrefReaderExpression(core, folder, dll, mode == "SCAN" || hasXrefChange(changes))
		if err != nil {
			return "", err
		}
		scriptText = trust + scriptText + "(setvar \"TRUSTEDPATHS\" cdrp:trusted)\n"
	}
	scr, e := toANSI(scriptText + "_.QUIT\n_Y\n")
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(script, scr, 0600); e != nil {
		return "", e
	}
	ctx, cancel := context.WithTimeout(parent, 180*time.Second)
	defer cancel()
	args := []string{"/i", dwg, "/s", script}
	if mode == "SCAN" || mode == "MEASURE" {
		args = append(args, "/readonly")
	}
	cmd := exec.CommandContext(ctx, console, args...)
	if dll != "" {
		cmd.Dir = filepath.Dir(dwg)
	}
	if report != "" {
		cmd.Env = append(os.Environ(), "CDRP_XREF_REPORT_FILE="+report)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	e = cmd.Run()
	_ = os.WriteFile(filepath.Join(folder, "console.txt"), out.Bytes(), 0600)
	if ctx.Err() != nil {
		return "", fmt.Errorf("AutoCAD 批处理超时/取消: %w", ctx.Err())
	}
	rawBytes, er := os.ReadFile(log)
	if er != nil {
		return "", fmt.Errorf("AutoCAD 没有生成扫描日志: %v；exit=%v；控制台输出=%s", er, e, trimStr(fromANSI(out.Bytes()), 600))
	}
	raw := fromANSI(rawBytes)
	if e != nil {
		return raw, fmt.Errorf("AutoCAD 进程退出失败: %v；%s", e, trimStr(fromANSI(out.Bytes()), 600))
	}
	if report != "" {
		contents, err := os.ReadFile(report)
		if err != nil {
			return "", fmt.Errorf("AutoCAD 未生成实际外参路径报告：%w", err)
		}
		return mergeXrefReport(raw, string(contents))
	}
	return raw, nil
}
func trimStr(s string, max int) string {
	if len(s) > max {
		return s[len(s)-max:]
	}
	return s
}

// Always open a disposable DWG snapshot. Some AutoCAD 2014 Core Console
// configurations touch the input even when launched with /readonly.
// The original drawing is NEVER passed to the scanning process.
func scanFile(ctx context.Context, console, dwg, core string) (Scan, error) {
	before, e := shaFile(dwg)
	if e != nil {
		return Scan{}, e
	}
	var snapshot string
	if dll, _ := ctx.Value(xrefReportKey{}).(string); dll != "" {
		// Sibling snapshot keeps the host directory for relative and no-path refs.
		stem := filepath.Join(filepath.Dir(dwg), ".CDRP_SCAN_"+newToken())
		snapshot = stem + ".dwg"
		defer func() {
			for _, ext := range []string{".dwg", ".dwl", ".dwl2", ".bak"} {
				_ = os.Remove(stem + ext)
			}
		}()
	} else {
		workspace, err := os.MkdirTemp("", "CDRP_SCAN_SANDBOX_")
		if err != nil {
			return Scan{}, err
		}
		defer os.RemoveAll(workspace)
		snapshot = filepath.Join(workspace, "scan_snapshot.dwg")
	}
	if e = copyFile(dwg, snapshot); e != nil {
		return Scan{}, e
	}
	// The source may change while the snapshot is being copied. Reject a stale plan.
	if copied, err := shaFile(snapshot); err != nil || copied != before {
		return Scan{}, errors.New("创建扫描快照时原 DWG 已变化，停止；请关闭其他编辑进程")
	}
	raw, e := runConsole(ctx, console, snapshot, "SCAN", core, nil)
	if e != nil {
		return Scan{}, e
	}
	after, e := shaFile(dwg)
	if e != nil {
		return Scan{}, e
	}
	if before != after {
		return Scan{}, errors.New("扫描期间原 DWG 被其他程序修改；拒绝生成过期计划")
	}
	return parseScan(dwg, raw, before)
}
func verifyPlan(plan Plan, post Scan) []string {
	fail := []string{}
	styles := map[string]Style{}
	for _, s := range post.Styles {
		styles[s.Name] = s
	}
	xrefs := map[string]Xref{}
	for _, x := range post.Xrefs {
		xrefs[x.Name] = x
	}
	texts := map[string]TextObject{}
	for _, t := range post.Texts {
		texts[t.Handle+":"+t.Kind] = t
	}
	for _, c := range plan.Changes {
		if c.Kind == "FONT" {
			s, ok := styles[c.Name]
			font := s.Main
			if c.Role == "BIG" {
				font = s.Big
			}
			if !ok || !fontMatchesTarget(font, c.New) {
				fail = append(fail, "文字样式字体回读不一致: "+c.Name)
			}
		} else if c.Kind == "XREF" {
			x, ok := xrefs[c.Name]
			if !ok || !savedPathPointsTo(x.SavedPath, c.New, post.Source) {
				fail = append(fail, "外参 Saved Path 回读不一致: "+c.Name)
			}
			if plan.Scan.XrefReported && (!post.XrefReported || !loadedAt(x, c.New)) {
				fail = append(fail, fmt.Sprintf("外参实际加载路径不一致：%s [%s] %s，预期 %s", c.Name, x.Status, x.FoundAt, c.New))
			}
		} else {
			t, ok := texts[c.Name+":"+c.Role]
			if !ok || t.Text != c.New {
				fail = append(fail, "文字对象回读不一致: "+c.Name)
			}
			if ok && c.NewWidth != "" {
				n, e1 := strconv.ParseFloat(t.Width, 64)
				w, e2 := strconv.ParseFloat(c.NewWidth, 64)
				if t.Width == "" {
					n = 1
				}
				if e1 != nil && t.Width != "" || e2 != nil || math.Abs(n-w) > 1e-7 {
					fail = append(fail, "文字宽度回读不一致: "+c.Name)
				}
			}
		}
	}
	changedXrefs := map[string]bool{}
	for _, c := range plan.Changes {
		if c.Kind == "XREF" {
			changedXrefs[c.Name] = true
		}
	}
	if len(xrefs) != len(plan.Scan.Xrefs) && !hasXrefChange(plan.Changes) {
		fail = append(fail, "外参定义数量发生变化")
	}
	beforeXrefs := make(map[string]bool, len(plan.Scan.Xrefs))
	for _, x := range plan.Scan.Xrefs {
		beforeXrefs[x.Name] = true
		if x.Kind == "NESTED" && changedXrefs[strings.SplitN(x.Name, "|", 2)[0]] {
			continue
		}
		now, ok := xrefs[x.Name]
		if !ok {
			fail = append(fail, "外参定义丢失: "+x.Name)
			continue
		}
		oldflags, er1 := strconv.Atoi(x.Flags)
		newflags, er2 := strconv.Atoi(now.Flags)
		if now.Kind != x.Kind || er1 != nil || er2 != nil || (oldflags&12) != (newflags&12) {
			fail = append(fail, "外参类型发生变化: "+x.Name)
		}
		if !changedXrefs[x.Name] && now.SavedPath != x.SavedPath {
			fail = append(fail, "未计划修改的 XREF 变化: "+x.Name)
		}
		if x.Kind == "DIRECT" && !changedXrefs[x.Name] && plan.Scan.XrefReported &&
			(now.Status != x.Status || canonicalXref(now.FoundAt) != canonicalXref(x.FoundAt)) {
			fail = append(fail, "其他直接外参的加载状态或路径发生变化: "+x.Name)
		}
	}
	for _, x := range post.Xrefs {
		if x.Kind == "NESTED" && changedXrefs[strings.SplitN(x.Name, "|", 2)[0]] {
			continue
		}
		if !beforeXrefs[x.Name] {
			fail = append(fail, "出现未计划的外参定义: "+x.Name)
		}
	}
	placements := map[string]InsertInfo{}
	for _, v := range post.Inserts {
		placements[v.Handle] = v
	}
	if len(plan.Scan.Inserts) != len(post.Inserts) {
		fail = append(fail, "INSERT 实例总数发生变化")
	}
	for _, prev := range plan.Scan.Inserts {
		if now, ok := placements[prev.Handle]; !ok || now != prev {
			fail = append(fail, "INSERT 位置/比例/角度或名称发生变化: "+prev.Handle)
		}
	}
	if len(plan.Scan.ClipSettings) != len(post.ClipSettings) {
		fail = append(fail, "裁剪设置数量发生变化")
	}
	for handle, settings := range plan.Scan.ClipSettings {
		if post.ClipSettings[handle] != settings {
			fail = append(fail, "裁剪设置发生变化: "+handle)
		}
	}
	changedTexts := map[string]bool{}
	changedFonts := map[string]bool{}
	for _, c := range plan.Changes {
		if c.Kind == "TEXT" {
			changedTexts[c.Name+":"+c.Role] = true
		} else {
			changedFonts[c.Name+":"+c.Role] = true
		}
	}
	for _, t := range plan.Scan.Texts {
		if !changedTexts[t.Handle+":"+t.Kind] {
			now, ok := texts[t.Handle+":"+t.Kind]
			if !ok || now.Text != t.Text || now.Width != t.Width {
				fail = append(fail, "非目标文字发生变化: "+t.Handle)
			}
		}
	}
	for _, s := range plan.Scan.Styles {
		if s.Dependency == "XREF_DEPENDENT" && changedXrefs[strings.SplitN(s.Name, "|", 2)[0]] {
			continue
		}
		now, ok := styles[s.Name]
		if !ok {
			fail = append(fail, "文字样式消失: "+s.Name)
			continue
		}
		if (!changedFonts[s.Name+":MAIN"] && s.Main != now.Main) || (!changedFonts[s.Name+":BIG"] && s.Big != now.Big) {
			fail = append(fail, "非目标字体变化: "+s.Name)
		}
	}
	return fail
}
func safeOutputPath(outputRoot, source string) (string, error) {
	if outputRoot == "" {
		return "", errors.New("请指定独立输出目录")
	}
	suffix := sha256.Sum256([]byte(pathKey(source)))
	bucket := hex.EncodeToString(suffix[:4])
	folder := filepath.Join(outputRoot, bucket)
	if e := os.MkdirAll(folder, 0755); e != nil {
		return "", e
	}
	return numberedCopyPath(folder, source, "_修复")
}

var verifiedCopyFilename = regexp.MustCompile(`(?i)_(修复|CDRP_FIXED)(_[0-9]{4})?\.dwg$`)

func numberedCopyPath(folder, source, suffix string) (string, error) {
	base := filepath.Base(source)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if marker := verifiedCopyFilename.FindStringIndex(base); marker != nil {
		stem = base[:marker[0]]
	}
	for n := 1; n < 10000; n++ {
		extra := ""
		if n > 1 {
			extra = fmt.Sprintf("_%04d", n)
		}
		path := filepath.Join(folder, stem+suffix+extra+".dwg")
		if _, err := os.Lstat(path); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if suffix == "_修复" {
			if _, err := os.Lstat(drawingBackupPath(path)); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				return "", err
			}
		}
		return path, nil
	}
	return "", errors.New("输出副本编号已耗尽")
}

func copyFile(src, dst string) error {
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, in)
	if se := out.Sync(); e == nil {
		e = se
	}
	if ce := out.Close(); e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(dst)
	}
	return e
}

// Any relative/no-path XREF in the host requires a sibling copy so that
// untouched references continue resolving against the SAME host directory.
func requiresSiblingCopy(p Plan) bool {
	for _, x := range p.Scan.Xrefs {
		v := strings.TrimSpace(x.SavedPath)
		if v == "" || !filepath.IsAbs(v) {
			return true
		}
	}
	return false
}
func siblingOutputPath(src string) (string, error) {
	return numberedCopyPath(filepath.Dir(src), src, "_修复")
}

func drawingBackupPath(dwg string) string {
	return strings.TrimSuffix(dwg, filepath.Ext(dwg)) + ".bak"
}

func removeRedundantDrawingBackup(path, sourceChecksum string) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	checksum, err := shaFile(path)
	if err != nil || checksum != sourceChecksum {
		return
	}
	latest, err := os.Lstat(path)
	if err == nil && os.SameFile(info, latest) && latest.ModTime().Equal(info.ModTime()) {
		// The verified DWG is the deliverable. This backup is byte-identical
		// to the still-present source, and this pathname was free before save.
		_ = os.Remove(path)
	}
}

func omitSkippedXrefs(plan *Plan, raw string) {
	skipped := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		parts := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(parts) == 3 && parts[0] == "XREF_SKIPPED" {
			reason := unesc(parts[2])
			if strings.HasPrefix(reason, "XREF_FRAME_SIZE_") {
				reason = strings.Replace(reason, "XREF_FRAME_SIZE_MISMATCH", "图框规格不同", 1)
				reason = strings.Replace(reason, "XREF_FRAME_SIZE_UNKNOWN", "无法确认图框规格", 1)
				reason = strings.Replace(reason, "XREF_FRAME_SIZE_AMBIGUOUS", "多个候选图框规格相同", 1)
				skipped[unesc(parts[1])] = reason
			}
		}
	}
	if len(skipped) == 0 {
		return
	}
	changes := make([]Change, 0, len(plan.Changes))
	for _, change := range plan.Changes {
		if reason, ok := skipped[change.Name]; ok && change.Kind == "XREF" {
			plan.SkippedXrefs = append(plan.SkippedXrefs, change.Name+"："+reason)
			continue
		}
		changes = append(changes, change)
	}
	plan.Changes = changes
}

func verifySelectedTargets(plan *Plan, raw string) error {
	selected := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(fields) == 3 && fields[0] == "XREF_TARGET" {
			name, target := unesc(fields[1]), unesc(fields[2])
			if previous, ok := selected[name]; ok && previous != target {
				return fmt.Errorf("参照 %s 返回了多个实际候选", name)
			}
			selected[name] = target
		}
	}
	for i := range plan.Changes {
		change := &plan.Changes[i]
		if len(change.FrameCandidates) == 0 {
			continue
		}
		target := selected[change.Name]
		match := false
		for _, candidate := range change.FrameCandidates {
			if canonicalXref(target) == canonicalXref(candidate) {
				change.New, match = candidate, true
				break
			}
		}
		if !match {
			return fmt.Errorf("参照 %s 未报告有效的选中图框", change.Name)
		}
	}
	return nil
}

func applyPlan(ctx context.Context, console, core, outdir string, p *Plan) (output string, failure error) {
	if len(p.Changes) == 0 {
		return "", errors.New("没有待写入变更")
	}
	now, e := shaFile(p.Scan.Source)
	if e != nil {
		return "", e
	}
	if now != p.Scan.Checksum {
		return "", errors.New("扫描后原图已发生变化，拒绝执行")
	}
	var dst string
	if (p.Scan.XrefReported && hasXrefChange(p.Changes)) || requiresSiblingCopy(*p) {
		dst, e = siblingOutputPath(p.Scan.Source)
	} else {
		dst, e = safeOutputPath(outdir, p.Scan.Source)
	}
	if e != nil {
		return "", e
	}
	if e = copyFile(p.Scan.Source, dst); e != nil {
		return "", e
	}
	defer func() {
		if failure == nil {
			return
		}
		review, err := numberedCopyPath(filepath.Dir(dst), p.Scan.Source, "_待复核")
		if err == nil {
			// Exclusive creation prevents overwriting an existing review copy.
			err = copyFile(dst, review)
			if err == nil {
				output = review
				err = os.Remove(dst)
			}
		}
		if err != nil {
			failure = fmt.Errorf("%w；移动到待复核副本时出错：%v", failure, err)
		}
	}()
	raw, e := runConsole(ctx, console, dst, "APPLY", core, p.Changes)
	if e != nil {
		return dst, e
	}
	omitSkippedXrefs(p, raw)
	if len(p.Changes) == 0 && len(p.SkippedXrefs) > 0 && strings.Contains(raw, "RESULT\tSKIPPED") {
		if err := os.Remove(dst); err != nil {
			return dst, err
		}
		return "", nil
	}
	if !strings.Contains(raw, "SAVED\tCOMMAND_COMPLETED") || !strings.Contains(raw, "RESULT\tAPPLIED") {
		return dst, errors.New("AutoCAD 未确认保存：" + trimStr(raw, 700))
	}
	if err := verifySelectedTargets(p, raw); err != nil {
		return dst, err
	}
	post, e := scanFile(ctx, console, dst, core)
	if e != nil {
		return dst, e
	}
	errs := verifyPlan(*p, post)
	if len(errs) > 0 {
		return dst, fmt.Errorf("重开回读失败：%s", strings.Join(errs[:min(len(errs), 8)], "; "))
	}
	after, e := shaFile(p.Scan.Source)
	if e != nil {
		return dst, e
	}
	if after != p.Scan.Checksum {
		return dst, errors.New("处理期间源 DWG 变化，已将副本隔离")
	}
	p.VerifiedFrames, p.FrameError, p.VerifiedChecksum = post.ModelFrames, post.FrameError, post.Checksum
	removeRedundantDrawingBackup(drawingBackupPath(dst), p.Scan.Checksum)
	return dst, nil
}
func plotRisks(s Scan, expected string) []string {
	risks := []string{}
	missing := 0
	ttf := false
	for _, sty := range s.Styles {
		if sty.MainStatus == "MISSING_SHX" {
			missing++
		}
		if sty.BigStatus == "MISSING_SHX" {
			missing++
		}
		if sty.MainStatus == "UNVERIFIED_TTF" || sty.BigStatus == "UNVERIFIED_TTF" {
			ttf = true
		}
	}
	if missing > 0 {
		risks = append(risks, fmt.Sprintf("缺失 SHX 字体引用 %d 处", missing))
	}
	if ttf {
		risks = append(risks, "TTF 字体尚未图形界面核实")
	}
	if len(s.Xrefs) > 0 && !s.XrefReported {
		risks = append(risks, fmt.Sprintf("%d 个 XREF 的加载路径待核对", len(s.Xrefs)))
	}
	if expected != "" {
		if _, e := os.Stat(expected); e != nil {
			risks = append(risks, "正确图框 B 文件不存在")
		} else {
			found := false
			for _, x := range s.Xrefs {
				if canonicalXref(x.SavedPath) == canonicalXref(expected) {
					found = true
				}
			}
			if !found {
				risks = append(risks, "XREF Saved Path 未精确指向图框 B（可能待执行替换）")
			}
		}
	}
	if len(s.Unsupported) > 0 {
		risks = append(risks, fmt.Sprintf("%d 个未支持的天正/代理/表格/复杂对象", len(s.Unsupported)))
	}
	risks = append(risks, "AutoCAD 2014 打印驱动、CTB/STB、图幅与 PDF 输出未实机验收")
	return risks
}
func saveSummaryCSV(path string, rows [][]string) error {
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	defer f.Close()
	f.Write([]byte{0xef, 0xbb, 0xbf})
	w := csv.NewWriter(f)
	if e = w.Write([]string{"源 DWG", "执行状态", "副本路径", "修改数量", "备注"}); e != nil {
		return e
	}
	if e = w.WriteAll(rows); e != nil {
		return e
	}
	w.Flush()
	return w.Error()
}

var generatedCopySuffix = regexp.MustCompile(`_(修复|待复核)(_[0-9]{4})?\.dwg$`)

func safeDWG(path string) bool {
	l := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(l, ".dwg") && !strings.HasPrefix(l, ".cdrp_scan_") && !strings.Contains(l, "_cdrp_fixed") && !strings.Contains(l, "_needs_review") && !generatedCopySuffix.MatchString(l)
}
func discoverDWG(folder string, rec bool) ([]string, error) {
	st, e := os.Stat(folder)
	if e != nil || !st.IsDir() {
		return nil, errors.New("目录不存在")
	}
	out := []string{}
	if rec {
		e = filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if strings.EqualFold(d.Name(), "CDRP_OUTPUT") {
					return filepath.SkipDir
				}
				return nil
			}
			if safeDWG(path) {
				out = append(out, path)
			}
			if len(out) > 50000 {
				return errors.New("文件数量超出 50000 张安全上限")
			}
			return nil
		})
	} else {
		list, err := os.ReadDir(folder)
		e = err
		if e == nil {
			for _, d := range list {
				if !d.IsDir() && safeDWG(d.Name()) {
					out = append(out, filepath.Join(folder, d.Name()))
					if len(out) > 50000 {
						return nil, errors.New("文件数量超出 50000 张安全上限")
					}
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, e
}
