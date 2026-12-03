package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func makeM06A2PlusHalfPDF(t *testing.T, path string) {
	t.Helper()
	cmd, ok := m06PythonCommand(
		"import fitz,sys; d=fitz.open(); p=d.new_page(width=891*72/25.4,height=420*72/25.4); p.insert_text((36,36),'A2+0.5'); d.save(sys.argv[1]); d.close()",
		path,
	)
	if !ok {
		t.Skip("Python runtime unavailable")
	}
	if err := cmd.Run(); err != nil {
		t.Skip("PyMuPDF unavailable")
	}
}

func m06CrossFixture(t *testing.T) (M06FusionManifest, string, string) {
	t.Helper()
	root := t.TempDir()
	dwg := filepath.Join(root, "A2plus05.dwg")
	if err := os.WriteFile(dwg, []byte("DWG fixture bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	hash, err := shaFile(dwg)
	if err != nil {
		t.Fatal(err)
	}
	audit := L5MeasureAudit{
		Protocol: "CDRP_L5_MEASURE_V1", Mode: "READ_ONLY_MEASURE",
		Source: dwg, SourceSHA256: hash, Insunits: 4,
		Blocks: []L5MeasuredBlock{{
			Name: "A2+0.5 FRAME", Base: "0,0,0", OutlineMin: "0,0,0", OutlineMax: "891,420,0",
			Status: "SINGLE_RECTANGLE_CANDIDATE_UNVERIFIED", RectangleCandidates: 1,
		}},
		Inserts: []L5MeasuredInsert{{
			Owner: "MODEL", Handle: "A05", Block: "A2+0.5 FRAME", OriginOCS: "0,0,0",
			ScaleX: 1, ScaleY: 1, ScaleZ: 1, Rotation: 0, Normal: "0,0,1",
		}},
	}
	opts := M06FusionOptions{Sources: []string{dwg}, ScaleDenominator: 1, OutputPDF: true, PC3: "DWG To PDF.pc3", PlotStyle: "monochrome.ctb"}
	manifest := m06BuildManifest([]L5MeasureAudit{audit}, []string{dwg}, opts)
	if len(manifest.Sheets) != 1 || manifest.Sheets[0].Paper != "A2+0.5" {
		t.Fatalf("fixture did not create A2+0.5 manifest row: %+v", manifest.Sheets)
	}
	return manifest, root, dwg
}

func TestM06CrossAuditChecksA2PlusHalfButNeverApprovesOrPrints(t *testing.T) {
	manifest, root, _ := m06CrossFixture(t)
	pdfDir := filepath.Join(root, "pdf")
	if err := os.Mkdir(pdfDir, 0700); err != nil {
		t.Fatal(err)
	}
	pdfPath := filepath.Join(pdfDir, manifest.Sheets[0].FilenameStem+".pdf")
	makeM06A2PlusHalfPDF(t, pdfPath)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	report, err := m06CrossAudit(ctx, manifest, pdfDir)
	if err != nil {
		t.Fatal(err)
	}
	if report.StructuralPass != 1 || report.MissingOrInvalid != 0 || report.Approved != 0 || report.PrintCalls != 0 {
		t.Fatalf("unexpected cross-audit counts: %+v", report)
	}
	row := report.Queue[0]
	if !row.StructureChecked || !row.SourceHashMatches || !row.PaperMatches || row.PDFPages != 1 ||
		row.HumanVisualApproved || row.CadWindowVerified || row.XrefFoundAtVerified ||
		row.Status != "STRUCTURE_CHECKED_CAD_UNVERIFIED" {
		t.Fatalf("PDF structural evidence was overstated: %+v", row)
	}
	if !strings.Contains(strings.Join(row.Blockers, ";"), "CAD_PDF_PROVENANCE_UNVERIFIED") {
		t.Fatal("candidate PDF filename was incorrectly treated as DWG provenance")
	}
	if got := m06PrintTrialGate(report); got != "CAD_PLOT_WINDOW_AND_VISUAL_REVIEW_REQUIRED" {
		t.Fatalf("cross-audit must not authorize plot: %s", got)
	}
	queue := m06QueuedDryRun(ctx, report)
	if len(queue) != 1 || queue[0] != "BLOCKED_AWAITING_CAD_AND_VISUAL_APPROVAL" {
		t.Fatalf("unsafe dry-run queue: %v", queue)
	}
}

func TestM06CrossAuditMissingPDFAndForgedManifestBlocked(t *testing.T) {
	manifest, root, _ := m06CrossFixture(t)
	pdfDir := filepath.Join(root, "pdf")
	if err := os.Mkdir(pdfDir, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	report, err := m06CrossAudit(ctx, manifest, pdfDir)
	if err != nil {
		t.Fatal(err)
	}
	if report.MissingOrInvalid != 1 || report.StructuralPass != 0 || report.Approved != 0 || report.PrintCalls != 0 {
		t.Fatalf("missing PDF not blocked: %+v", report)
	}
	manifest.M06PrintAllowed = true
	if _, err := m06CrossAudit(ctx, manifest, pdfDir); err == nil {
		t.Fatal("forged executable manifest accepted")
	}
}

func TestM06CrossAuditRejectsChangedDWGAndPDFSymlink(t *testing.T) {
	manifest, root, dwg := m06CrossFixture(t)
	pdfDir := filepath.Join(root, "pdf")
	if err := os.Mkdir(pdfDir, 0700); err != nil {
		t.Fatal(err)
	}
	pdfPath := filepath.Join(pdfDir, manifest.Sheets[0].FilenameStem+".pdf")
	makeM06A2PlusHalfPDF(t, pdfPath)
	linkDir := filepath.Join(root, "symlink")
	if err := os.Mkdir(linkDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(pdfPath, filepath.Join(linkDir, manifest.Sheets[0].FilenameStem+".pdf")); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		report, err := m06CrossAudit(ctx, manifest, linkDir)
		cancel()
		if err != nil || report.MissingOrInvalid != 1 || report.StructuralPass != 0 {
			t.Fatalf("PDF symlink was trusted: %v %+v", err, report)
		}
	}
	if err := os.WriteFile(dwg, []byte("DWG changed after measurement"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := m06CrossAudit(ctx, manifest, pdfDir); err == nil {
		t.Fatal("changed source DWG accepted by cross-audit")
	}
}

func TestM06CrossAuditHTTPRejectsConcurrentCADMutation(t *testing.T) {
	app := newAppServer("secret", "")
	app.busy = true
	body := strings.NewReader(`{"sources":["C:/not-imported.dwg"],"pc3":"DWG To PDF.pc3","plot_style":"monochrome.ctb","output_dir":"C:/pdf"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/m06-cross-audit", body)
	req.Header.Set("X-CDRP-Key", "secret")
	res := httptest.NewRecorder()
	app.route().ServeHTTP(res, req)
	if res.Code != http.StatusConflict {
		t.Fatalf("cross-audit overlapped CAD mutation: %d %s", res.Code, res.Body.String())
	}
	if !app.busy {
		t.Fatal("cross-audit cleared another task's busy flag")
	}
}

func TestM06CrossAuditHTTPRejectsLockedSourceDWG(t *testing.T) {
	root := t.TempDir()
	dwg := filepath.Join(root, "source.dwg")
	if err := os.WriteFile(dwg, []byte("dwg bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	hash, err := shaFile(dwg)
	if err != nil {
		t.Fatal(err)
	}
	audit := L5MeasureAudit{
		Protocol: "CDRP_L5_MEASURE_V1", Mode: "READ_ONLY_MEASURE", Source: dwg, SourceSHA256: hash, Insunits: 4,
		Blocks:  []L5MeasuredBlock{{Name: "A2", Base: "0,0,0", OutlineMin: "0,0,0", OutlineMax: "594,420,0", Status: "SINGLE_RECTANGLE_CANDIDATE_UNVERIFIED", RectangleCandidates: 1}},
		Inserts: []L5MeasuredInsert{{Owner: "MODEL", Handle: "A1", Block: "A2", OriginOCS: "0,0,0", ScaleX: 1, ScaleY: 1, ScaleZ: 1, Rotation: 0, Normal: "0,0,1"}},
	}
	app := newAppServer("secret", "")
	app.files[pathKey(dwg)] = dwg
	app.l5Audits[pathKey(dwg)] = audit
	body, err := json.Marshal(M06CrossRequest{M06FusionOptions: M06FusionOptions{Sources: []string{dwg}, ScaleDenominator: 1, OutputPDF: true, PC3: "DWG To PDF.pc3", PlotStyle: "monochrome.ctb"}, OutputDir: root})
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(root, "source.dwl")
	if err := os.WriteFile(lock, []byte("lock"), 0600); err != nil {
		t.Fatal(err)
	}
	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/m06-cross-audit", strings.NewReader(string(body)))
		req.Header.Set("X-CDRP-Key", "secret")
		res := httptest.NewRecorder()
		app.route().ServeHTTP(res, req)
		return res
	}
	if got := request(); got.Code != http.StatusConflict {
		t.Fatalf("locked DWG accepted by PDF cross-audit: %d %s", got.Code, got.Body.String())
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if got := request(); got.Code != http.StatusOK {
		t.Fatalf("unlocked DWG rejected by PDF cross-audit: %d %s", got.Code, got.Body.String())
	}
}
