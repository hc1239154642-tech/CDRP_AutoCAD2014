package main

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func m04TestFixture(t *testing.T) (L5MeasureAudit, L5MeasureAudit, M04AlignRequest) {
	t.Helper()
	a, err := parseL5Measure("A.dwg", l5ContractFixture, "sha_a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := parseL5Measure("B.dwg", strings.ReplaceAll(l5ContractFixture, "A2 TK", "B FRAME"), "sha_b")
	if err != nil {
		t.Fatal(err)
	}
	anchors := []M04AnchorPair{
		{Semantic: "frame-left-bottom", SourceLocal: []float64{0, 0, 0}, TargetLocal: []float64{0, 0, 0}},
		{Semantic: "frame-right-top", SourceLocal: []float64{594, 420, 0}, TargetLocal: []float64{594, 420, 0}},
		{Semantic: "frame-right-bottom", SourceLocal: []float64{594, 0, 0}, TargetLocal: []float64{594, 0, 0}},
	}
	return a, b, M04AlignRequest{Source: "A.dwg", Target: "B.dwg", SourceHandle: "3E4", TargetBlock: "B FRAME", ToleranceMM: 0.1, Anchors: anchors}
}

func TestM04PreviewExactTransformAndBaseOffset(t *testing.T) {
	a, b, req := m04TestFixture(t)
	got, err := m04Calculate(a, b, req)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "CANDIDATE_NOT_EXECUTABLE" || got.M04WriteAllowed || got.M06PrintAllowed {
		t.Fatal("M04 preview must remain non-executable")
	}
	if math.Abs(got.ProposedOrigin[0]-10) > 1e-8 || math.Abs(got.ProposedOrigin[1]-20) > 1e-8 || got.AnchorMaxResidualMM > 1e-8 || got.FrameMaxResidualMM > 1e-8 {
		t.Fatalf("wrong transform: %+v", got)
	}
	b.Blocks[0].Base = "50,30,0"
	got, err = m04Calculate(a, b, req)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.ProposedOrigin[0]-60) > 1e-8 || math.Abs(got.ProposedOrigin[1]-50) > 1e-8 || got.FrameMaxResidualMM > 1e-8 {
		t.Fatalf("target base offset ignored: %+v", got)
	}
}

func TestM04PreviewRotationAndContourOffset(t *testing.T) {
	a, b, req := m04TestFixture(t)
	a.Inserts[0].Rotation = math.Pi / 2
	got, err := m04Calculate(a, b, req)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.ProposedRotationRadians-math.Pi/2) > 1e-8 || math.Abs(got.ProposedOrigin[0]-10) > 1e-8 || math.Abs(got.ProposedOrigin[1]-20) > 1e-8 || got.FrameMaxResidualMM > 1e-8 {
		t.Fatalf("rotated transform wrong: %+v", got)
	}
	a, b, req = m04TestFixture(t)
	b.Blocks[0].OutlineMin = "100,200,0"
	b.Blocks[0].OutlineMax = "694,620,0"
	req.Anchors[0].TargetLocal = []float64{100, 200, 0}
	req.Anchors[1].TargetLocal = []float64{694, 620, 0}
	req.Anchors[2].TargetLocal = []float64{694, 200, 0}
	got, err = m04Calculate(a, b, req)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.ProposedOrigin[0]+90) > 1e-8 || math.Abs(got.ProposedOrigin[1]+180) > 1e-8 || got.FrameMaxResidualMM > 1e-8 {
		t.Fatalf("offset outline ignored: %+v", got)
	}
}

func TestM04PreviewRejectsUnsafeEvidence(t *testing.T) {
	type mutate func(*L5MeasureAudit, *L5MeasureAudit, *M04AlignRequest)
	cases := map[string]mutate{
		"one anchor":             func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.Anchors = r.Anchors[:1] },
		"duplicate semantic":     func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.Anchors[1].Semantic = r.Anchors[0].Semantic },
		"collapsed anchors":      func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.Anchors[1].TargetLocal = []float64{0, 0, 0} },
		"nonxy anchor":           func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.Anchors[0].TargetLocal = []float64{0, 0, 1} },
		"outside frame":          func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.Anchors[1].TargetLocal = []float64{2000, 420, 0} },
		"missing target block":   func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.TargetBlock = "MISSING" },
		"missing source outline": func(a, b *L5MeasureAudit, r *M04AlignRequest) { a.Blocks = nil },
		"ambiguous outline":      func(a, b *L5MeasureAudit, r *M04AlignRequest) { b.Blocks[0].RectangleCandidates = 2 },
		"nonuniform scale":       func(a, b *L5MeasureAudit, r *M04AlignRequest) { a.Inserts[0].ScaleY = 1.2 },
		"mirrored insert":        func(a, b *L5MeasureAudit, r *M04AlignRequest) { a.Inserts[0].ScaleX = -1 },
		"tilted OCS":             func(a, b *L5MeasureAudit, r *M04AlignRequest) { a.Inserts[0].Normal = "0.5,0,0.8660254" },
		"unknown units":          func(a, b *L5MeasureAudit, r *M04AlignRequest) { b.Insunits = 0 },
		"different units":        func(a, b *L5MeasureAudit, r *M04AlignRequest) { b.Insunits = 6 },
		"unknown handle":         func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.SourceHandle = "NO_HANDLE" },
		"invalid tolerance":      func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.ToleranceMM = 100 },
		"nan tolerance":          func(a, b *L5MeasureAudit, r *M04AlignRequest) { r.ToleranceMM = math.NaN() },
		"bad protocol":           func(a, b *L5MeasureAudit, r *M04AlignRequest) { a.Protocol = "FAKE" },
		"illegal permission":     func(a, b *L5MeasureAudit, r *M04AlignRequest) { b.M04WriteAllowed = true },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			a, b, req := m04TestFixture(t)
			change(&a, &b, &req)
			if _, err := m04Calculate(a, b, req); err == nil {
				t.Fatal("unsafe evidence accepted")
			}
		})
	}
}

func TestM04PreviewUsesThirdAnchorAndFrameResidualAsBlockers(t *testing.T) {
	a, b, req := m04TestFixture(t)
	req.Anchors[2].TargetLocal = []float64{593, 0, 0}
	got, err := m04Calculate(a, b, req)
	if err != nil {
		t.Fatal(err)
	}
	if got.AnchorMaxResidualMM < 0.9 || !strings.Contains(strings.Join(got.Blockers, " "), "ANCHOR_RESIDUAL_EXCEEDS_TOLERANCE") {
		t.Fatalf("third anchor mismatch missed: %+v", got)
	}
	a, b, req = m04TestFixture(t)
	b.Blocks[0].OutlineMax = "595,420,0"
	got, err = m04Calculate(a, b, req)
	if err != nil {
		t.Fatal(err)
	}
	if got.FrameMaxResidualMM <= 0.1 || !strings.Contains(strings.Join(got.Blockers, " "), "FRAME_CONTOUR_RESIDUAL_EXCEEDS_TOLERANCE") {
		t.Fatalf("frame contour mismatch missed: %+v", got)
	}
}

func TestM04APIRequiresSessionMeasurementsAndFreshHashes(t *testing.T) {
	root := t.TempDir()
	fileA, fileB := filepath.Join(root, "A.dwg"), filepath.Join(root, "B.dwg")
	if err := os.WriteFile(fileA, []byte("SOURCE A"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("TARGET B"), 0600); err != nil {
		t.Fatal(err)
	}
	ha, _ := shaFile(fileA)
	hb, _ := shaFile(fileB)
	a, b, req := m04TestFixture(t)
	a.Source = fileA
	a.SourceSHA256 = ha
	b.Source = fileB
	b.SourceSHA256 = hb
	req.Source = fileA
	req.Target = fileB
	app := newAppServer("secret", "core.lsp")
	app.files[pathKey(fileA)] = fileA
	app.files[pathKey(fileB)] = fileB
	send := func() *httptest.ResponseRecorder {
		body, _ := json.Marshal(req)
		request := httptest.NewRequest(http.MethodPost, "/api/m04-align-preview", bytes.NewReader(body))
		request.Header.Set("X-CDRP-Key", "secret")
		response := httptest.NewRecorder()
		app.route().ServeHTTP(response, request)
		return response
	}
	if got := send(); got.Code != 409 {
		t.Fatalf("unmeasured access should fail: %d %s", got.Code, got.Body.String())
	}
	app.l5Audits[pathKey(fileA)] = a
	app.l5Audits[pathKey(fileB)] = b
	if got := send(); got.Code != 200 {
		t.Fatalf("valid preview rejected: %d %s", got.Code, got.Body.String())
	}
	lock := filepath.Join(root, "A.dwl")
	if err := os.WriteFile(lock, []byte("lock"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := send(); got.Code != 409 {
		t.Fatalf("locked DWG accepted by M04 preview: %d %s", got.Code, got.Body.String())
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if got := sendSameFile(app, req); got.Code != 400 {
		t.Fatalf("same-file request accepted: %d %s", got.Code, got.Body.String())
	}
	if err := os.WriteFile(fileB, []byte("EDITED AFTER MEASURE"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := send(); got.Code != 409 {
		t.Fatalf("stale target accepted: %d %s", got.Code, got.Body.String())
	}
	delete(app.files, pathKey(fileA))
	if got := send(); got.Code != 409 {
		t.Fatalf("removed source accepted: %d %s", got.Code, got.Body.String())
	}
}

func sendSameFile(app *AppServer, req M04AlignRequest) *httptest.ResponseRecorder {
	req.Target = req.Source
	body, _ := json.Marshal(req)
	request := httptest.NewRequest(http.MethodPost, "/api/m04-align-preview", bytes.NewReader(body))
	request.Header.Set("X-CDRP-Key", "secret")
	response := httptest.NewRecorder()
	app.route().ServeHTTP(response, request)
	return response
}

func TestM04MeasuredSelectorHidesStaleAudit(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "source.dwg")
	if err := os.WriteFile(file, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	hash, err := shaFile(file)
	if err != nil {
		t.Fatal(err)
	}
	a, _, _ := m04TestFixture(t)
	a.Source = file
	a.SourceSHA256 = hash
	app := newAppServer("secret", "")
	app.files[pathKey(file)] = file
	app.l5Audits[pathKey(file)] = a
	request := httptest.NewRequest(http.MethodGet, "/api/m04-measured", nil)
	request.Header.Set("X-CDRP-Key", "secret")
	response := httptest.NewRecorder()
	app.route().ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("fresh audit request failed: %d %s", response.Code, response.Body.String())
	}
	var selector struct {
		Items []M04MeasuredFile `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &selector); err != nil || len(selector.Items) != 1 {
		t.Fatalf("typed measurement evidence missing: %v %+v", err, selector)
	}
	if selector.Items[0].Source != file {
		t.Fatalf("fresh audit source path mismatch: got %q want %q", selector.Items[0].Source, file)
	}
	if len(selector.Items[0].Inserts) != 1 || selector.Items[0].Inserts[0].Handle != "3E4" ||
		len(selector.Items[0].Blocks) != 1 || selector.Items[0].Blocks[0].Name != "A2 TK" {
		t.Fatalf("M04 selectors did not receive measured INSERT/block metadata: %+v", selector.Items[0])
	}
	if err := os.WriteFile(file, []byte("after"), 0600); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	app.route().ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("stale audit request failed: %d %s", response.Code, response.Body.String())
	}
	selector.Items = nil
	if err := json.Unmarshal(response.Body.Bytes(), &selector); err != nil || len(selector.Items) != 0 {
		t.Fatalf("stale audit still visible: %v %+v", err, selector.Items)
	}

	replacementHash, err := shaFile(file)
	if err != nil {
		t.Fatal(err)
	}
	a.SourceSHA256 = replacementHash
	a.Inserts[0].Handle = "3E5"
	app.l5Audits[pathKey(file)] = a
	response = httptest.NewRecorder()
	app.route().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("replacement audit request failed: %d %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &selector); err != nil || len(selector.Items) != 1 {
		t.Fatalf("replacement audit missing: %v %+v", err, selector.Items)
	}
	item := selector.Items[0]
	if item.Source != file || item.SourceSHA256 != replacementHash || len(item.Inserts) != 1 || item.Inserts[0].Handle != "3E5" {
		t.Fatalf("selector did not switch to the refreshed evidence: %+v", item)
	}
}

func TestM04PreviewSerializesAgainstActiveCADMutation(t *testing.T) {
	app := newAppServer("secret", "")
	app.busy = true
	req := httptest.NewRequest(http.MethodPost, "/api/m04-align-preview", strings.NewReader("{}"))
	req.Header.Set("X-CDRP-Key", "secret")
	res := httptest.NewRecorder()
	app.route().ServeHTTP(res, req)
	if res.Code != http.StatusConflict {
		t.Fatalf("M04 preview must not overlap active CAD mutation: %d %s", res.Code, res.Body.String())
	}
	if !app.busy {
		t.Fatal("M04 preview incorrectly cleared another job's busy flag")
	}
}
