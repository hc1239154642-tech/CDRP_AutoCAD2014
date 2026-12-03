package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func m06PythonCommand(code string, args ...string) (*exec.Cmd, bool) {
	candidates := []struct {
		name   string
		prefix []string
	}{{"python3", nil}, {"python", nil}, {"py", []string{"-3"}}}
	if runtime.GOOS == "windows" {
		candidates = []struct {
			name   string
			prefix []string
		}{{"python", nil}, {"py", []string{"-3"}}, {"python3", nil}}
	}
	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate.name)
		if err != nil {
			continue
		}
		commandArgs := append(append([]string{}, candidate.prefix...), "-c", code)
		commandArgs = append(commandArgs, args...)
		return exec.Command(path, commandArgs...), true
	}
	return nil, false
}

func TestM06PDFNamesAndNoOverwrite(t *testing.T) {
	for _, name := range []string{"../x.pdf", "C:\\users\\x.pdf", "a/b.pdf", "../../file.pdf", "", "x.exe", "foo.pdf..pdf", "=cmd.pdf", "CON.pdf", "LPT1.pdf", "bad?.pdf"} {
		if m06ValidPDFName(name) {
			t.Fatalf("accepted unsafe PDF name: %q", name)
		}
	}
	req := M06PDFRequest{Action: "merge", Folder: t.TempDir(), Inputs: []string{"a.pdf"}, Output: "out.pdf"}
	if err := m06ValidatePDFRequest(req); err != nil {
		t.Fatal(err)
	}
	req.Action, req.Output, req.DPI, req.Tile = "batch-png", "", 300, 1024
	if err := m06ValidatePDFRequest(req); err != nil {
		t.Fatal(err)
	}
	req.Action, req.Output = "verify", "/escape.pdf"
	if err := m06ValidatePDFRequest(req); err == nil {
		t.Fatal("verify accepted output path")
	}
	req.Output, req.Inputs = "", []string{"../escape.pdf"}
	if err := m06ValidatePDFRequest(req); err == nil {
		t.Fatal("accepted directory traversal")
	}
	req.Inputs, req.ExpectedPaper = []string{"a.pdf"}, "A2+0.5"
	if err := m06ValidatePDFRequest(req); err != nil {
		t.Fatalf("A2+0.5 paper rejected: %v", err)
	}
}

func TestM06PDFFolderAndOutputCollision(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.pdf"), []byte("%PDF-1.4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	req := M06PDFRequest{Action: "verify", Folder: dir, Inputs: []string{"a.pdf"}}
	if _, inputs, _, err := m06PDFFolderAndFiles(req); err != nil || len(inputs) != 1 {
		t.Fatalf("valid path refused: %v", err)
	}
	req.Action, req.Output, req.DPI, req.Tile = "png", "out.png", 300, 512
	if err := os.WriteFile(filepath.Join(dir, "out.png"), []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := m06PDFFolderAndFiles(req); err == nil {
		t.Fatal("existing output accepted")
	}
	req.Output = "new.png"
	if _, _, _, err := m06PDFFolderAndFiles(req); err != nil {
		t.Fatal(err)
	}
	req.Action, req.Output = "merge", "a.pdf"
	if _, _, _, err := m06PDFFolderAndFiles(req); err == nil {
		t.Fatal("input/output same accepted")
	}
}

func TestM06PortableWorkerPlaceholderFailsClosed(t *testing.T) {
	if m06HasBundledWorker() {
		return // A future release may replace the placeholder with a real PE worker.
	}
	t.Setenv("CDRP_PDF_BUNDLED_ONLY", "1")
	if got := m06BundledWorkerStatus(); got != "BUNDLE_MISSING_BLOCKED" {
		t.Fatalf("placeholder worker was not reported blocked: %s", got)
	}
	if _, err := m06PDFCommand(context.Background(), "pipeline.py", []string{"verify"}); err == nil {
		t.Fatal("portable-only mode silently fell back to external Python")
	}
}

func TestM06PDFPipelineRealSubprocess(t *testing.T) {
	probe, ok := m06PythonCommand("import fitz; from PIL import Image")
	if !ok {
		t.Skip("Python runtime unavailable")
	}
	if err := probe.Run(); err != nil {
		t.Skip("PyMuPDF/Pillow unavailable")
	}
	dir := t.TempDir()
	fixturePath := filepath.Join(dir, "fixture.pdf")
	createFixture, ok := m06PythonCommand(
		"import fitz,sys; d=fitz.open(); p=d.new_page(width=210*72/25.4,height=297*72/25.4); p.insert_text((36,36),'A4 fixture'); d.save(sys.argv[1]); d.close()",
		fixturePath,
	)
	if !ok {
		t.Skip("Python runtime unavailable")
	}
	if err := createFixture.Run(); err != nil {
		t.Skip("PyMuPDF unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	verify, err := m06RunPDFTool(ctx, M06PDFRequest{Action: "verify", Folder: dir, Inputs: []string{"fixture.pdf"}, ExpectedPaper: "A4", ExpectedPages: 1})
	if err != nil || verify["status"] != "STRUCTURE_CHECKED_VISUAL_UNVERIFIED" {
		t.Fatalf("PDF verify failed: %v %+v", err, verify)
	}
	png, err := m06RunPDFTool(ctx, M06PDFRequest{Action: "png", Folder: dir, Inputs: []string{"fixture.pdf"}, Output: "one.png", DPI: 100, Tile: 256})
	if err != nil || !strings.Contains(png["status"].(string), "PNG_GENERATED") {
		t.Fatalf("PDF to PNG failed: %v %+v", err, png)
	}
	if _, err := os.Stat(filepath.Join(dir, "one.png")); err != nil {
		t.Fatal(err)
	}
	batch, err := m06RunPDFTool(ctx, M06PDFRequest{Action: "batch-png", Folder: dir, Inputs: []string{"fixture.pdf"}, DPI: 100, Tile: 256})
	if err != nil || batch["total"] != float64(1) {
		t.Fatalf("batch PNG failed: %v %+v", err, batch)
	}
	merged, err := m06RunPDFTool(ctx, M06PDFRequest{Action: "merge", Folder: dir, Inputs: []string{"fixture.pdf"}, Output: "merged.pdf"})
	if err != nil || merged["pages"] != float64(1) {
		t.Fatalf("PDF merge failed: %v %+v", err, merged)
	}
}

func TestM06PDFPipelineRecognizesA2PlusHalfMediaBox(t *testing.T) {
	probe, ok := m06PythonCommand("import fitz; import sys; d=fitz.open(); p=d.new_page(width=891*72/25.4,height=420*72/25.4); p.insert_text((36,36),'A2+0.5 test'); d.save(sys.argv[1]); d.close()", filepath.Join(t.TempDir(), "probe.pdf"))
	if !ok {
		t.Skip("Python runtime unavailable")
	}
	if err := probe.Run(); err != nil {
		t.Skip("PyMuPDF unavailable")
	}
	dir := filepath.Dir(probe.Args[len(probe.Args)-1])
	pdf := filepath.Join(dir, "probe.pdf")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := m06RunPDFTool(ctx, M06PDFRequest{Action: "verify", Folder: dir, Inputs: []string{"probe.pdf"}, ExpectedPaper: "A2+0.5", ExpectedPages: 1})
	if err != nil {
		t.Fatalf("A2+0.5 MediaBox rejected: %v", err)
	}
	pages, ok := result["page_info"].([]any)
	if !ok || len(pages) != 1 {
		t.Fatalf("missing A2+0.5 page info: %+v", result)
	}
	page, ok := pages[0].(map[string]any)
	if !ok || page["paper_size_match"] != true || page["effective_orientation"] != "LANDSCAPE" {
		t.Fatalf("A2+0.5 page was not classified landscape: %+v", page)
	}
	if _, err := os.Stat(pdf); err != nil {
		t.Fatal(err)
	}
}

func TestM06PDFProcessAPIRejectsMethodAndMalformedRequest(t *testing.T) {
	app := newAppServer("secret", "")
	get := httptest.NewRequest("GET", "/api/m06-pdf-process", nil)
	get.Header.Set("X-CDRP-Key", "secret")
	res := httptest.NewRecorder()
	app.route().ServeHTTP(res, get)
	if res.Code != 405 {
		t.Fatalf("GET process accepted: %d", res.Code)
	}
	body := strings.NewReader(`{"action":"verify","folder":"x","inputs":["../bad.pdf"]}`)
	post := httptest.NewRequest("POST", "/api/m06-pdf-process", body)
	post.Header.Set("X-CDRP-Key", "secret")
	res = httptest.NewRecorder()
	app.route().ServeHTTP(res, post)
	if res.Code != 400 {
		t.Fatalf("malformed PDF input not rejected: %d %s", res.Code, res.Body.String())
	}
	var obj map[string]any
	if json.Unmarshal(res.Body.Bytes(), &obj) != nil {
		t.Fatal("invalid JSON error response")
	}
}

func TestM06PDFProcessReservesSharedBusyGate(t *testing.T) {
	app := newAppServer("secret", "")
	app.mu.Lock()
	app.busy = true
	app.mu.Unlock()

	folder := filepath.Join(t.TempDir(), "missing")
	payload, err := json.Marshal(M06PDFRequest{Action: "verify", Folder: folder, Inputs: []string{"existing.pdf"}})
	if err != nil {
		t.Fatal(err)
	}
	body := strings.NewReader(string(payload))
	req := httptest.NewRequest("POST", "/api/m06-pdf-process", body)
	req.Header.Set("X-CDRP-Key", "secret")
	res := httptest.NewRecorder()
	app.route().ServeHTTP(res, req)

	if res.Code != 409 {
		t.Fatalf("PDF post-process overlapped an active task: %d %s", res.Code, res.Body.String())
	}
	app.mu.Lock()
	busy := app.busy
	app.mu.Unlock()
	if !busy {
		t.Fatal("PDF post-process cleared another task's busy flag")
	}
}

func TestM06PDFProcessReleasesBusyGateAfterRejectedPath(t *testing.T) {
	app := newAppServer("secret", "")
	folder := filepath.Join(t.TempDir(), "missing")
	payload, err := json.Marshal(M06PDFRequest{Action: "verify", Folder: folder, Inputs: []string{"existing.pdf"}})
	if err != nil {
		t.Fatal(err)
	}
	body := strings.NewReader(string(payload))
	req := httptest.NewRequest("POST", "/api/m06-pdf-process", body)
	req.Header.Set("X-CDRP-Key", "secret")
	res := httptest.NewRecorder()
	app.route().ServeHTTP(res, req)

	if res.Code != 422 {
		t.Fatalf("missing PDF folder was not rejected: %d %s", res.Code, res.Body.String())
	}
	app.mu.Lock()
	busy := app.busy
	app.mu.Unlock()
	if busy {
		t.Fatal("PDF post-process leaked shared busy gate after failure")
	}
}

func TestM06PDFBatchPNGUsesResolvedFolderForRelativePath(t *testing.T) {
	probe, ok := m06PythonCommand("import fitz; from PIL import Image")
	if !ok {
		t.Skip("Python runtime unavailable")
	}
	if err := probe.Run(); err != nil {
		t.Skip("PyMuPDF/Pillow unavailable")
	}

	// Keep the request folder relative. m06RunPDFTool changes the child
	// process working directory to a temporary folder, so the Python worker
	// must receive the canonical absolute folder resolved by Go.
	dir, err := os.MkdirTemp(".", ".m06-relative-batch-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	fixturePath := filepath.Join(dir, "fixture.pdf")
	createFixture, ok := m06PythonCommand(
		"import fitz,sys; d=fitz.open(); p=d.new_page(width=210*72/25.4,height=297*72/25.4); p.insert_text((36,36),'relative folder fixture'); d.save(sys.argv[1]); d.close()",
		fixturePath,
	)
	if !ok {
		t.Skip("Python runtime unavailable")
	}
	if err := createFixture.Run(); err != nil {
		t.Skip("PyMuPDF unavailable")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	result, err := m06RunPDFTool(ctx, M06PDFRequest{
		Action: "batch-png", Folder: dir, Inputs: []string{"fixture.pdf"}, DPI: 100, Tile: 256,
	})
	if err != nil {
		t.Fatalf("batch PNG failed for a relative folder: %v", err)
	}
	if result["status"] != "BATCH_PNG_FROM_EXISTING_PDF_VISUAL_UNVERIFIED" {
		t.Fatalf("unexpected batch PNG status: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(dir, "fixture_page_001.png")); err != nil {
		t.Fatalf("relative-folder PNG output missing: %v", err)
	}
}
func TestM06SharedTaskGateAllowsOnlyOneConcurrentOwner(t *testing.T) {
	app := newAppServer("secret", "")
	const contenders = 32
	start := make(chan struct{})
	wins := make(chan bool, contenders)
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			wins <- app.tryAcquireSharedTask()
		}()
	}
	close(start)
	wg.Wait()
	close(wins)
	acquired := 0
	for ok := range wins {
		if ok {
			acquired++
		}
	}
	if acquired != 1 {
		t.Fatalf("shared task gate admitted %d owners; want exactly one", acquired)
	}
	app.releaseSharedTask()
	if !app.tryAcquireSharedTask() {
		t.Fatal("shared task gate did not reopen after owner released it")
	}
	app.releaseSharedTask()
}

func TestM06PDFProcessReleasesSharedGateAfterCancellation(t *testing.T) {
	probe, ok := m06PythonCommand("import fitz")
	if !ok {
		t.Skip("Python runtime unavailable")
	}
	if err := probe.Run(); err != nil {
		t.Skip("PyMuPDF unavailable")
	}
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "cancel.pdf")
	create, ok := m06PythonCommand("import fitz,sys; d=fitz.open(); d.new_page(); d.save(sys.argv[1]); d.close()", pdfPath)
	if !ok {
		t.Skip("Python runtime unavailable")
	}
	if err := create.Run(); err != nil {
		t.Skip("PyMuPDF unavailable")
	}
	payload, err := json.Marshal(M06PDFRequest{Action: "verify", Folder: dir, Inputs: []string{"cancel.pdf"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest("POST", "/api/m06-pdf-process", strings.NewReader(string(payload))).WithContext(ctx)
	req.Header.Set("X-CDRP-Key", "secret")
	app := newAppServer("secret", "")
	res := httptest.NewRecorder()
	app.route().ServeHTTP(res, req)
	if res.Code != 422 {
		t.Fatalf("canceled PDF request returned %d: %s", res.Code, res.Body.String())
	}
	app.mu.Lock()
	busy := app.busy
	app.mu.Unlock()
	if busy {
		t.Fatal("canceled PDF request leaked the shared task gate")
	}
}
