package main

// M06 offline PDF quality gate and postprocessor.
// This fixed embedded script processes existing PDFs only. It cannot invoke
// AutoCAD, modify a DWG, run a caller-supplied script, or overwrite outputs.
import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
)

//go:embed m06_pdf_pipeline.py
var m06PDFPipeline []byte

type M06PDFRequest struct {
	Action        string   `json:"action"`
	Folder        string   `json:"folder"`
	Inputs        []string `json:"inputs"`
	Output        string   `json:"output"`
	ExpectedPaper string   `json:"expected_paper"`
	ExpectedPages int      `json:"expected_pages"`
	DPI           int      `json:"dpi"`
	Tile          int      `json:"tile"`
	Page          int      `json:"page"`
}

func m06SafePDFBaseName(s, ext string) bool {
	if len(s) < len(ext)+1 || len(s) > 180 || filepath.Base(s) != s ||
		strings.Contains(s, "..") || !strings.EqualFold(filepath.Ext(s), ext) {
		return false
	}
	base := strings.TrimSuffix(s, filepath.Ext(s))
	if base == "" || strings.HasPrefix(base, " ") || strings.HasPrefix(base, ".") ||
		strings.HasSuffix(base, " ") || strings.HasSuffix(base, ".") {
		return false
	}
	reserved := strings.ToUpper(base)
	if reserved == "CON" || reserved == "PRN" || reserved == "AUX" || reserved == "NUL" ||
		len(reserved) == 4 && ((strings.HasPrefix(reserved, "COM") || strings.HasPrefix(reserved, "LPT")) && reserved[3] >= '1' && reserved[3] <= '9') {
		return false
	}
	for i, r := range base {
		if i == 0 && (r == '=' || r == '+' || r == '-' || r == '@') {
			return false
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-' && r != ' ' &&
			r != '.' && r != '(' && r != ')' && r != '（' && r != '）' {
			return false
		}
	}
	return true
}
func m06ValidPDFName(s string) bool         { return m06SafePDFBaseName(s, ".pdf") }
func m06ValidOutputName(s, ext string) bool { return m06SafePDFBaseName(s, ext) }

func m06ValidatePDFRequest(req M06PDFRequest) error {
	if req.Action != "verify" && req.Action != "png" && req.Action != "merge" && req.Action != "batch-png" {
		return errors.New("unsupported PDF action")
	}
	if req.Folder == "" || len(req.Inputs) < 1 || len(req.Inputs) > 100 {
		return errors.New("missing PDF folder or too many inputs")
	}
	if req.Action != "merge" && req.Action != "batch-png" && len(req.Inputs) != 1 {
		return errors.New("verify and png require exactly one PDF")
	}
	for _, name := range req.Inputs {
		if !m06ValidPDFName(name) {
			return fmt.Errorf("unsafe PDF basename: %q", name)
		}
	}
	if req.Action == "merge" && !m06ValidOutputName(req.Output, ".pdf") {
		return errors.New("unsafe merged PDF basename")
	}
	if req.Action == "png" && !m06ValidOutputName(req.Output, ".png") {
		return errors.New("unsafe PNG basename")
	}
	if (req.Action == "verify" || req.Action == "batch-png") && req.Output != "" {
		return errors.New("read-only verify/batch-png cannot specify a single output")
	}
	if req.ExpectedPaper != "" && req.ExpectedPaper != "A0" && req.ExpectedPaper != "A1" &&
		req.ExpectedPaper != "A2" && req.ExpectedPaper != "A2+0.5" &&
		req.ExpectedPaper != "A3" && req.ExpectedPaper != "A4" {
		return errors.New("unknown expected paper")
	}
	if req.ExpectedPages < 0 || req.ExpectedPages > 2000 || req.Page < 0 || req.Page > 2000 {
		return errors.New("invalid page number")
	}
	if (req.Action == "png" || req.Action == "batch-png") &&
		(req.DPI < 72 || req.DPI > 900 || req.Tile < 128 || req.Tile > 4096) {
		return errors.New("invalid PNG DPI/tile settings")
	}
	return nil
}

func m06PDFFolderAndFiles(req M06PDFRequest) (string, []string, string, error) {
	if err := m06ValidatePDFRequest(req); err != nil {
		return "", nil, "", err
	}
	folder, err := filepath.Abs(req.Folder)
	if err != nil {
		return "", nil, "", err
	}
	folder, err = filepath.EvalSymlinks(folder)
	if err != nil {
		return "", nil, "", err
	}
	st, err := os.Stat(folder)
	if err != nil || !st.IsDir() {
		return "", nil, "", errors.New("PDF folder unavailable")
	}
	inputs := make([]string, 0, len(req.Inputs))
	seen := make(map[string]bool)
	for _, name := range req.Inputs {
		key := strings.ToLower(name)
		if seen[key] {
			return "", nil, "", errors.New("repeated PDF filename")
		}
		seen[key] = true
		path := filepath.Join(folder, name)
		info, statErr := os.Lstat(path)
		if statErr != nil || !info.Mode().IsRegular() {
			return "", nil, "", fmt.Errorf("PDF not a regular file: %s", name)
		}
		inputs = append(inputs, path)
	}
	output := ""
	if req.Action == "merge" || req.Action == "png" {
		output = filepath.Join(folder, req.Output)
		_, statErr := os.Lstat(output)
		if statErr == nil {
			return "", nil, "", errors.New("output exists, overwrite forbidden")
		}
		if !os.IsNotExist(statErr) {
			return "", nil, "", errors.New("output location invalid")
		}
		for _, input := range inputs {
			if strings.EqualFold(input, output) {
				return "", nil, "", errors.New("input equals output")
			}
		}
	}
	return folder, inputs, output, nil
}

// Prefer the verified content-addressed Windows worker. The Python branch is
// only for source/developer builds; portable release builds must set BUNDLED_ONLY.
func m06PDFCommand(ctx context.Context, script string, args []string) (*exec.Cmd, error) {
	if runtime.GOOS == "windows" && m06HasBundledWorker() {
		executable, err := m06PrepareBundledWorker()
		if err != nil {
			return nil, err
		}
		return exec.CommandContext(ctx, executable, args...), nil
	}
	if os.Getenv("CDRP_PDF_BUNDLED_ONLY") == "1" {
		return nil, errors.New("portable PDF worker is missing; build the Windows single EXE with the portable build script")
	}
	executable := "python3"
	if runtime.GOOS == "windows" {
		executable = "python"
	}
	if _, err := exec.LookPath(executable); err != nil && runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "py", append([]string{"-3", script}, args...)...), nil
	}
	return exec.CommandContext(ctx, executable, append([]string{script}, args...)...), nil
}

func m06RunPDFTool(ctx context.Context, req M06PDFRequest) (map[string]any, error) {
	folder, inputs, output, err := m06PDFFolderAndFiles(req)
	if err != nil {
		return nil, err
	}
	tempDir, err := os.MkdirTemp("", "CDRP_M06_PDF_")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	script := filepath.Join(tempDir, "cdrp_pdf_pipeline.py")
	if err := os.WriteFile(script, m06PDFPipeline, 0600); err != nil {
		return nil, err
	}
	var args []string
	switch req.Action {
	case "verify":
		args = []string{"verify", inputs[0]}
		if req.ExpectedPaper != "" {
			args = append(args, "--expected-paper", req.ExpectedPaper)
		}
		if req.ExpectedPages > 0 {
			args = append(args, "--expected-pages", fmt.Sprint(req.ExpectedPages))
		}
	case "png":
		args = []string{"png", inputs[0], output, "--page", fmt.Sprint(req.Page), "--dpi", fmt.Sprint(req.DPI), "--tile", fmt.Sprint(req.Tile)}
		if req.ExpectedPaper != "" {
			args = append(args, "--expected-paper", req.ExpectedPaper)
		}
		if req.ExpectedPages > 0 {
			args = append(args, "--expected-pages", fmt.Sprint(req.ExpectedPages))
		}
	case "merge":
		args = append([]string{"merge", output}, inputs...)
	case "batch-png":
		args = []string{"batch-png", folder, "--dpi", fmt.Sprint(req.DPI), "--tile", fmt.Sprint(req.Tile)}
		if req.ExpectedPaper != "" {
			args = append(args, "--expected-paper", req.ExpectedPaper)
		}
		if req.ExpectedPages > 0 {
			args = append(args, "--expected-pages", fmt.Sprint(req.ExpectedPages))
		}
		args = append(args, inputs...)
	}
	cmd, err := m06PDFCommand(ctx, script, args)
	if err != nil {
		return nil, err
	}
	cmd.Dir = tempDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 2 * time.Second
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("offline PDF tool timeout/canceled: %w", ctx.Err())
	}
	if stdout.Len() > 2<<20 || stderr.Len() > 128<<10 {
		return nil, errors.New("oversized PDF tool report")
	}
	var result map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		return nil, fmt.Errorf("PDF tool unavailable or invalid output: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	if runErr != nil || result["status"] == "FAILED" {
		return result, fmt.Errorf("PDF tool failed: %v (%v)", result["error"], runErr)
	}
	return result, nil
}

func (a *AppServer) apiM06PDFTool(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	w.Header().Set("Content-Type", "text/x-python; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="CDRP_M06_OFFLINE_PDF_PIPELINE.py"`)
	_, _ = w.Write(m06PDFPipeline)
}

// tryAcquireSharedTask reserves the AppServer busy gate atomically.
// The gate is shared with CAD preparation/plotting and offline PDF processing.
func (a *AppServer) tryAcquireSharedTask() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy {
		return false
	}
	a.busy = true
	return true
}

// releaseSharedTask releases a gate previously acquired by this operation.
func (a *AppServer) releaseSharedTask() {
	a.mu.Lock()
	a.busy = false
	a.mu.Unlock()
}

func (a *AppServer) apiM06PDFProcess(w http.ResponseWriter, r *http.Request) {
	if !a.authorize(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req M06PDFRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if err := m06ValidatePDFRequest(req); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Reserve the same mutex-protected task gate used by CAD operations for
	// the complete PDF read/write operation. The helper makes acquisition
	// atomic and keeps release paired with this handler's successful acquire.
	if !a.tryAcquireSharedTask() {
		jsonError(w, http.StatusConflict, "CAD/PDF 任务尚在执行，离线 PDF 处理暂不启动")
		return
	}
	defer a.releaseSharedTask()
	timeout := 30 * time.Second
	if req.Action == "png" || req.Action == "merge" || req.Action == "batch-png" {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	result, err := m06RunPDFTool(ctx, req)
	if err != nil {
		jsonError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	jsonOut(w, result)
}
