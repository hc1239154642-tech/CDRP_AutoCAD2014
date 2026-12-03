package main

// M06 v0.2.2: evidence-bound print/sheet manifest; intentionally no printing,
// file mutation, NETLOAD, untrusted binary execution, PC3 patching, or CAD commands.
// Candidate sequence is deterministic but remains provisional until host review.

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type M06FusionOptions struct {
	Sources          []string `json:"sources"`
	ScaleDenominator float64  `json:"scale_denominator"`
	OutputPDF        bool     `json:"output_pdf"`
	OutputPNG        bool     `json:"output_png"`
	MergePDF         bool     `json:"merge_pdf"`
	PC3              string   `json:"pc3"`
	PlotStyle        string   `json:"plot_style"`
}
type M06FusionSheet struct {
	Source       string   `json:"source"`
	SourceSHA256 string   `json:"source_sha256"`
	Owner        string   `json:"owner"`
	FrameHandle  string   `json:"frame_handle"`
	BlockName    string   `json:"block_name"`
	CandidateNo  int      `json:"candidate_no"`
	FilenameStem string   `json:"filename_stem"`
	WorldBounds  *L5Rect  `json:"world_bounds,omitempty"`
	Paper        string   `json:"paper,omitempty"`
	Orientation  string   `json:"orientation,omitempty"`
	Scale        string   `json:"scale,omitempty"`
	PC3          string   `json:"pc3,omitempty"`
	PlotStyle    string   `json:"plot_style,omitempty"`
	OutputPDF    bool     `json:"output_pdf"`
	OutputPNG    bool     `json:"output_png"`
	MergePDF     bool     `json:"merge_pdf"`
	Status       string   `json:"status"`
	Blockers     []string `json:"blockers"`
}
type M06FusionManifest struct {
	Protocol        string           `json:"protocol"`
	Mode            string           `json:"mode"`
	Sources         []string         `json:"sources"`
	Sheets          []M06FusionSheet `json:"sheets"`
	Blocked         int              `json:"blocked"`
	Executable      int              `json:"executable"`
	Warnings        []string         `json:"warnings"`
	M04WriteAllowed bool             `json:"m04_write_allowed"`
	M06PrintAllowed bool             `json:"m06_print_allowed"`
}

func m06SafeToken(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r > 127 || !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
		if b.Len() >= 58 {
			break
		}
	}
	t := strings.Trim(b.String(), "_. ")
	if t == "" {
		t = "unnamed"
	}
	return t
}
func m06CSVSafe(s string) string {
	// Excel and other spreadsheet apps may ignore leading Unicode whitespace
	// before a formula marker. Prefix the original value, not the trimmed value.
	trimmed := strings.TrimSpace(s)
	first, _ := utf8.DecodeRuneInString(trimmed)
	if first == '=' || first == '+' || first == '-' || first == '@' {
		return "'" + s
	}
	return s
}

func m06SourceID(s string) string {
	h := sha256.Sum256([]byte(pathKey(s)))
	return hex.EncodeToString(h[:6])
}
func m06AppendOnce(s []string, x string) []string {
	for _, p := range s {
		if p == x {
			return s
		}
	}
	return append(s, x)
}
func m06RectWorld(ins L5MeasuredInsert, block L5MeasuredBlock) (*L5Rect, string) {
	if ins.Owner != "MODEL" && ins.Owner != "PAPER" {
		return nil, "UNSUPPORTED_INSERT_OWNER"
	}
	if !m04NormalXY(ins.Normal) {
		return nil, "OCS_NOT_XY"
	}
	if !l5Finite(ins.ScaleX) || !l5Finite(ins.ScaleY) || !l5Finite(ins.ScaleZ) ||
		ins.ScaleX <= 0 || ins.ScaleY <= 0 || math.Abs(ins.ScaleX-ins.ScaleY) > 1e-8 || math.Abs(ins.ScaleZ-1) > 1e-8 {
		return nil, "MIRROR_NONUNIFORM_OR_Z_SCALE"
	}
	if !l5Finite(ins.Rotation) {
		return nil, "INVALID_ROTATION"
	}
	pos, err := l5XY(ins.OriginOCS)
	if err != nil {
		return nil, "INVALID_INSERT_ORIGIN"
	}
	base, err := l5XY(block.Base)
	if err != nil {
		return nil, "BLOCK_BASE_INVALID"
	}
	local, err := m04LocalRect(block)
	if err != nil {
		return nil, "FRAME_RECTANGLE_UNVERIFIED"
	}
	profile := L5Point{X: base.X, Y: base.Y}
	corners := []L5Point{
		l5Corner(pos, profile, ins.ScaleX, ins.ScaleY, ins.Rotation, local.MinX, local.MinY),
		l5Corner(pos, profile, ins.ScaleX, ins.ScaleY, ins.Rotation, local.MaxX, local.MinY),
		l5Corner(pos, profile, ins.ScaleX, ins.ScaleY, ins.Rotation, local.MaxX, local.MaxY),
		l5Corner(pos, profile, ins.ScaleX, ins.ScaleY, ins.Rotation, local.MinX, local.MaxY),
	}
	bounds := &L5Rect{MinX: corners[0].X, MinY: corners[0].Y, MaxX: corners[0].X, MaxY: corners[0].Y}
	for _, p := range corners[1:] {
		bounds.MinX = math.Min(bounds.MinX, p.X)
		bounds.MinY = math.Min(bounds.MinY, p.Y)
		bounds.MaxX = math.Max(bounds.MaxX, p.X)
		bounds.MaxY = math.Max(bounds.MaxY, p.Y)
	}
	return bounds, ""
}

// m06SortRows is deterministic and never conflates MODEL/PAPER or known
// with unknown bounds. Rows use a fixed anchor Y, not a non-transitive comparator.
func m06SortRows(rows []M06FusionSheet) []M06FusionSheet {
	out := make([]M06FusionSheet, 0, len(rows))
	for _, owner := range []string{"MODEL", "PAPER"} {
		var known, unknown []M06FusionSheet
		for _, r := range rows {
			if r.Owner != owner {
				continue
			}
			if r.WorldBounds == nil {
				unknown = append(unknown, r)
			} else {
				known = append(known, r)
			}
		}
		sort.SliceStable(known, func(i, j int) bool {
			if known[i].WorldBounds.MaxY != known[j].WorldBounds.MaxY {
				return known[i].WorldBounds.MaxY > known[j].WorldBounds.MaxY
			}
			return known[i].WorldBounds.MinX < known[j].WorldBounds.MinX
		})
		type band struct {
			anchorY, anchorHeight float64
			items                 []M06FusionSheet
		}
		bands := []band{}
		for _, r := range known {
			h := r.WorldBounds.MaxY - r.WorldBounds.MinY
			matched := -1
			for i := range bands {
				tol := math.Max(1e-6, 0.12*math.Min(h, bands[i].anchorHeight))
				if math.Abs(r.WorldBounds.MaxY-bands[i].anchorY) <= tol {
					matched = i
					break
				}
			}
			if matched < 0 {
				bands = append(bands, band{anchorY: r.WorldBounds.MaxY, anchorHeight: h, items: []M06FusionSheet{r}})
			} else {
				bands[matched].items = append(bands[matched].items, r)
			}
		}
		sort.SliceStable(bands, func(i, j int) bool { return bands[i].anchorY > bands[j].anchorY })
		for _, b := range bands {
			sort.SliceStable(b.items, func(i, j int) bool {
				if b.items[i].WorldBounds.MinX != b.items[j].WorldBounds.MinX {
					return b.items[i].WorldBounds.MinX < b.items[j].WorldBounds.MinX
				}
				return b.items[i].FrameHandle < b.items[j].FrameHandle
			})
			out = append(out, b.items...)
		}
		sort.SliceStable(unknown, func(i, j int) bool { return unknown[i].FrameHandle < unknown[j].FrameHandle })
		out = append(out, unknown...)
	}
	return out
}

func m06BuildManifest(audits []L5MeasureAudit, requested []string, opts M06FusionOptions) M06FusionManifest {
	out := M06FusionManifest{Protocol: "CDRP_M06_FUSION_MANIFEST_V1", Mode: "READ_ONLY_NO_PLOT_NO_WRITE", Sources: append([]string{}, requested...), Sheets: []M06FusionSheet{}, Warnings: []string{}, M04WriteAllowed: false, M06PrintAllowed: false}
	bySource := map[string]L5MeasureAudit{}
	for _, a := range audits {
		bySource[pathKey(a.Source)] = a
	}
	for _, source := range requested {
		a, found := bySource[pathKey(source)]
		if !found || a.Protocol != "CDRP_L5_MEASURE_V1" || a.Mode != "READ_ONLY_MEASURE" || a.SourceSHA256 == "" {
			out.Sheets = append(out.Sheets, M06FusionSheet{Source: source, Status: "BLOCKED", Blockers: []string{"SOURCE_NOT_MEASURED_OR_PROTOCOL_INVALID", "M06_PRINT_DISABLED"}})
			continue
		}
		mm, mmOK := m04UnitsMM(a.Insunits)
		blockDefs := map[string][]L5MeasuredBlock{}
		for _, b := range a.Blocks {
			blockDefs[strings.ToUpper(b.Name)] = append(blockDefs[strings.ToUpper(b.Name)], b)
		}
		rows := []M06FusionSheet{}
		handles := map[string]bool{}
		for _, in := range a.Inserts {
			if in.Owner != "MODEL" && in.Owner != "PAPER" {
				continue
			}
			row := M06FusionSheet{Source: source, SourceSHA256: a.SourceSHA256, Owner: in.Owner, FrameHandle: in.Handle, BlockName: in.Block, Status: "BLOCKED", Blockers: []string{}, PC3: opts.PC3, PlotStyle: opts.PlotStyle, OutputPDF: opts.OutputPDF, OutputPNG: opts.OutputPNG, MergePDF: opts.MergePDF}
			key := in.Owner + ":" + strings.ToUpper(in.Handle)
			if in.Handle == "" || handles[key] {
				row.Blockers = append(row.Blockers, "DUPLICATE_OR_EMPTY_HANDLE")
			}
			handles[key] = true
			defs := blockDefs[strings.ToUpper(in.Block)]
			if len(defs) != 1 {
				row.Blockers = append(row.Blockers, "BLOCK_DEFINITION_MISSING_OR_AMBIGUOUS")
			} else {
				b := defs[0]
				if world, reason := m06RectWorld(in, b); reason != "" {
					row.Blockers = append(row.Blockers, reason)
				} else {
					row.WorldBounds = world
					worldWidth := row.WorldBounds.MaxX - row.WorldBounds.MinX
					worldHeight := row.WorldBounds.MaxY - row.WorldBounds.MinY
					if mmOK && opts.ScaleDenominator > 0 && l5Finite(opts.ScaleDenominator) {
						row.Paper, row.Orientation = l5Paper(worldWidth, worldHeight, mm, opts.ScaleDenominator)
					}
					if row.Paper == "" {
						row.Blockers = append(row.Blockers, "PAPER_SIZE_SCALE_UNMATCHED")
					}
					if math.Abs(math.Sin(in.Rotation)) > 1e-8 {
						row.Blockers = append(row.Blockers, "ROTATED_WINDOW_NEEDS_HOST_REVIEW")
					}
				}
			}
			if !mmOK {
				row.Blockers = append(row.Blockers, "DRAWING_UNITS_UNVERIFIED")
			}
			if !l5Finite(opts.ScaleDenominator) || opts.ScaleDenominator <= 0 {
				row.Blockers = append(row.Blockers, "EXPLICIT_SCALE_REQUIRED")
			} else {
				row.Scale = "1:" + strconv.FormatFloat(opts.ScaleDenominator, 'f', -1, 64)
			}
			if !opts.OutputPDF {
				row.Blockers = append(row.Blockers, "PDF_NOT_SELECTED")
			}
			if opts.OutputPNG {
				row.Blockers = append(row.Blockers, "PNG_NEEDS_VALIDATED_PDF_AND_OFFLINE_CONVERSION")
			}
			if opts.MergePDF {
				row.Blockers = append(row.Blockers, "MULTIPAGE_NATIVE_BACKEND_UNVERIFIED_AND_QUARANTINED")
			}
			if strings.TrimSpace(opts.PC3) == "" {
				row.Blockers = append(row.Blockers, "PDF_PC3_NOT_SELECTED")
			}
			if strings.TrimSpace(opts.PlotStyle) == "" {
				row.Blockers = append(row.Blockers, "CTB_STB_NOT_SELECTED")
			}
			if in.Owner == "PAPER" {
				row.Blockers = append(row.Blockers, "PAPER_LAYOUT_NAME_NOT_CAPTURED")
			}
			row.Blockers = append(row.Blockers, "FRAME_ROLE_AND_TITLE_NOT_VERIFIED", "PC3_CTB_STB_MEDIA_NOT_HOST_VERIFIED", "XREF_FOUND_AT_NOT_VERIFIED", "M06_PRINT_DISABLED")
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			out.Sheets = append(out.Sheets, M06FusionSheet{Source: source, SourceSHA256: a.SourceSHA256, Status: "BLOCKED", Blockers: []string{"NO_FRAME_INSERTS", "M06_PRINT_DISABLED"}})
			continue
		}
		rows = m06SortRows(rows)
		for i := range rows {
			rows[i].CandidateNo = i + 1
			rows[i].FilenameStem = fmt.Sprintf("%03d_%s_%s_%s", i+1, m06SafeToken(filepath.Base(strings.TrimSuffix(source, filepath.Ext(source)))), m06SafeToken(rows[i].FrameHandle), m06SourceID(source))
			rows[i].Blockers = m06AppendOnce(rows[i].Blockers, "SHEET_SEQUENCE_PROVISIONAL_REVIEW_REQUIRED")
			out.Sheets = append(out.Sheets, rows[i])
		}
	}
	out.Blocked = len(out.Sheets)
	return out
}

func m06WriteCSV(w io.Writer, report M06FusionManifest) error {
	c := csv.NewWriter(w)
	if err := c.Write([]string{"DWG", "DWG_SHA256", "Owner", "Handle", "Block", "CandidateNo", "FilenameStem", "BoundsMinX", "BoundsMinY", "BoundsMaxX", "BoundsMaxY", "Paper", "Orientation", "Scale", "PDF", "PNG", "MergePDF", "PC3", "CTB_STB", "Status", "Blockers"}); err != nil {
		return err
	}
	for _, s := range report.Sheets {
		bb := []string{"", "", "", ""}
		if s.WorldBounds != nil {
			bb = []string{strconv.FormatFloat(s.WorldBounds.MinX, 'f', 6, 64), strconv.FormatFloat(s.WorldBounds.MinY, 'f', 6, 64), strconv.FormatFloat(s.WorldBounds.MaxX, 'f', 6, 64), strconv.FormatFloat(s.WorldBounds.MaxY, 'f', 6, 64)}
		}
		row := []string{s.Source, s.SourceSHA256, s.Owner, s.FrameHandle, s.BlockName, strconv.Itoa(s.CandidateNo), s.FilenameStem, bb[0], bb[1], bb[2], bb[3], s.Paper, s.Orientation, s.Scale, strconv.FormatBool(s.OutputPDF), strconv.FormatBool(s.OutputPNG), strconv.FormatBool(s.MergePDF), s.PC3, s.PlotStyle, s.Status, strings.Join(s.Blockers, ";")}
		for i := range row {
			row[i] = m06CSVSafe(row[i])
		}
		if err := c.Write(row); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}
func m06Marshal(r M06FusionManifest) ([]byte, error) { return json.MarshalIndent(r, "", "  ") }
