package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fusionFixture(source string) L5MeasureAudit {
	return L5MeasureAudit{Protocol: "CDRP_L5_MEASURE_V1", Mode: "READ_ONLY_MEASURE", Source: source, SourceSHA256: "fixturehash", Insunits: 4,
		Blocks: []L5MeasuredBlock{{Name: "A2 TK", Base: "0,0,0", OutlineMin: "4,8,0", OutlineMax: "598,428,0", Status: "SINGLE_RECTANGLE_CANDIDATE_UNVERIFIED", RectangleCandidates: 1}},
		Inserts: []L5MeasuredInsert{
			{Owner: "MODEL", Handle: "22", Block: "A2 TK", OriginOCS: "500,3,0", ScaleX: 1, ScaleY: 1, ScaleZ: 1, Rotation: 0, Normal: "0,0,1"},
			{Owner: "MODEL", Handle: "11", Block: "A2 TK", OriginOCS: "0,0,0", ScaleX: 1, ScaleY: 1, ScaleZ: 1, Rotation: 0, Normal: "0,0,1"},
		}}
}
func fusionOpts(source string) M06FusionOptions {
	return M06FusionOptions{Sources: []string{source}, ScaleDenominator: 1, OutputPDF: true, PC3: "DWG To PDF.pc3", PlotStyle: "monochrome.ctb"}
}
func TestM06FusionTwoFramesAndOrdering(t *testing.T) {
	a := fusionFixture("C:/test/a.dwg")
	r := m06BuildManifest([]L5MeasureAudit{a}, []string{a.Source}, fusionOpts(a.Source))
	if len(r.Sheets) != 2 || r.Blocked != 2 || r.Executable != 0 || r.M06PrintAllowed {
		t.Fatalf("unsafe report: %+v", r)
	}
	if r.Sheets[0].FrameHandle != "11" || r.Sheets[1].FrameHandle != "22" {
		t.Fatalf("order: %+v", r.Sheets)
	}
	for _, row := range r.Sheets {
		if row.Paper != "A2" || row.Orientation != "LANDSCAPE" || row.WorldBounds == nil {
			t.Fatalf("paper or bounds: %+v", row)
		}
		if row.Status != "BLOCKED" || !strings.Contains(strings.Join(row.Blockers, ";"), "M06_PRINT_DISABLED") {
			t.Fatal("false executable")
		}
		if strings.ContainsAny(row.FilenameStem, "/\\:") {
			t.Fatal("unsafe name")
		}
	}
	if r.Sheets[0].WorldBounds.MinX != 4 || r.Sheets[0].WorldBounds.MinY != 8 {
		t.Fatalf("nonzero local min lost: %+v", r.Sheets[0].WorldBounds)
	}
	b, e := m06Marshal(r)
	if e != nil || !json.Valid(b) {
		t.Fatal("invalid manifest JSON")
	}
}
func TestM06FusionGuardMatrix(t *testing.T) {
	source := "C:/test/a.dwg"
	o := fusionOpts(source)
	tests := []struct {
		name   string
		modify func(*L5MeasureAudit)
		want   string
	}{
		{"mirror", func(a *L5MeasureAudit) { a.Inserts = a.Inserts[:1]; a.Inserts[0].ScaleX = -1 }, "MIRROR_NONUNIFORM_OR_Z_SCALE"},
		{"skew", func(a *L5MeasureAudit) { a.Inserts = a.Inserts[:1]; a.Inserts[0].Normal = "0.2,0,0.98" }, "OCS_NOT_XY"},
		{"missingblock", func(a *L5MeasureAudit) { a.Inserts = a.Inserts[:1]; a.Blocks = nil }, "BLOCK_DEFINITION_MISSING_OR_AMBIGUOUS"},
		{"unknownunits", func(a *L5MeasureAudit) { a.Inserts = a.Inserts[:1]; a.Insunits = 0 }, "DRAWING_UNITS_UNVERIFIED"},
		{"rotated", func(a *L5MeasureAudit) { a.Inserts = a.Inserts[:1]; a.Inserts[0].Rotation = 1.57079632679 }, "ROTATED_WINDOW_NEEDS_HOST_REVIEW"},
		{"nooutline", func(a *L5MeasureAudit) { a.Inserts = a.Inserts[:1]; a.Blocks[0].RectangleCandidates = 2 }, "FRAME_RECTANGLE_UNVERIFIED"},
		{"duplicate", func(a *L5MeasureAudit) { a.Inserts = append(a.Inserts, a.Inserts[0]) }, "DUPLICATE_OR_EMPTY_HANDLE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := fusionFixture(source)
			tt.modify(&a)
			r := m06BuildManifest([]L5MeasureAudit{a}, []string{source}, o)
			found := false
			for _, x := range r.Sheets {
				if strings.Contains(strings.Join(x.Blockers, ";"), tt.want) {
					found = true
				}
			}
			if !found || r.Executable != 0 {
				t.Fatalf("failure guard %s %+v", tt.want, r)
			}
		})
	}
}
func TestM06FusionMissingAndFormats(t *testing.T) {
	source := "C:/test/a.dwg"
	o := fusionOpts(source)
	o.OutputPNG = true
	o.MergePDF = true
	r := m06BuildManifest(nil, []string{source}, o)
	if len(r.Sheets) != 1 || !strings.Contains(strings.Join(r.Sheets[0].Blockers, ";"), "SOURCE_NOT_MEASURED") {
		t.Fatal("missing source not blocked")
	}
	a := fusionFixture(source)
	r = m06BuildManifest([]L5MeasureAudit{a}, []string{source}, o)
	joined := strings.Join(r.Sheets[0].Blockers, ";")
	if !strings.Contains(joined, "MULTIPAGE_NATIVE_BACKEND_UNVERIFIED") || !strings.Contains(joined, "PNG_NEEDS_VALIDATED_PDF") {
		t.Fatal("unsafe output flags: " + joined)
	}
	var buf bytes.Buffer
	if e := m06WriteCSV(&buf, r); e != nil {
		t.Fatal(e)
	}
	rows, e := csv.NewReader(&buf).ReadAll()
	if e != nil || len(rows) != 3 || len(rows[0]) != len(rows[1]) {
		t.Fatalf("bad csv %v %v", e, len(rows))
	}
}
func TestM06FusionHTTPAndFreshness(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "测试 DWG.dwg")
	if e := os.WriteFile(file, []byte("original dwg fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	h, _ := shaFile(file)
	a := fusionFixture(file)
	a.SourceSHA256 = h
	srv := newAppServer("secret", "")
	srv.files[pathKey(file)] = file
	srv.l5Audits[pathKey(file)] = a
	submit := func(format, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/m06-fusion-plan"+format, strings.NewReader(body))
		req.Header.Set("X-CDRP-Key", "secret")
		res := httptest.NewRecorder()
		srv.route().ServeHTTP(res, req)
		return res
	}
	raw, _ := json.Marshal(fusionOpts(file))
	lock := strings.TrimSuffix(file, filepath.Ext(file)) + ".dwl"
	if e := os.WriteFile(lock, []byte("lock"), 0600); e != nil {
		t.Fatal(e)
	}
	res := submit("", string(raw))
	if res.Code != 409 {
		t.Fatalf("locked DWG accepted by M06 manifest: %d %s", res.Code, res.Body.String())
	}
	if e := os.Remove(lock); e != nil {
		t.Fatal(e)
	}
	res = submit("", string(raw))
	if res.Code != 200 {
		t.Fatalf("%d %s", res.Code, res.Body.String())
	}
	var report M06FusionManifest
	if e := json.Unmarshal(res.Body.Bytes(), &report); e != nil || report.Executable != 0 || len(report.Sheets) != 2 {
		t.Fatalf("%v %+v", e, report)
	}
	res = submit("?format=csv", string(raw))
	if res.Code != 200 || !strings.HasPrefix(res.Body.String(), "\xef\xbb\xbf") || !strings.Contains(res.Body.String(), "CandidateNo") {
		t.Fatalf("bad csv %d", res.Code)
	}
	if e := os.WriteFile(file, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	res = submit("", string(raw))
	if res.Code != 409 {
		t.Fatalf("changed DWG wrongly trusted: %d", res.Code)
	}
	res = submit("", `{"sources":["C:/not-imported.dwg"]}`)
	if res.Code != 400 {
		t.Fatalf("arbitrary path accepted: %d", res.Code)
	}
}
func TestM06FusionFilenameCollisionAndCSVFormula(t *testing.T) {
	a := fusionFixture("C:/different/location/a.dwg")
	b := fusionFixture("D:/different/location/a.dwg")
	report := m06BuildManifest([]L5MeasureAudit{a, b}, []string{a.Source, b.Source}, fusionOpts(a.Source))
	if len(report.Sheets) != 4 {
		t.Fatalf("missing frames: %d", len(report.Sheets))
	}
	seen := map[string]bool{}
	for _, r := range report.Sheets {
		if seen[r.FilenameStem] {
			t.Fatalf("filename collision: %s", r.FilenameStem)
		}
		seen[r.FilenameStem] = true
	}
	report.Sheets[0].BlockName = "=cmd|' /C calc'!A0"
	report.Sheets[0].PC3 = "+SUM(1,1)"
	var buf bytes.Buffer
	if err := m06WriteCSV(&buf, report); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(records[1][4], "'=") || !strings.HasPrefix(records[1][17], "'+") {
		t.Fatalf("CSV formula not escaped: %q", records[1])
	}
}
func TestM06FusionSpatialRows(t *testing.T) {
	source := "C:/cad/frames.dwg"
	a := fusionFixture(source)
	a.Inserts = append(a.Inserts, L5MeasuredInsert{Owner: "MODEL", Handle: "33", Block: "A2 TK", OriginOCS: "0,1000,0", ScaleX: 1, ScaleY: 1, ScaleZ: 1, Rotation: 0, Normal: "0,0,1"})
	r := m06BuildManifest([]L5MeasureAudit{a}, []string{source}, fusionOpts(source))
	if len(r.Sheets) != 3 || r.Sheets[0].FrameHandle != "33" || r.Sheets[1].FrameHandle != "11" || r.Sheets[2].FrameHandle != "22" {
		t.Fatalf("bad top-left row grouping %+v", r.Sheets)
	}
}

func TestM06FusionRecognizesA2PlusHalfFrame(t *testing.T) {
	source := "C:/cad/A2plusHalf.dwg"
	a := fusionFixture(source)
	a.Blocks[0].OutlineMin = "0,0,0"
	a.Blocks[0].OutlineMax = "891,420,0"
	a.Inserts = a.Inserts[:1]
	report := m06BuildManifest([]L5MeasureAudit{a}, []string{source}, fusionOpts(source))
	if len(report.Sheets) != 1 || report.Sheets[0].Paper != "A2+0.5" || report.Sheets[0].Orientation != "LANDSCAPE" {
		t.Fatalf("891x420 frame was not recognized as A2+0.5: %+v", report.Sheets)
	}
	if report.M06PrintAllowed || report.Executable != 0 || report.Sheets[0].Status != "BLOCKED" {
		t.Fatal("paper recognition must not enable printing")
	}
}

func TestM06FusionRotatedWindowUsesWorldPaperOrientationButStaysBlocked(t *testing.T) {
	source := "C:/cad/rotated-A2.dwg"
	a := fusionFixture(source)
	a.Blocks[0].OutlineMin = "0,0,0"
	a.Blocks[0].OutlineMax = "594,420,0"
	a.Inserts = a.Inserts[:1]
	a.Inserts[0].Rotation = math.Pi / 2
	report := m06BuildManifest([]L5MeasureAudit{a}, []string{source}, fusionOpts(source))
	if len(report.Sheets) != 1 || report.Sheets[0].Paper != "A2" || report.Sheets[0].Orientation != "PORTRAIT" {
		t.Fatalf("rotated frame paper orientation must follow transformed world bounds: %+v", report.Sheets)
	}
	if !strings.Contains(strings.Join(report.Sheets[0].Blockers, ";"), "ROTATED_WINDOW_NEEDS_HOST_REVIEW") || report.M06PrintAllowed || report.Executable != 0 {
		t.Fatal("rotated plot window must remain blocked pending AutoCAD host review")
	}
}

func TestM06CSVFormulaNeutralizationIgnoresLeadingWhitespace(t *testing.T) {
	for _, value := range []string{"=1+1", " +SUM(1,1)", "\t=cmd|' /C calc'!A0", "\n@SUM(A1:A2)", "\u00a0-1+1"} {
		got := m06CSVSafe(value)
		if !strings.HasPrefix(got, "'") {
			t.Fatalf("formula marker after whitespace was not neutralized: %q -> %q", value, got)
		}
	}
	for _, value := range []string{"plain text", "  ordinary title", "A2+0.5"} {
		if got := m06CSVSafe(value); got != value {
			t.Fatalf("ordinary text changed: %q -> %q", value, got)
		}
	}
}

func TestM06ManifestSerializesAgainstActiveCADMutation(t *testing.T) {
	app := newAppServer("secret", "")
	app.busy = true
	body := `{"sources":["C:/not-imported.dwg"]}`
	req := httptest.NewRequest("POST", "/api/m06-fusion-plan", strings.NewReader(body))
	req.Header.Set("X-CDRP-Key", "secret")
	res := httptest.NewRecorder()
	app.route().ServeHTTP(res, req)
	if res.Code != 409 {
		t.Fatalf("M06 manifest must not overlap active CAD mutation: %d %s", res.Code, res.Body.String())
	}
	if !app.busy {
		t.Fatal("M06 manifest incorrectly cleared another job's busy flag")
	}
}
